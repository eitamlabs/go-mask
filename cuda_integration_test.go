//go:build cuda_integration

package mask

import (
	"bytes"
	"context"
	"errors"
	"image"
	"testing"

	"github.com/eitamlabs/go-cudakit"
)

func TestMaskParity(t *testing.T) {
	worker, err := cudakit.NewWorker(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := worker.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := worker.Do(t.Context(), func(s *cudakit.Session) error {
		name, err := s.Context().Device().Name()
		t.Logf("device 0: %s", name)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"dark can", "stripe", "clipped crop", "occluded seed", "no cleanup"} {
		t.Run(name, func(t *testing.T) {
			req := fixture(t, name)
			before := bytes.Clone(req.Source.Pix)
			got, err := RunRGBA(t.Context(), worker, req)
			if !bytes.Equal(before, req.Source.Pix) {
				t.Fatal("source changed")
			}
			if name == "occluded seed" {
				if !errors.Is(err, ErrOccludedSeed) || got.Alpha != nil || got.FrameID != "" || got.Box != (image.Rectangle{}) {
					t.Fatalf("expected abstention, got %+v, %v", got, err)
				}
				t.Log("abstained on a transparent seed")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := Reference(req)
			if got.FrameID != req.FrameID || got.Box != req.Region.Box || len(got.Alpha) != len(want) {
				t.Fatalf("unexpected frame %q, box %v, length %d", got.FrameID, got.Box, len(got.Alpha))
			}
			for i, v := range want {
				if got.Alpha[i] != v {
					t.Fatalf("alpha[%d] = %d, want %d (tolerance 0)", i, got.Alpha[i], v)
				}
			}
			t.Logf("%d alpha bytes match exactly (tolerance 0)", len(want))

			debug, support, err := req.RunDebug(t.Context(), worker)
			if err != nil || debug.FrameID != got.FrameID || debug.Box != got.Box || !bytes.Equal(debug.Alpha, want) {
				t.Fatalf("debug changed the mask: %v", err)
			}
			checkSupport(t, req, support)

			req.FrameID += " next"
			next, err := RunRGBA(t.Context(), worker, req)
			if err != nil || next.FrameID != req.FrameID || !bytes.Equal(next.Alpha, want) {
				t.Fatalf("worker reuse failed: %v", err)
			}
			next.Alpha[0] ^= 255
			clear(req.Source.Pix)
			if !bytes.Equal(got.Alpha, want) {
				t.Fatal("alpha aliases the source or another result")
			}
		})
	}

	t.Run("cancel after download", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		late := workerFunc(func(ctx context.Context, job func(*cudakit.Session) error) error {
			if err := worker.Do(ctx, job); err != nil {
				return err
			}
			cancel()
			return nil
		})
		got, support, err := fixture(t, "dark can").RunDebug(ctx, late)
		if !errors.Is(err, context.Canceled) || support != nil || got.Alpha != nil || got.FrameID != "" || got.Box != (image.Rectangle{}) {
			t.Fatalf("cancelled completion returned %+v, %v", got, err)
		}
	})
}

func checkSupport(t *testing.T, req Request, support *image.Gray) {
	t.Helper()
	if req.Params == (Params{}) {
		req.Params = DefaultParams()
	}
	req.Params.CloseRadius, req.Params.FeatherRadius = 0, 0
	raw := Reference(req)
	w, h := req.Region.Box.Dx(), req.Region.Box.Dy()
	if support == nil || support.Rect != image.Rect(0, 0, (w+3)/4, (h+3)/4) {
		t.Fatal("wrong support dimensions")
	}
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			sum, count := 0, 0
			for row := y; row < min(y+4, h); row++ {
				for col := x; col < min(x+4, w); col++ {
					sum += int(raw[row*w+col])
					count++
				}
			}
			if got := support.GrayAt(x/4, y/4).Y; int(got) != sum/count {
				t.Fatalf("support at %d,%d = %d, want %d", x, y, got, sum/count)
			}
		}
	}
}

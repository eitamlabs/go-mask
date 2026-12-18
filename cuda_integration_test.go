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
		got, err := RunRGBA(ctx, late, fixture(t, "dark can"))
		if !errors.Is(err, context.Canceled) || got.Alpha != nil || got.FrameID != "" || got.Box != (image.Rectangle{}) {
			t.Fatalf("cancelled completion returned %+v, %v", got, err)
		}
	})
}

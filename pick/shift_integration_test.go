//go:build cuda_integration

package pick_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"math"
	"testing"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/pick"
)

func checkShiftParity(t *testing.T, worker pick.Worker, req pick.ShiftRequest) (pick.Shift, error) {
	t.Helper()
	want, wantErr := referenceShift(req)
	prev, curr := bytes.Clone(req.Previous.Pix), bytes.Clone(req.Current.Pix)
	got, err := pick.EstimateShift(t.Context(), worker, req)
	if got != want || !errors.Is(err, wantErr) {
		t.Fatalf("CUDA returned %+v, %v, want %+v, %v", got, err, want, wantErr)
	}
	if !bytes.Equal(prev, req.Previous.Pix) || !bytes.Equal(curr, req.Current.Pix) {
		t.Fatal("source changed")
	}
	t.Logf("CUDA matches Go: %+v, %v", got, err)
	return got, err
}

func TestShiftParity(t *testing.T) {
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
	for _, tc := range shiftCases() {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkShiftParity(t, worker, tc.req)
			tc.check(t, got, err)
		})
	}
	t.Run("noisy clipped patch", func(t *testing.T) {
		req := shiftFixture(53, 1, -2)
		req.Previous.Rect.Max.Y, req.Current.Rect.Max.Y = 39, 39
		req.Box = image.Rect(0, 2, 49, 39)
		req.Params.SearchRadius, req.Params.SampleStride = 6, 5
		for y := range req.Current.Rect.Dy() {
			for x := range req.Current.Rect.Dx() {
				req.Current.Pix[req.Current.PixOffset(x, y)+2] ^= 7
			}
		}
		got, err := checkShiftParity(t, worker, req)
		if err != nil || got.DX != 1 || got.DY != -2 || math.IsInf(float64(got.Confidence), 0) {
			t.Fatalf("expected a finite match at (1,-2), got %+v, %v", got, err)
		}
	})
	t.Run("cancel after download", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		late := shiftWorker(func(ctx context.Context, job func(*cudakit.Session) error) error {
			err := worker.Do(ctx, job)
			cancel()
			return err
		})
		got, err := pick.EstimateShift(ctx, late, shiftFixture(48, 1, -2))
		if got != (pick.Shift{}) || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled completion returned %+v, %v", got, err)
		}
	})
}

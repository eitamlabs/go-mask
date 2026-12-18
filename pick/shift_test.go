package pick_test

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/pick"
)

type shiftWorker func(context.Context, func(*cudakit.Session) error) error

func (w shiftWorker) Do(ctx context.Context, job func(*cudakit.Session) error) error {
	return w(ctx, job)
}

func shiftFixture(size, dx, dy int) pick.ShiftRequest {
	frame := func(padding int) *image.NRGBA {
		stride := 4*size + padding
		return &image.NRGBA{
			Rect: image.Rect(0, 0, size, size), Stride: stride,
			Pix: make([]byte, stride*size-padding),
		}
	}
	prev, curr := frame(3), frame(7)
	for y := range size {
		for x := range size {
			h := uint32(x+1)*0x9e3779b1 ^ uint32(y+1)*0x85ebca6b
			h = (h ^ h>>16) * 0x7feb352d
			h ^= h >> 15
			c := color.NRGBA{R: byte(h), G: byte(h >> 8), B: byte(h >> 16), A: byte(h >> 24)}
			prev.SetNRGBA(x, y, c)
			c.A ^= 255
			curr.SetNRGBA(x+dx, y+dy, c)
		}
	}
	return pick.ShiftRequest{
		FrameID: "frame-02", Previous: prev, Current: curr, Box: prev.Rect.Inset(8),
		Params: pick.ShiftParams{SearchRadius: 4, SampleStride: 2, MinContrast: 2, MinDistinction: 1.15},
	}
}

type shiftCase struct {
	name string
	req  pick.ShiftRequest
	want pick.Shift
	err  error
}

func shiftCases() []shiftCase {
	var cases []shiftCase
	exact := func(name string, req pick.ShiftRequest, dx, dy int) {
		want := pick.Shift{FrameID: req.FrameID, DX: int32(dx), DY: int32(dy), Confidence: float32(math.Inf(1))}
		cases = append(cases, shiftCase{name, req, want, nil})
	}
	for _, dy := range []int{-3, 0, 3} {
		for _, dx := range []int{-3, 0, 3} {
			exact(fmt.Sprintf("translation %d %d", dx, dy), shiftFixture(48, dx, dy), dx, dy)
		}
	}
	clipped := shiftFixture(48, 1, -2)
	clipped.Box = image.Rect(0, 0, 29, 23)
	clipped.Params.SampleStride = 5
	exact("clipped corner", clipped, 1, -2)
	defaults := shiftFixture(160, 3, -2)
	defaults.Box, defaults.Params = defaults.Previous.Rect.Inset(32), pick.ShiftParams{}
	exact("defaults", defaults, 3, -2)
	wide := shiftFixture(160, -63, 62)
	wide.Params.SearchRadius = 64
	exact("maximum radius", wide, -63, 62)
	large := shiftFixture(592, 1, 1)
	large.Params.SearchRadius, large.Params.SampleStride = 2, 1
	exact("large sample count", large, 1, 1)

	low := shiftFixture(48, 0, 0)
	tied := shiftFixture(48, 0, 0)
	tied.Params.MinDistinction = 1
	for y := range 48 {
		for x := range 48 {
			low.Previous.SetNRGBA(x, y, color.NRGBA{B: byte((x / 2) % 2), A: byte(x * y)})
			stripe := color.NRGBA{G: byte(x % 3 * 100)}
			tied.Previous.SetNRGBA(x, y, stripe)
			tied.Current.SetNRGBA(x, y, stripe)
		}
	}
	cases = append(cases,
		shiftCase{"low texture", low, pick.Shift{}, pick.ErrLowTexture},
		shiftCase{"tied scores", tied, pick.Shift{}, pick.ErrIndistinct},
		shiftCase{"right search edge", shiftFixture(48, 4, -2), pick.Shift{}, pick.ErrSearchLimit},
		shiftCase{"top search edge", shiftFixture(48, 1, -4), pick.Shift{}, pick.ErrSearchLimit},
	)

	// Two gray samples have RMS contrast 2 and a known runner-up score.
	small := shiftFixture(20, 0, 0)
	small.Box = image.Rect(5, 6, 7, 7)
	small.Params = pick.ShiftParams{SearchRadius: 2, SampleStride: 1, MinContrast: 2, MinDistinction: 102}
	gray := func(v byte) color.NRGBA { return color.NRGBA{R: v, G: v, B: v, A: 255} }
	small.Previous.SetNRGBA(5, 6, gray(100))
	small.Previous.SetNRGBA(6, 6, gray(104))
	clear(small.Current.Pix)
	small.Current.SetNRGBA(5, 6, gray(101))
	small.Current.SetNRGBA(6, 6, gray(105))
	cases = append(cases, shiftCase{"threshold equality", small, pick.Shift{FrameID: small.FrameID, Confidence: 102}, nil})
	small.Params.MinDistinction = math.Nextafter32(102, 103)
	cases = append(cases, shiftCase{"weak distinction", small, pick.Shift{}, pick.ErrIndistinct})
	small.Params.MinDistinction = 1
	small.Current = image.NewNRGBA(small.Previous.Rect)
	for x := 4; x <= 6; x++ {
		small.Current.SetNRGBA(x, 6, gray(102))
	}
	cases = append(cases, shiftCase{"adjacent tie", small, pick.Shift{FrameID: small.FrameID, Confidence: 25.5}, nil})
	return cases
}

func (tc shiftCase) check(t *testing.T, got pick.Shift, err error) {
	t.Helper()
	if got != tc.want || !errors.Is(err, tc.err) {
		t.Fatalf("got %+v, %v, want %+v, %v", got, err, tc.want, tc.err)
	}
}

func TestShiftReference(t *testing.T) {
	for _, tc := range shiftCases() {
		t.Run(tc.name, func(t *testing.T) {
			got, err := referenceShift(tc.req)
			tc.check(t, got, err)
		})
	}
}

func TestShiftInvalidRequest(t *testing.T) {
	worker := shiftWorker(func(context.Context, func(*cudakit.Session) error) error {
		t.Fatal("invalid input reached the worker")
		return nil
	})
	for _, tc := range []struct {
		name   string
		change func(*pick.ShiftRequest)
	}{
		{"empty ID", func(r *pick.ShiftRequest) { r.FrameID = "" }},
		{"nil previous", func(r *pick.ShiftRequest) { r.Previous = nil }},
		{"incomplete row", func(r *pick.ShiftRequest) { r.Current.Pix = r.Current.Pix[:len(r.Current.Pix)-1] }},
		{"mismatched frames", func(r *pick.ShiftRequest) { r.Previous.Rect.Max.Y-- }},
		{"empty box", func(r *pick.ShiftRequest) { r.Box = image.Rectangle{} }},
		{"outside frame", func(r *pick.ShiftRequest) { r.Box.Min.X = -1 }},
		{"small box", func(r *pick.ShiftRequest) { r.Box = image.Rect(9, 8, 10, 12) }},
		{"no common samples", func(r *pick.ShiftRequest) { r.Box = image.Rect(0, 0, 4, 4) }},
		{"small radius", func(r *pick.ShiftRequest) { r.Params.SearchRadius = 1 }},
		{"large radius", func(r *pick.ShiftRequest) { r.Params.SearchRadius = 65 }},
		{"zero stride", func(r *pick.ShiftRequest) { r.Params.SampleStride = 0 }},
		{"large stride", func(r *pick.ShiftRequest) { r.Params.SampleStride = 17 }},
		{"negative contrast", func(r *pick.ShiftRequest) { r.Params.MinContrast = -1 }},
		{"nan contrast", func(r *pick.ShiftRequest) { r.Params.MinContrast = float32(math.NaN()) }},
		{"low distinction", func(r *pick.ShiftRequest) { r.Params.MinDistinction = .5 }},
		{"infinite distinction", func(r *pick.ShiftRequest) { r.Params.MinDistinction = float32(math.Inf(1)) }},
		{"work limit", func(r *pick.ShiftRequest) {
			*r = shiftFixture(320, 0, 0)
			r.Params = pick.ShiftParams{}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := shiftFixture(48, 1, 1)
			tc.change(&req)
			if got, err := pick.EstimateShift(t.Context(), worker, req); err == nil || got != (pick.Shift{}) {
				t.Fatalf("invalid request returned %+v, %v", got, err)
			}
		})
	}
}

func TestShiftWorkerBoundary(t *testing.T) {
	req := shiftFixture(48, 1, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := shiftWorker(func(context.Context, func(*cudakit.Session) error) error {
		cancel()
		return nil
	})
	for _, tc := range []struct {
		name   string
		ctx    context.Context
		worker pick.Worker
		err    error
	}{
		{"nil context", nil, finished, nil},
		{"nil worker", t.Context(), nil, pick.ErrNoCUDA},
		{"typed nil worker", t.Context(), (*cudakit.Worker)(nil), pick.ErrNoCUDA},
		{"nil session", t.Context(), shiftWorker(func(_ context.Context, job func(*cudakit.Session) error) error {
			return job(nil)
		}), pick.ErrNoCUDA},
		{"cancelled on return", ctx, finished, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pick.EstimateShift(tc.ctx, tc.worker, req)
			if err == nil || tc.err != nil && !errors.Is(err, tc.err) || got != (pick.Shift{}) {
				t.Fatalf("got %+v, %v", got, err)
			}
		})
	}
}

func TestShiftWorkerFailure(t *testing.T) {
	req := shiftFixture(48, 1, 1)
	stopped := errors.New("worker stopped")
	failed := shiftWorker(func(context.Context, func(*cudakit.Session) error) error { return stopped })
	got, err := pick.EstimateShift(t.Context(), failed, req)
	if got != (pick.Shift{}) || !errors.Is(err, stopped) {
		t.Fatalf("worker failure returned %+v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	queued := shiftWorker(func(_ context.Context, job func(*cudakit.Session) error) error {
		cancel()
		return job(nil)
	})
	for _, worker := range []pick.Worker{queued, failed} {
		got, err := pick.EstimateShift(ctx, worker, req)
		if got != (pick.Shift{}) || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled request returned %+v, %v", got, err)
		}
	}
}

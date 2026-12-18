package mask

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"testing"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/pick"
)

type workerFunc func(context.Context, func(*cudakit.Session) error) error

func (f workerFunc) Do(ctx context.Context, job func(*cudakit.Session) error) error {
	return f(ctx, job)
}

func TestMaskInvalidRequest(t *testing.T) {
	worker := workerFunc(func(context.Context, func(*cudakit.Session) error) error {
		t.Fatal("invalid input reached the worker")
		return nil
	})
	for _, tt := range []struct {
		name   string
		change func(*Request)
	}{
		{"empty frame ID", func(r *Request) { r.FrameID = "" }},
		{"nil source", func(r *Request) { r.Source = nil }},
		{"short last row", func(r *Request) { r.Source.Pix = r.Source.Pix[:len(r.Source.Pix)-1] }},
		{"nonzero origin", func(r *Request) { r.Source.Rect = r.Source.Rect.Add(image.Pt(1, 1)) }},
		{"large frame", func(r *Request) { r.Source.Rect.Max.X = math.MaxInt }},
		{"empty box", func(r *Request) { r.Region.Box = image.Rectangle{} }},
		{"outside frame", func(r *Request) { r.Region.Box.Min.X = -1 }},
		{"outside box", func(r *Request) { r.Region.Seed = r.Region.Box.Max }},
		{"background", func(r *Request) { r.Region.Background[1] = float32(math.NaN()) }},
		{"hue", func(r *Request) { r.Region.MaterialHue = 1 }},
		{"equal thresholds", func(r *Request) { r.Params.HueFar = r.Params.HueNear }},
		{"infinite threshold", func(r *Request) { r.Params.BackgroundFar = float32(math.Inf(1)) }},
		{"negative threshold", func(r *Request) { r.Params.SaturationNear = -0.1 }},
		{"large radius", func(r *Request) { r.Params.CloseRadius = 32 }},
		{"negative radius", func(r *Request) { r.Params.FeatherRadius = -1 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := fixture(t, "stripe")
			req.Params = DefaultParams()
			tt.change(&req)
			got, err := RunRGBA(t.Context(), worker, req)
			if err == nil || got.Alpha != nil || got.FrameID != "" || got.Box != (image.Rectangle{}) {
				t.Fatalf("unexpected result %+v, %v", got, err)
			}
		})
	}
	got, err := RunRGBA(t.Context(), worker, fixture(t, "occluded seed"))
	if !errors.Is(err, ErrOccludedSeed) || got.Alpha != nil {
		t.Fatalf("occluded seed returned %+v, %v", got, err)
	}
}

func TestMaskWorkLimit(t *testing.T) {
	p := DefaultParams()
	p.CloseRadius, p.FeatherRadius = 0, 31
	bounds := image.Rect(0, 0, 1024, 1024)
	region := pick.Region{Box: bounds}
	if err := p.validate(bounds, region); err == nil {
		t.Fatal("accepted excessive feather cost")
	}
	p.CloseRadius, p.FeatherRadius = 31, 1
	if err := p.validate(bounds, region); err == nil {
		t.Fatal("accepted excessive combined cost")
	}
	p.FeatherRadius = 0
	if err := p.validate(bounds, region); err != nil {
		t.Fatal(err)
	}
}

func TestMaskWorkerFailure(t *testing.T) {
	req := fixture(t, "dark can")
	stopped := errors.New("worker stopped")
	failed := workerFunc(func(context.Context, func(*cudakit.Session) error) error { return stopped })
	got, err := RunRGBA(t.Context(), failed, req)
	if !errors.Is(err, stopped) || got.Alpha != nil || got.FrameID != "" {
		t.Fatalf("worker failure returned %+v, %v", got, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	queued := workerFunc(func(_ context.Context, job func(*cudakit.Session) error) error {
		cancel()
		return job(nil)
	})
	for _, worker := range []Worker{queued, failed} {
		got, err := RunRGBA(ctx, worker, req)
		if !errors.Is(err, context.Canceled) || got.Alpha != nil || got.FrameID != "" {
			t.Fatalf("cancelled job returned %+v, %v", got, err)
		}
	}
}

func TestMaskWorkerBoundary(t *testing.T) {
	req := fixture(t, "dark can")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := workerFunc(func(context.Context, func(*cudakit.Session) error) error {
		cancel()
		return nil
	})
	for _, tc := range []struct {
		name   string
		ctx    context.Context
		worker Worker
		err    error
	}{
		{"nil context", nil, finished, nil},
		{"nil worker", t.Context(), nil, ErrNoCUDA},
		{"typed nil worker", t.Context(), (*cudakit.Worker)(nil), ErrNoCUDA},
		{"no device", t.Context(), workerFunc(func(_ context.Context, job func(*cudakit.Session) error) error {
			return job(&cudakit.Session{})
		}), ErrNoCUDA},
		{"cancelled on return", ctx, finished, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RunRGBA(tc.ctx, tc.worker, req)
			if err == nil || tc.err != nil && !errors.Is(err, tc.err) ||
				got.Alpha != nil || got.FrameID != "" || got.Box != (image.Rectangle{}) {
				t.Fatalf("got %+v, %v", got, err)
			}
			if tc.err == ErrNoCUDA {
				debug, support, err := req.RunDebug(tc.ctx, tc.worker)
				if !errors.Is(err, ErrNoCUDA) || debug.Alpha != nil || support != nil {
					t.Fatalf("debug returned %+v, %v, %v", debug, support, err)
				}
			}
		})
	}
}

func TestPackRGBA(t *testing.T) {
	src := image.NRGBA{
		Rect: image.Rect(0, 0, 3, 2), Stride: 16, Pix: []byte{
			56, 59, 62, 255, 10, 11, 12, 255, 212, 214, 216, 255, 0, 0, 0, 0,
			57, 60, 63, 255, 13, 14, 15, 255, 212, 214, 216, 255,
		},
	}
	got := packRGBA(src, image.Rect(1, 0, 3, 2))
	want := []byte{10, 11, 12, 255, 212, 214, 216, 255, 13, 14, 15, 255, 212, 214, 216, 255}
	if !bytes.Equal(got, want) {
		t.Fatalf("packed %v, want %v", got, want)
	}
}

func TestPackContiguousRows(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range src.Pix {
		src.Pix[i] = byte(i)
	}
	for _, box := range []image.Rectangle{image.Rect(0, 1, 4, 3), image.Rect(1, 2, 3, 3)} {
		start := src.PixOffset(box.Min.X, box.Min.Y)
		want := src.Pix[start : start+4*box.Dx()*box.Dy()]
		got := packRGBA(*src, box)
		if !bytes.Equal(got, want) || cap(got) != len(want) {
			t.Errorf("box %v got %v with capacity %d, want %v", box, got, cap(got), want)
		}
	}
}

func TestMaterialKernelPair(t *testing.T) {
	source, err := os.ReadFile("kernels/materialmask.cu")
	if err != nil {
		t.Fatal(err)
	}
	// CUDA 12.6.85, compute_75, --fmad=false.
	for _, file := range []struct {
		data []byte
		hash string
	}{
		{source, "f75af789d56277d16059579ff03aba5044951ad1075acce3517e8f559ebe8b1a"},
		{materialPTX, "d500af58334a6668576e9d2702fdda3dfc89a39a5283439111f055702c751ece"},
	} {
		data := bytes.ReplaceAll(file.data, []byte("\r\n"), []byte("\n"))
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != file.hash {
			t.Errorf("material kernel hash %s, want %s", got, file.hash)
		}
	}
}

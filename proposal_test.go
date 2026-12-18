package mask

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/eitamlabs/go-cudakit"
)

// referenceGrid computes the expected CUDA foreground samples.
func referenceGrid(src image.NRGBA) grid {
	g := newGrid(src)
	for y := range g.h {
		i := src.PixOffset(0, y*g.step)
		for x := range g.w {
			c := src.Pix[i : i+4]
			dr, dg, db := int(c[0])-g.rgb[0], int(c[1])-g.rgb[1], int(c[2])-g.rgb[2]
			spread := max(dr, dg, db) - min(dr, dg, db)
			value := byte(0)
			if c[3] != 0 && dr*dr+dg*dg+db*db+spread*spread > g.threshold {
				value = 1
			}
			g.support[y*g.w+x] = value
			i += 4 * g.step
		}
	}
	return g
}

func clutter() *image.NRGBA {
	src := image.NewNRGBA(image.Rect(0, 0, 1280, 720))
	for y := range 720 {
		for x := range 1280 {
			shade := byte(90 + x/80 + y%4)
			src.SetNRGBA(x, y, color.NRGBA{shade, shade + 50, shade + 10, 255})
		}
	}
	paint := func(b image.Rectangle, c color.NRGBA) {
		draw.Draw(src, b, image.NewUniform(c), image.Point{}, draw.Src)
	}
	dark := color.NRGBA{24, 26, 28, 255}
	paint(image.Rect(58, 68, 122, 168), dark)
	paint(image.Rect(272, 108, 332, 204), color.NRGBA{30, 60, 170, 255})
	paint(image.Rect(848, 120, 1096, 612), dark)
	paint(image.Rect(384, 374, 572, 378), color.NRGBA{202, 202, 202, 255})
	paint(image.Rect(430, 364, 526, 388), color.NRGBA{218, 174, 132, 255})
	paint(image.Rect(456, 364, 464, 388), dark)
	paint(image.Rect(10, 0, 12, 2), dark)
	return src
}

func TestProposals(t *testing.T) {
	src := clutter()
	objects, err := referenceGrid(*src).components(t.Context(), *src)
	if err != nil || len(objects) != 4 {
		t.Fatalf("got %d objects, %v", len(objects), err)
	}
	can, blue, phone, resistor := objects[0], objects[1], objects[2], objects[3]
	if can.Area != 6400 || can.Box != image.Rect(58, 68, 122, 168) || math.Abs(can.Elongation-100./64) > 1e-6 || can.Aspect != .64 ||
		blue.Mean.B != 170 || blue.Hue < .6 || blue.Hue > .68 || len(phone.Outline) != 4 || len(resistor.Outline) != 12 || resistor.Elongation < 4 {
		t.Fatalf("unexpected geometry or colour: %+v, %+v, %v, %v", can, blue, phone.Outline, resistor.Outline)
	}
	for _, o := range objects {
		area := 0
		for _, r := range o.Runs {
			area += r.Dx() * r.Dy()
		}
		if area != o.Area {
			t.Fatalf("mask area %d, want %d", area, o.Area)
		}
	}
}

func TestProposalWorker(t *testing.T) {
	src := fixture(t, "stripe").Source
	stopped := errors.New("device unavailable")
	fail := workerFunc(func(context.Context, func(*cudakit.Session) error) error { return stopped })
	req := Request{Source: src}
	visit := func(image.Rectangle, int, []image.Point, color.NRGBA, float64, float64, float64) {
		t.Fatal("visited a proposal after worker failure")
	}
	for _, tc := range []struct {
		worker Worker
		want   error
	}{
		{nil, ErrNoCUDA},
		{(*cudakit.Worker)(nil), ErrNoCUDA},
		{workerFunc(func(_ context.Context, job func(*cudakit.Session) error) error { return job(nil) }), ErrNoCUDA},
		{fail, stopped},
	} {
		got, err := Propose(t.Context(), tc.worker, src)
		if !errors.Is(err, tc.want) || got != nil {
			t.Fatalf("got %v, %v, want no proposals and %v", got, err, tc.want)
		}
		if err := req.VisitProposals(t.Context(), tc.worker, visit); !errors.Is(err, tc.want) {
			t.Fatalf("VisitProposals returned %v, want %v", err, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := Propose(ctx, nil, src); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal("returned cancelled proposals")
	}
	if _, err := Propose(t.Context(), fail, nil); err == nil || errors.Is(err, stopped) {
		t.Fatal("accepted missing source")
	}
}

func edgeFixture() *image.NRGBA {
	src := image.NewNRGBA(image.Rect(0, 0, 641, 363))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(612, 320, 641, 363), image.Black, image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(616, 324, 622, 336), image.Transparent, image.Point{}, draw.Src)
	return src
}

func TestProposalEdges(t *testing.T) {
	src := edgeFixture()
	got, err := referenceGrid(*src).components(t.Context(), *src)
	if err != nil || len(got) != 1 || got[0].Area != 29*43-6*12 || got[0].Outline[2] != src.Rect.Max {
		t.Fatalf("clipped mask: %+v %v", got, err)
	}
}

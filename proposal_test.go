package mask

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/pick"
)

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
	objects, err := Propose(t.Context(), nil, src)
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
	fail := workerFunc(func(context.Context, func(*cudakit.Session) error) error { return errors.New("device unavailable") })
	got, err := Propose(t.Context(), fail, src)
	if err != nil || !reflect.DeepEqual(got, objects) {
		t.Fatal("failed worker did not use CPU", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := Propose(ctx, nil, src); !errors.Is(err, context.Canceled) || got != nil {
		t.Fatal("returned cancelled proposals")
	}
	if _, err := Propose(t.Context(), nil, nil); err == nil {
		t.Fatal("accepted missing source")
	}
}

func TestProposalEdges(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 641, 363))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(612, 320, 641, 363), image.Black, image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(616, 324, 622, 336), image.Transparent, image.Point{}, draw.Src)
	var unavailable *cudakit.Worker
	got, err := Propose(t.Context(), unavailable, src)
	if err != nil || len(got) != 1 || got[0].Area != 29*43-6*12 || got[0].Outline[2] != src.Rect.Max {
		t.Fatalf("clipped mask: %+v %v", got, err)
	}
}

func TestCropParity(t *testing.T) {
	fail := workerFunc(func(context.Context, func(*cudakit.Session) error) error { return errors.New("device unavailable") })
	for _, name := range []string{"dark can", "stripe", "clipped crop", "no cleanup"} {
		req := fixture(t, name)
		got, err := req.RunAuto(t.Context(), fail)
		if err != nil || !bytes.Equal(got.Alpha, Reference(req)) {
			t.Fatalf("%s: mismatch, %v", name, err)
		}
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 28 {
		req := fixture(t, "stripe")
		for k := range req.Source.Pix {
			req.Source.Pix[k] = byte(rng.Uint32())
		}
		b := image.Rect(rng.IntN(40), rng.IntN(30), 40+rng.IntN(40), 30+rng.IntN(32))
		req.Region.Box = b
		req.Region.Seed = b.Min
		req.Source.Pix[req.Source.PixOffset(b.Min.X, b.Min.Y)+3] = 255
		req.Region.LowSaturation = i%2 == 0
		req.Params = DefaultParams()
		req.Params.CloseRadius = rng.IntN(32)
		req.Params.FeatherRadius = rng.IntN(9)
		got, err := req.RunAuto(t.Context(), nil)
		if err != nil || !bytes.Equal(got.Alpha, Reference(req)) {
			t.Fatalf("case %d box %v params %+v: %v", i, b, req.Params, err)
		}
	}
}

func benchmarkBench(b *testing.B, w Worker) {
	src := clutter()
	req := Request{FrameID: "bench", Source: src, Region: pick.Region{Box: image.Rect(200, 50, 425, 275), Seed: image.Pt(300, 140), Background: [3]float32{.4, .6, .4}, MaterialHue: .63}}
	b.Run("Proposals720p", func(b *testing.B) {
		for b.Loop() {
			got, err := Propose(b.Context(), w, src)
			if err != nil || len(got) != 4 {
				b.Fatal(err)
			}
		}
	})
	b.Run("Mask225_720p", func(b *testing.B) {
		for b.Loop() {
			if _, err := req.RunAuto(b.Context(), w); err != nil {
				b.Fatal(err)
			}
		}
	})
	hd := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
	draw.Draw(hd, src.Rect, src, image.Point{}, draw.Src)
	req.Source = hd
	b.Run("Mask225_1080p", func(b *testing.B) {
		for b.Loop() {
			if _, err := req.RunAuto(b.Context(), w); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkCPU(b *testing.B) { benchmarkBench(b, nil) }

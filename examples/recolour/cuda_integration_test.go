//go:build cuda_integration

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	"github.com/eitamlabs/go-cudakit"
	mask "github.com/eitamlabs/go-mask"
)

func testWorker(t *testing.T) mask.Worker {
	t.Helper()
	worker, err := cudakit.NewWorker(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := worker.Close(); err != nil {
			t.Error(err)
		}
	})
	return worker
}

func TestTint(t *testing.T) {
	worker := testWorker(t)
	src := image.NewNRGBA(image.Rect(0, 0, 5, 3))
	red := color.NRGBA{R: 200, A: 201}
	for x := range 5 {
		src.SetNRGBA(x, 1, red)
	}
	m := mask.Result{Box: image.Rect(1, 1, 4, 2), Alpha: []byte{0, 128, 255}}
	dst, err := tint(t.Context(), worker, src, m, 1.0/3)
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA{red, red, {100, 100, 0, 201}, {0, 200, 0, 201}, red} {
		if got := dst.NRGBAAt(x, 1); got != want || src.NRGBAAt(x, 1) != red {
			t.Errorf("x=%d: got %v, want %v, source %v", x, got, want, src.NRGBAAt(x, 1))
		}
	}
}

func TestBeetle(t *testing.T) {
	photo, err := os.ReadFile("../../docs/car/toy-cars.jpg")
	if err != nil {
		t.Fatal(err)
	}
	src, err := decode(bytes.NewReader(photo))
	if err != nil {
		t.Fatal(err)
	}
	worker := testWorker(t)
	box := image.Rect(1330, 181, 2242, 756)
	seed := image.Pt(1700, 500)
	m, err := paintMask(t.Context(), worker, src, seed, box)
	if err != nil {
		t.Fatal(err)
	}
	dst, err := tint(t.Context(), worker, src, m, 0.83)
	if err != nil {
		t.Fatal(err)
	}
	plane := &image.Gray{Pix: m.Alpha, Stride: box.Dx(), Rect: box}
	changed := 0
	for y := range src.Rect.Dy() {
		for x := range src.Rect.Dx() {
			before, after := src.NRGBAAt(x, y), dst.NRGBAAt(x, y)
			if before == after {
				continue
			}
			// GrayAt also returns zero outside the box.
			if plane.GrayAt(x, y).Y == 0 || before.A != after.A {
				t.Fatalf("unexpected edit at (%d,%d): %v to %v", x, y, before, after)
			}
			changed++
		}
	}
	t.Logf("%d pixels changed", changed)
	// The paint covers about 212,000 pixels in this photo.
	if changed < 200000 || changed > 225000 {
		t.Fatalf("unexpected paint coverage: %d pixels", changed)
	}
	for _, p := range []image.Point{seed, {1680, 245}, {2050, 480}, {1510, 470}, {2010, 610}} {
		c := dst.NRGBAAt(p.X, p.Y)
		if c.R <= c.G || c.B <= c.G || int(c.R)+5 < int(c.B) {
			t.Errorf("expected magenta paint at %v, got %v", p, c)
		}
	}
	// Independent checks catch a mask that has spread into the rest of the car.
	for part, r := range map[string]image.Rectangle{
		"rear wheel":  image.Rect(1400, 442, 1465, 496),
		"front wheel": image.Rect(1910, 625, 1982, 695),
		"tyre":        image.Rect(1920, 606, 1950, 617),
		"rear glass":  image.Rect(1505, 322, 1600, 351),
		"side window": image.Rect(1660, 375, 1740, 409),
		"windscreen":  image.Rect(1840, 345, 1945, 395),
		"bumper":      image.Rect(2080, 684, 2120, 696),
		"headlamp":    image.Rect(2089, 628, 2094, 643),
		"green car":   image.Rect(1350, 660, 1480, 750),
		"backdrop":    image.Rect(2000, 190, 2240, 330),
	} {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if a := plane.GrayAt(x, y).Y; a != 0 {
					t.Fatalf("%s picked at (%d,%d), alpha %d", part, x, y, a)
				}
			}
		}
	}
}

func TestTrackFolder(t *testing.T) {
	dir := t.TempDir()
	// Create files out of order. Only the first frame gets a seed.
	writeFrame(t, dir, "002.png", headphones(22, 5))
	writeFrame(t, dir, "000.png", headphones(0, 0))
	writeFrame(t, dir, "001.png", headphones(11, -3))
	worker := testWorker(t)
	tr := tracker{worker: worker, size: 144, seed: image.Pt(132, 115)}
	if err := tr.folder(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	if tr.seed != image.Pt(154, 120) {
		t.Fatalf("tracked seed %v, want (154,120)", tr.seed)
	}
	path := filepath.Join(dir, "out.gif")
	if err := saveGIF(path, &tr.animation); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	g, err := gif.DecodeAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 3 {
		t.Fatalf("got %d frames", len(g.Image))
	}
	for i, seed := range []image.Point{{132, 115}, {143, 112}, {154, 120}} {
		frame := g.Image[i]
		if got := color.NRGBAModel.Convert(frame.At(0, 0)); got != (color.NRGBA{0xdd, 0xee, 0xff, 255}) {
			t.Fatalf("frame %d: changed background %v", i, got)
		}
		if frame.At(seed.X, seed.Y) == g.Image[0].At(132, 115) && i != 0 {
			t.Errorf("frame %d: hue did not change", i)
		}
	}
}

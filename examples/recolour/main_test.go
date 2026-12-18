package main

import (
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	mask "github.com/eitamlabs/go-mask"
	"github.com/eitamlabs/go-mask/pick"
)

func TestTint(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 5, 3))
	red := color.NRGBA{R: 200, A: 255}
	for x := range 5 {
		src.SetNRGBA(x, 1, red)
	}
	result := mask.Result{Box: image.Rect(1, 1, 4, 2), Alpha: []byte{0, 128, 255}}
	got := tint(src, result, cycle/3)
	for x, want := range []color.NRGBA{red, red, {132, 100, 33, 255}, {65, 200, 65, 255}, red} {
		if got.At(x, 1) != want || src.NRGBAAt(x, 1) != red {
			t.Errorf("x=%d: got %v, want %v, source %v", x, got.At(x, 1), want, src.NRGBAAt(x, 1))
		}
	}
	if tint(src, result, 0).At(3, 1) != tint(src, result, cycle).At(3, 1) {
		t.Error("hue did not repeat")
	}
}

func TestFolderRejectsBadPick(t *testing.T) {
	dir := t.TempDir()
	writeFrame(t, dir, "000.png", headphones(0, 0))
	tr := tracker{size: 144, seed: image.Pt(10, 10)}
	if err := tr.folder(t.Context(), dir); !errors.Is(err, pick.ErrInvalidBox) {
		t.Fatalf("got %v, want an out-of-bounds box", err)
	}
}

func writeFrame(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestDemo(t *testing.T) {
	f, err := os.Open("demo.gif")
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(f)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != cycle || g.LoopCount != 0 {
		t.Fatalf("got %d frames, loop count %d", len(g.Image), g.LoopCount)
	}
	for i, frame := range g.Image {
		if frame.Rect != image.Rect(0, 0, 320, 240) || g.Delay[i] != delay {
			t.Fatalf("frame %d: %v, delay %d", i, frame.Rect, g.Delay[i])
		}
	}
}

package main

import (
	"errors"
	"image"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/eitamlabs/go-mask/pick"
)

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

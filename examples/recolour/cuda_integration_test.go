//go:build cuda_integration

package main

import (
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	"github.com/eitamlabs/go-cudakit"
)

func TestTrackFolder(t *testing.T) {
	dir := t.TempDir()
	// Create files out of order. Only the first frame gets a seed.
	writeFrame(t, dir, "002.png", headphones(22, 5))
	writeFrame(t, dir, "000.png", headphones(0, 0))
	writeFrame(t, dir, "001.png", headphones(11, -3))
	worker, err := cudakit.NewWorker(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := worker.Close(); err != nil {
			t.Error(err)
		}
	}()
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

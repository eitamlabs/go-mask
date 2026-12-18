package pick_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	"github.com/eitamlabs/go-mask/pick"
)

func TestRegionHalfOpenEdges(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 9, 7))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	left, right := image.Rect(0, 1, 4, 6), image.Rect(4, 1, 8, 6)
	for _, tt := range []struct {
		seed image.Point
		want image.Rectangle
		err  error
	}{
		{image.Pt(0, 1), left, nil},
		{image.Pt(3, 5), left, nil},
		{image.Pt(4, 1), right, nil},
		{image.Pt(8, 2), image.Rectangle{}, pick.ErrNoCandidate},
		{image.Pt(1, 6), image.Rectangle{}, pick.ErrNoCandidate},
		{image.Pt(9, 2), image.Rectangle{}, pick.ErrInvalidSeed},
		{image.Pt(-1, 1), image.Rectangle{}, pick.ErrInvalidSeed},
	} {
		got, err := pick.RegionPicker{}.Pick(src, tt.seed, []image.Rectangle{left, right})
		if !errors.Is(err, tt.err) || got.Box != tt.want || err == nil && got.Seed != tt.seed {
			t.Errorf("seed %v got %+v, %v, want %v, %v", tt.seed, got, err, tt.want, tt.err)
		}
	}
}

func TestRegionOverlappingCans(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 12, 9))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	seed := image.Pt(5, 4)
	left, right := image.Rect(1, 1, 7, 8), image.Rect(4, 1, 10, 8)
	small := image.Rect(4, 3, 7, 6)
	for _, boxes := range [][]image.Rectangle{{left, right}, {right, left}, {left, left}} {
		got, err := pick.RegionPicker{}.Pick(src, seed, boxes)
		if !errors.Is(err, pick.ErrTiedBoxes) || got != (pick.Region{}) {
			t.Errorf("tied boxes %v returned %+v, %v", boxes, got, err)
		}
	}
	for _, boxes := range [][]image.Rectangle{{left, right, small}, {small, right, left}, {right, small}} {
		got, err := pick.RegionPicker{}.Pick(src, seed, boxes)
		if err != nil || got.Box != small {
			t.Errorf("boxes %v returned %+v, %v, want %v", boxes, got, err, small)
		}
	}
}

func TestRegionEmptySamples(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 5, 5))
	seed := image.Pt(2, 2)
	box := src.Rect.Inset(1)
	src.SetNRGBA(2, 2, color.NRGBA{A: 255})
	for _, b := range []image.Rectangle{src.Rect, box} {
		got, err := pick.RegionPicker{}.Pick(src, seed, []image.Rectangle{b})
		if !errors.Is(err, pick.ErrEmptyRing) || got != (pick.Region{}) {
			t.Errorf("empty ring around %v returned %+v, %v", b, got, err)
		}
	}
	src.SetNRGBA(2, 2, color.NRGBA{})
	src.SetNRGBA(0, 0, color.NRGBA{A: 255})
	got, err := pick.RegionPicker{}.Pick(src, seed, []image.Rectangle{box})
	if !errors.Is(err, pick.ErrEmptyDisk) || got != (pick.Region{}) {
		t.Fatalf("empty disk returned %+v, %v", got, err)
	}
}

func TestRegionSleeveCues(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 9, 9))
	box, seed := src.Rect.Inset(2), image.Pt(4, 4)
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	src.SetNRGBA(1, 1, color.NRGBA{R: 255, A: 255})
	for _, tt := range []struct {
		name     string
		sleeve   color.NRGBA
		contrast bool
		hue      float32
	}{
		{"black sleeve", color.NRGBA{A: 255}, true, 0},
		{"weak green", color.NRGBA{R: 98, G: 100, B: 98, A: 255}, true, 1.0 / 3},
		{"red has zero hue", color.NRGBA{R: 255, A: 255}, false, 0},
		{"blue", color.NRGBA{B: 255, A: 255}, false, 2.0 / 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			draw.Draw(src, box, image.NewUniform(tt.sleeve), image.Point{}, draw.Src)
			src.SetNRGBA(seed.X, seed.Y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			got, err := pick.RegionPicker{}.Pick(src, seed, []image.Rectangle{box})
			if err != nil || got.Box != box || got.Seed != seed {
				t.Fatalf("Pick returned %+v, %v", got, err)
			}
			c := tt.sleeve
			want := [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
			if got.Material != want || got.Background != [3]float32{1, 1, 1} || got.MaterialHue != tt.hue {
				t.Errorf("unexpected disk or ring cues %+v", got)
			}
			if got.LowSaturation != tt.contrast || got.NeedsContrastMask() != tt.contrast || (got.Saturation < .08) != tt.contrast {
				t.Errorf("got %+v, want contrast mask %v", got, tt.contrast)
			}
		})
	}
}

func TestRegionPaddedRows(t *testing.T) {
	// The last row ends at the final pixel.
	src := &image.NRGBA{Rect: image.Rect(0, 0, 3, 2), Stride: 16, Pix: []byte{
		56, 59, 62, 255, 10, 11, 12, 255, 212, 214, 216, 255, 255, 0, 0, 255,
		57, 60, 63, 255, 13, 14, 15, 255, 212, 214, 216, 255,
	}}
	before := bytes.Clone(src.Pix)
	box, seed := image.Rect(1, 0, 3, 2), image.Pt(2, 1)
	picker := pick.RegionPicker{PointRadius: 0, RingThickness: 1, MinSaturation: .08}
	got, err := picker.Pick(src, seed, []image.Rectangle{box})
	if err != nil || got.Material != [3]float32{212.0 / 255, 214.0 / 255, 216.0 / 255} ||
		got.Background != [3]float32{56.0 / 255, 59.0 / 255, 62.0 / 255} || !got.NeedsContrastMask() {
		t.Fatalf("Pick returned %+v, %v", got, err)
	}
	if !bytes.Equal(src.Pix, before) {
		t.Fatal("Pick changed the source")
	}
}

func TestRegionInvalidInputs(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	seed, box := image.Pt(1, 1), src.Rect.Inset(1)
	picker := pick.RegionPicker{}
	for _, b := range []image.Rectangle{{}, image.Rect(-1, 1, 2, 2), image.Rect(1, 1, 5, 2)} {
		if _, err := picker.Pick(src, seed, []image.Rectangle{box, b}); !errors.Is(err, pick.ErrInvalidBox) {
			t.Errorf("invalid box %v returned %v", b, err)
		}
	}
	for _, bad := range []*image.NRGBA{
		nil, {Rect: src.Rect, Stride: 15, Pix: src.Pix}, {Rect: src.Rect, Stride: 16, Pix: src.Pix[:63]},
		{Rect: src.Rect, Stride: math.MaxInt, Pix: src.Pix},
	} {
		if _, err := picker.Pick(bad, seed, []image.Rectangle{box}); err == nil {
			t.Fatal("accepted an invalid source")
		}
	}
}

func TestRegionSamplingControls(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	src.SetNRGBA(1, 1, color.NRGBA{R: 200, G: 100, B: 100, A: 255})
	seed, boxes := image.Pt(1, 1), []image.Rectangle{src.Rect.Inset(1)}
	picker := pick.RegionPicker{RingThickness: 1, MinSaturation: .5}
	got, err := picker.Pick(src, seed, boxes)
	if err != nil || got.Saturation != .5 || got.NeedsContrastMask() {
		t.Fatalf("at threshold got %+v, %v", got, err)
	}
	picker.MinSaturation = math.Nextafter32(.5, 1)
	got, err = picker.Pick(src, seed, boxes)
	if err != nil || !got.NeedsContrastMask() {
		t.Fatalf("below threshold got %+v, %v", got, err)
	}
	for _, bad := range []pick.RegionPicker{
		{RingThickness: 1, MinSaturation: float32(math.NaN())},
		{RingThickness: 32, MinSaturation: .5},
		{PointRadius: -1, RingThickness: 1, MinSaturation: .5},
	} {
		if got, err := bad.Pick(src, seed, boxes); err == nil || got != (pick.Region{}) {
			t.Errorf("controls %+v returned %+v, %v", bad, got, err)
		}
	}
}

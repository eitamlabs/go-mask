package materialmask

import (
	"errors"
	"image"
	"image/color"
	"testing"
)

func TestSampleRegion(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	box, seed := image.Rect(0, 0, 3, 2), image.Pt(1, 0)
	// The lower median is black. Both visible colours are equally close.
	src.SetNRGBA(2, 0, color.NRGBA{R: 255, A: 1})
	src.SetNRGBA(0, 1, color.NRGBA{B: 255, A: 255})
	src.SetNRGBA(3, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	src.SetNRGBA(3, 1, color.NRGBA{G: 255, A: 255})
	got, err := SampleRegion(*src, box, seed, 31, 31)
	want := RegionCues{Material: [3]float32{1, 0, 0}, Background: [3]float32{0, 1, 0}, Saturation: 1}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestSampleRegionErrors(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	box := src.Rect.Inset(1)
	src.SetNRGBA(1, 1, color.NRGBA{A: 255})
	src.SetNRGBA(0, 0, color.NRGBA{A: 255})
	for _, controls := range [][2]int{{32, 1}, {0, 0}} {
		got, err := SampleRegion(*src, box, box.Min, controls[0], controls[1])
		if err == nil || errors.Is(err, ErrEmptyRing) || got != (RegionCues{}) {
			t.Errorf("controls %v returned %+v, %v", controls, got, err)
		}
	}
	src.SetNRGBA(0, 0, color.NRGBA{})
	for _, tc := range []struct {
		name string
		box  image.Rectangle
		err  error
	}{
		{"no room", src.Rect, ErrEmptyRing},
		{"hidden ring", box, ErrEmptyRing},
		{"hidden seed", image.Rect(0, 0, 1, 1), ErrEmptyDisk},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SampleRegion(*src, tc.box, tc.box.Min, 0, 1)
			if !errors.Is(err, tc.err) || got != (RegionCues{}) {
				t.Fatalf("got %+v, %v, want %v", got, err, tc.err)
			}
		})
	}
}

func TestHueSaturation(t *testing.T) {
	for _, tc := range []struct {
		rgb             [3]float32
		hue, saturation float32
	}{
		{[3]float32{}, 0, 0},
		{[3]float32{.5, .5, .5}, 0, 0},
		{[3]float32{1, 0, 1}, 5.0 / 6, 1},
		{[3]float32{.5, 1, .5}, 1.0 / 3, .5},
		{[3]float32{0, 0, 1}, 2.0 / 3, 1},
	} {
		hue, sat := HueSaturation(tc.rgb)
		if hue != tc.hue || sat != tc.saturation {
			t.Errorf("RGB %v got %v, %v, want %v, %v", tc.rgb, hue, sat, tc.hue, tc.saturation)
		}
	}
}

package frame

import (
	"image"
	"testing"
)

func TestViewRows(t *testing.T) {
	for _, size := range []int{28, 32, 48} {
		src := &image.NRGBA{Rect: image.Rect(0, 0, 3, 2), Stride: 16, Pix: make([]byte, size)}
		got, err := View(src)
		if err != nil || got.Rect != src.Rect || got.Stride != src.Stride ||
			len(got.Pix) != 28 || cap(got.Pix) != 28 || &got.Pix[0] != &src.Pix[0] {
			t.Errorf("size %d returned %+v, %v", size, got, err)
		}
	}
}

func TestViewInvalid(t *testing.T) {
	rect := image.Rect(0, 0, 3, 2)
	for _, tc := range []struct {
		name string
		src  *image.NRGBA
	}{
		{"nil", nil},
		{"empty", &image.NRGBA{}},
		{"offset", &image.NRGBA{Rect: rect.Add(image.Pt(1, 0)), Stride: 12, Pix: make([]byte, 24)}},
		{"too wide", image.NewNRGBA(image.Rect(0, 0, 16385, 1))},
		{"too tall", image.NewNRGBA(image.Rect(0, 0, 1, 16385))},
		{"short stride", &image.NRGBA{Rect: rect, Stride: 11, Pix: make([]byte, 24)}},
		{"short first row", &image.NRGBA{Rect: rect, Stride: 16, Pix: make([]byte, 11)}},
		{"short last row", &image.NRGBA{Rect: rect, Stride: 16, Pix: make([]byte, 27)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := View(tc.src)
			if err == nil || got.Pix != nil || got.Stride != 0 || got.Rect != (image.Rectangle{}) {
				t.Fatalf("invalid frame returned %+v, %v", got, err)
			}
		})
	}
}

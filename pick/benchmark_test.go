package pick

import (
	"image"
	"image/color"
	"testing"
)

func BenchmarkPick(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 640, 480))
	seed := image.Pt(320, 240)
	boxes := []image.Rectangle{src.Rect, image.Rect(272, 192, 368, 288)}
	for _, name := range []string{"flat", "textured"} {
		b.Run(name, func(b *testing.B) {
			for y := range src.Rect.Dy() {
				for x := range src.Rect.Dx() {
					c := color.NRGBA{R: 112, G: 123, B: 134, A: 255}
					if name == "textured" {
						c.R, c.G, c.B = byte(x*y), byte(x+3*y), byte(7*x-y)
					}
					src.SetNRGBA(x, y, c)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := (RegionPicker{}).Pick(src, seed, boxes); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkShift(b *testing.B) {
	bounds, box := image.Rect(0, 0, 640, 480), image.Rect(272, 192, 368, 288)
	p := DefaultShiftParams()
	stats := [4]uint64{5000000, 1200, 100, 125}
	b.ReportAllocs()
	for b.Loop() {
		grid, err := p.samples(bounds, box)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := grid.match("frame", stats); err != nil {
			b.Fatal(err)
		}
	}
}

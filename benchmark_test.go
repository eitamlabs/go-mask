package mask

import (
	"image"
	"testing"
)

func BenchmarkPackRGBA(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 640, 480))
	for _, tc := range []struct {
		name string
		box  image.Rectangle
	}{
		{"crop", image.Rect(272, 192, 368, 288)},
		{"full width", image.Rect(0, 192, 640, 288)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				packRGBA(*src, tc.box)
			}
		})
	}
}

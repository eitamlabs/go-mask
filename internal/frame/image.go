// Package frame validates borrowed source pixels.
package frame

import (
	"errors"
	"image"
	"math"
)

// View borrows straight RGBA8 rows. The last row can omit its padding.
func View(src *image.NRGBA) (image.NRGBA, error) {
	if src == nil || src.Rect.Min != (image.Point{}) || src.Rect.Empty() {
		return image.NRGBA{}, errors.New("mask: expected a nonempty image with a zero origin")
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w > 16384 || h > 16384 || w*h > 16<<20 {
		return image.NRGBA{}, errors.New("mask: source exceeds the frame limits")
	}
	if src.Stride < 4*w || src.Stride > math.MaxInt32 || len(src.Pix) < 4*w ||
		h-1 > (len(src.Pix)-4*w)/src.Stride {
		return image.NRGBA{}, errors.New("mask: invalid stride or incomplete rows")
	}
	end := (h-1)*src.Stride + 4*w
	return image.NRGBA{Pix: src.Pix[:end:end], Stride: src.Stride, Rect: src.Rect}, nil
}

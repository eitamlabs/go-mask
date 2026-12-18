// Package materialmask samples material and background colours.
package materialmask

import (
	"errors"
	"image"
	"iter"
)

var (
	ErrEmptyDisk = errors.New("pick: no visible material pixels")
	ErrEmptyRing = errors.New("pick: no visible background pixels")
)

// RegionCues holds normalized colours from the seed and background ring.
type RegionCues struct {
	Material, Background    [3]float32
	MaterialHue, Saturation float32
}

// SampleRegion samples a validated source, box and seed.
func SampleRegion(src image.NRGBA, box image.Rectangle, seed image.Point, radius, thickness int) (RegionCues, error) {
	if radius < 0 || radius > 31 || thickness < 1 || thickness > 31 {
		return RegionCues{}, errors.New("pick: radius must be 0 to 31 and ring thickness 1 to 31")
	}
	ring := box.Inset(-thickness).Intersect(src.Rect)
	if ring == box {
		return RegionCues{}, ErrEmptyRing
	}
	disk := image.Rect(seed.X-radius, seed.Y-radius, seed.X+radius+1, seed.Y+radius+1).Intersect(box)
	material, ok := representative(src, disk, image.Rectangle{})
	if !ok {
		return RegionCues{}, ErrEmptyDisk
	}
	background, ok := representative(src, ring, box)
	if !ok {
		return RegionCues{}, ErrEmptyRing
	}
	hue, saturation := HueSaturation(material)
	return RegionCues{Material: material, Background: background, MaterialHue: hue, Saturation: saturation}, nil
}

// Visit visible pixels in row order, skipping the interior of the ring.
func pixels(src image.NRGBA, bounds, omit image.Rectangle) iter.Seq[[3]byte] {
	return func(yield func([3]byte) bool) {
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if image.Pt(x, y).In(omit) {
					x = omit.Max.X - 1
					continue
				}
				i := src.PixOffset(x, y)
				if src.Pix[i+3] != 0 && !yield([3]byte{src.Pix[i], src.Pix[i+1], src.Pix[i+2]}) {
					return
				}
			}
		}
	}
}

// Choose the first visible pixel nearest the lower median of each channel.
func representative(src image.NRGBA, bounds, omit image.Rectangle) ([3]float32, bool) {
	sample := pixels(src, bounds, omit)
	var hist [3][256]int
	count := 0
	for pixel := range sample {
		count++
		for i, channel := range pixel {
			hist[i][channel]++
		}
	}
	if count == 0 {
		return [3]float32{}, false
	}
	var target [3]int
	for i := range hist {
		left := (count - 1) / 2
		for value, n := range hist[i][:] {
			left -= n
			if left < 0 {
				target[i] = value
				break
			}
		}
	}
	var best [3]byte
	distance := 3*255*255 + 1
	for pixel := range sample {
		d := 0
		for i, channel := range pixel {
			diff := int(channel) - target[i]
			d += diff * diff
		}
		if d < distance {
			best, distance = pixel, d
			if d == 0 {
				break
			}
		}
	}
	return [3]float32{float32(best[0]) / 255, float32(best[1]) / 255, float32(best[2]) / 255}, true
}

// HueSaturation matches the materialCues kernel for normalized RGB.
func HueSaturation(rgb [3]float32) (hue, saturation float32) {
	r, g, b := rgb[0], rgb[1], rgb[2]
	hi := max(r, g, b)
	delta := hi - min(r, g, b)
	if delta >= 0.00001 {
		switch hi {
		case r:
			hue = (g - b) / delta
		case g:
			hue = (b-r)/delta + 2
		default:
			hue = (r-g)/delta + 4
		}
		hue /= 6
		if hue < 0 {
			hue++
		}
	}
	if hi > 0.00001 {
		saturation = delta / hi
	}
	return hue, saturation
}

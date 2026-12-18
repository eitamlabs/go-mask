package mask

import (
	"image"
	"math"

	"github.com/eitamlabs/go-mask/internal/materialmask"
)

// Reference computes material alpha for a valid request on the CPU.
func Reference(req Request) []byte {
	p := req.Params
	if p == (Params{}) {
		p = DefaultParams()
	}
	r, src := req.Region, req.Source
	box, width, height := r.Box, src.Rect.Dx(), src.Rect.Dy()
	evidence := make([]byte, width*height)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			c := src.NRGBAAt(x, y)
			rgb := [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
			value := foregroundSupport(rgb[0], rgb[1], rgb[2], r.Background, p) * (float32(c.A) / 255)
			if !r.NeedsContrastMask() {
				value *= colorSupport(rgb, r.MaterialHue, p)
			}
			evidence[y*width+x] = quantize(value)
		}
	}
	if p.CloseRadius > 0 {
		scratch := make([]byte, len(evidence))
		for _, maximum := range []bool{true, false} {
			filterHorizontal(scratch, evidence, width, height, p.CloseRadius, maximum)
			filterVertical(evidence, scratch, width, height, p.CloseRadius, maximum)
		}
	}
	alpha := image.NewGray(box)
	featherEvidence(alpha, evidence, width, height, p.FeatherRadius)
	return alpha.Pix
}

const byteScale = float32(255)

func foregroundSupport(r, g, b float32, background [3]float32, params Params) float32 {
	dr := float32(r - background[0])
	dg := float32(g - background[1])
	db := float32(b - background[2])
	rr := float32(dr * dr)
	gg := float32(dg * dg)
	bb := float32(db * db)
	sum := float32(float32(rr+gg) + bb)
	mean := float32(sum / float32(3))
	distance := float32(math.Sqrt(float64(mean)))
	return smoothstep(params.BackgroundNear, params.BackgroundFar, distance)
}

func colorSupport(rgb [3]float32, materialHue float32, params Params) float32 {
	hue, saturation := materialmask.HueSaturation(rgb)
	difference := float32(hue - materialHue)
	if difference < 0 {
		difference = float32(-difference)
	}
	wrapped := float32(1 - difference)
	hueDistance := difference
	if wrapped < hueDistance {
		hueDistance = wrapped
	}
	hueSupport := float32(1 - smoothstep(params.HueNear, params.HueFar, hueDistance))
	saturationSupport := smoothstep(params.SaturationNear, params.SaturationFull, saturation)
	return float32(hueSupport * saturationSupport)
}

func smoothstep(near, far, value float32) float32 {
	numerator := float32(value - near)
	denominator := float32(far - near)
	t := float32(numerator / denominator)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	square := float32(t * t)
	twice := float32(2 * t)
	curve := float32(3 - twice)
	return float32(square * curve)
}

func quantize(value float32) byte {
	if value < 0 {
		value = 0
	} else if value > 1 {
		value = 1
	}
	scaled := float32(value * byteScale)
	return byte(scaled)
}

func filterHorizontal(dst, source []byte, width, height, radius int, maximum bool) {
	for y := 0; y < height; y++ {
		row := y * width
		for x := 0; x < width; x++ {
			value := byte(255)
			if maximum {
				value = 0
			}
			for offset := -radius; offset <= radius; offset++ {
				sampleX := clampInt(x+offset, 0, width-1)
				value = selectByte(value, source[row+sampleX], maximum)
			}
			dst[row+x] = value
		}
	}
}

func filterVertical(dst, source []byte, width, height, radius int, maximum bool) {
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := byte(255)
			if maximum {
				value = 0
			}
			for offset := -radius; offset <= radius; offset++ {
				sampleY := clampInt(y+offset, 0, height-1)
				value = selectByte(value, source[sampleY*width+x], maximum)
			}
			dst[y*width+x] = value
		}
	}
}

func selectByte(current, candidate byte, maximum bool) byte {
	if maximum {
		if candidate > current {
			return candidate
		}
		return current
	}
	if candidate < current {
		return candidate
	}
	return current
}

func featherEvidence(dst *image.Gray, source []byte, frameWidth, frameHeight, radius int) {
	diameter := 2*radius + 1
	denominator := diameter * diameter
	width := dst.Rect.Dx()
	for y := dst.Rect.Min.Y; y < dst.Rect.Max.Y; y++ {
		for x := dst.Rect.Min.X; x < dst.Rect.Max.X; x++ {
			sum := 0
			for offsetY := -radius; offsetY <= radius; offsetY++ {
				sampleY := clampInt(y+offsetY, 0, frameHeight-1)
				row := sampleY * frameWidth
				for offsetX := -radius; offsetX <= radius; offsetX++ {
					sampleX := clampInt(x+offsetX, 0, frameWidth-1)
					sum += int(source[row+sampleX])
				}
			}
			dst.Pix[(y-dst.Rect.Min.Y)*width+x-dst.Rect.Min.X] = byte(sum / denominator)
		}
	}
}

func clampInt(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

package mask

import (
	"math"

	"github.com/eitamlabs/go-mask/internal/materialmask"
)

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

package mask

import (
	"errors"
	"image"

	"github.com/eitamlabs/go-mask/pick"
)

// Params controls normalized colour thresholds and cleanup radii in pixels.
type Params struct {
	BackgroundNear float32
	BackgroundFar  float32
	HueNear        float32
	HueFar         float32
	SaturationNear float32
	SaturationFull float32
	CloseRadius    int
	FeatherRadius  int
}

// DefaultParams returns the thresholds and cleanup radii used by RunRGBA.
func DefaultParams() Params {
	return Params{
		BackgroundNear: 0.035, BackgroundFar: 0.20, HueNear: 0.045, HueFar: 0.16,
		SaturationNear: 0.045, SaturationFull: 0.28, CloseRadius: 8, FeatherRadius: 2,
	}
}

func (p Params) validate(bounds image.Rectangle, r pick.Region) error {
	for _, value := range r.Background {
		if !(value >= 0 && value <= 1) {
			return errors.New("mask: background must be in [0, 1]")
		}
	}
	if !(r.MaterialHue >= 0 && r.MaterialHue < 1) {
		return errors.New("mask: material hue must be in [0, 1)")
	}
	for _, pair := range [][2]float32{
		{p.BackgroundNear, p.BackgroundFar},
		{p.HueNear, p.HueFar},
		{p.SaturationNear, p.SaturationFull},
	} {
		if !(0 <= pair[0] && pair[0] < pair[1] && pair[1] <= 1) {
			return errors.New("mask: thresholds must increase within [0, 1]")
		}
	}
	if p.CloseRadius < 0 || p.CloseRadius > 31 || p.FeatherRadius < 0 || p.FeatherRadius > 31 {
		return errors.New("mask: cleanup radii must be in [0, 31]")
	}
	// Frame and radius limits bound both products well below uint64 overflow.
	var visits uint64
	if p.CloseRadius > 0 {
		visits = uint64(bounds.Dx()*bounds.Dy()) * 4 * uint64(2*p.CloseRadius+1)
	}
	if p.FeatherRadius > 0 {
		diameter := uint64(2*p.FeatherRadius + 1)
		visits += uint64(r.Box.Dx()*r.Box.Dy()) * diameter * diameter
	}
	if visits > 256<<20 {
		return errors.New("mask: cleanup exceeds 256 Mi sample visits")
	}
	return nil
}

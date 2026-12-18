// Package pick selects regions in oriented source pixels.
package pick

import (
	"errors"
	"image"

	"github.com/eitamlabs/go-mask/internal/frame"
	"github.com/eitamlabs/go-mask/internal/materialmask"
)

var (
	ErrInvalidSeed = errors.New("pick: seed outside source")
	ErrInvalidBox  = errors.New("pick: empty box or box outside source")
	ErrNoCandidate = errors.New("pick: no box contains the seed")
	ErrTiedBoxes   = errors.New("pick: equally small boxes contain the seed")
	ErrEmptyDisk   = materialmask.ErrEmptyDisk
	ErrEmptyRing   = materialmask.ErrEmptyRing
)

// Region carries the seed, half-open box and normalized RGB and HSV cues.
type Region struct {
	Seed                    image.Point
	Box                     image.Rectangle
	Material, Background    [3]float32
	MaterialHue, Saturation float32
	LowSaturation           bool
}

// NeedsContrastMask reports when the mask should ignore MaterialHue.
func (r Region) NeedsContrastMask() bool { return r.LowSaturation }

// RegionPicker samples the seed and an outer ring. The zero value uses
// radius 2, thickness 4 and minimum saturation 0.08.
type RegionPicker struct {
	PointRadius   int     // 0 to 31 pixels
	RingThickness int     // 1 to 31 pixels
	MinSaturation float32 // (0, 1]
}

// Pick selects the unique smallest box containing seed. It borrows a zero-origin
// straight RGBA8 image for the call and returns no region on a tie.
func (p RegionPicker) Pick(src *image.NRGBA, seed image.Point, boxes []image.Rectangle) (Region, error) {
	return p.PickDebug(src, seed, boxes, nil)
}

// PickDebug makes the same selection as Pick. For a valid frame and seed it
// reports each input box in order. The score is the smallest eligible area
// divided by the box area, or zero for an ineligible box. Only the winner has
// an empty rejection. A nil report disables diagnostics.
func (p RegionPicker) PickDebug(src *image.NRGBA, seed image.Point, boxes []image.Rectangle,
	report func(box image.Rectangle, score float64, rejection string)) (Region, error) {
	source, err := frame.View(src)
	if err != nil {
		return Region{}, err
	}
	if !seed.In(source.Rect) {
		return Region{}, ErrInvalidSeed
	}
	box, err := smallestContaining(source.Rect, seed, boxes)
	var region Region
	if err == nil {
		region, err = p.sample(source, box, seed)
	}
	if report != nil {
		reportBoxes(source.Rect, seed, boxes, box, err, report)
	}
	return region, err
}

func (p RegionPicker) sample(source image.NRGBA, box image.Rectangle, seed image.Point) (Region, error) {
	if p == (RegionPicker{}) {
		p = RegionPicker{PointRadius: 2, RingThickness: 4, MinSaturation: 0.08}
	}
	if !(p.MinSaturation > 0 && p.MinSaturation <= 1) {
		return Region{}, errors.New("pick: minimum saturation must be in (0, 1]")
	}
	cues, err := materialmask.SampleRegion(source, box, seed, p.PointRadius, p.RingThickness)
	if err != nil {
		return Region{}, err
	}
	return Region{
		Seed: seed, Box: box, Material: cues.Material, Background: cues.Background,
		MaterialHue: cues.MaterialHue, Saturation: cues.Saturation,
		LowSaturation: cues.Saturation < p.MinSaturation,
	}, nil
}

func smallestContaining(bounds image.Rectangle, seed image.Point, boxes []image.Rectangle) (image.Rectangle, error) {
	var best image.Rectangle
	var tied bool
	for _, box := range boxes {
		if box.Empty() || !box.In(bounds) {
			return image.Rectangle{}, ErrInvalidBox
		}
		if !seed.In(box) {
			continue
		}
		area, minimum := box.Dx()*box.Dy(), best.Dx()*best.Dy()
		switch {
		case best.Empty() || area < minimum:
			best, tied = box, false
		case area == minimum:
			tied = true
		}
	}
	if best.Empty() {
		return image.Rectangle{}, ErrNoCandidate
	}
	if tied {
		return best, ErrTiedBoxes
	}
	return best, nil
}

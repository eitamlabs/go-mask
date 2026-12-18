package pick_test

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/eitamlabs/go-mask/pick"
)

// referenceShift computes the expected shift in Go for valid inputs.
func referenceShift(req pick.ShiftRequest) (pick.Shift, error) {
	p := req.Params
	if p == (pick.ShiftParams{}) {
		p = pick.ShiftParams{SearchRadius: 24, SampleStride: 4, MinContrast: 2, MinDistinction: 1.15}
	}
	prev, curr := req.Previous, req.Current
	radius, step := p.SearchRadius, p.SampleStride
	support := prev.Rect.Inset(radius)
	var samples []image.Point
	var sums, squares [3]uint64
	for y := req.Box.Min.Y + step/2; y < req.Box.Max.Y; y += step {
		for x := req.Box.Min.X + step/2; x < req.Box.Max.X; x += step {
			if !image.Pt(x, y).In(support) {
				continue
			}
			samples = append(samples, image.Pt(x, y))
			i := prev.PixOffset(x, y)
			for c := range 3 {
				v := uint64(prev.Pix[i+c])
				sums[c] += v
				squares[c] += v * v
			}
		}
	}
	n := uint64(len(samples))
	var numerator uint64
	for c := range 3 {
		numerator += n*squares[c] - sums[c]*sums[c]
	}
	minimum := float64(p.MinContrast)
	if float64(numerator) < minimum*minimum*float64(3*n*n) {
		return pick.Shift{}, pick.ErrLowTexture
	}

	type candidate struct {
		sad    uint64
		dx, dy int
	}
	var ranking []candidate
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			var sad uint64
			for _, pt := range samples {
				i := prev.PixOffset(pt.X, pt.Y)
				j := curr.PixOffset(pt.X+dx, pt.Y+dy)
				for c := range 3 {
					sad += uint64(abs(int(prev.Pix[i+c]) - int(curr.Pix[j+c])))
				}
			}
			ranking = append(ranking, candidate{sad, dx, dy})
		}
	}
	slices.SortFunc(ranking, func(a, b candidate) int {
		return cmp.Or(cmp.Compare(a.sad, b.sad), cmp.Compare(abs(a.dx)+abs(a.dy), abs(b.dx)+abs(b.dy)),
			cmp.Compare(a.dy, b.dy), cmp.Compare(a.dx, b.dx))
	})
	best := ranking[0]
	if abs(best.dx) == radius || abs(best.dy) == radius {
		return pick.Shift{}, pick.ErrSearchLimit
	}
	// At most nine placements belong to the winning neighborhood.
	for _, second := range ranking[1:10] {
		if abs(second.dx-best.dx) <= 1 && abs(second.dy-best.dy) <= 1 {
			continue
		}
		if second.sad == best.sad {
			break
		}
		ratio := math.Inf(1)
		if best.sad > 0 {
			ratio = float64(second.sad) / float64(best.sad)
		}
		if ratio < float64(p.MinDistinction) {
			break
		}
		return pick.Shift{FrameID: req.FrameID, DX: int32(best.dx), DY: int32(best.dy), Confidence: float32(ratio)}, nil
	}
	return pick.Shift{}, pick.ErrIndistinct
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

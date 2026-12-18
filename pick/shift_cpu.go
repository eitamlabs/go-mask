package pick

import (
	"context"
	"image"
	"math"
)

func (g sampleGrid) searchCPU(ctx context.Context, prev, curr image.NRGBA) [4]uint64 {
	type sample struct {
		offset int
		rgb    [3]byte
	}
	samples := make([]sample, 0, g.cols*g.rows)
	var sums, squares [3]uint64
	for row := range g.rows {
		for col := range g.cols {
			x, y := g.first.X+col*g.SampleStride, g.first.Y+row*g.SampleStride
			i := prev.PixOffset(x, y)
			s := sample{curr.PixOffset(x, y), [3]byte(prev.Pix[i : i+3])}
			samples = append(samples, s)
			for c, b := range s.rgb {
				v := uint64(b)
				sums[c] += v
				squares[c] += v * v
			}
		}
	}
	var contrast uint64
	for c := range sums {
		contrast += uint64(len(samples))*squares[c] - sums[c]*sums[c]
	}
	radius := g.SearchRadius
	side := 2*radius + 1
	scores := make([]uint64, side*side)
	best, distance := 0, 2*radius+1
	for i := range scores {
		if ctx.Err() != nil {
			return [4]uint64{}
		}
		dx, dy := i%side-radius, i/side-radius
		offset := dy*curr.Stride + 4*dx
		var sad uint64
		for _, s := range samples {
			start := s.offset + offset
			pixel := curr.Pix[start : start+3]
			for k, b := range s.rgb {
				diff := int(b) - int(pixel[k])
				sad += uint64(max(diff, -diff))
			}
		}
		scores[i] = sad
		d := max(dx, -dx) + max(dy, -dy)
		if sad < scores[best] || sad == scores[best] && d < distance {
			best, distance = i, d
		}
	}
	second := uint64(math.MaxUint64)
	for i, score := range scores {
		dx, dy := i%side-best%side, i/side-best/side
		if max(dx, -dx, dy, -dy) > 1 {
			second = min(second, score)
		}
	}
	return [4]uint64{contrast, uint64(best), scores[best], second}
}

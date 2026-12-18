package mask

import (
	"context"
	"image"
	"runtime"
	"sync"

	"github.com/eitamlabs/go-mask/pick"
)

// Divide independent rows (or columns) into contiguous strips.
func parallel(ctx context.Context, lines, width int, run func(int)) error {
	workers := min(lines, runtime.GOMAXPROCS(0), 1+lines*width/4096)
	strip := func(first, end int) {
		for i := first; i < end && ctx.Err() == nil; i++ {
			run(i)
		}
	}
	var wg sync.WaitGroup
	for i := 1; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			strip(i*lines/workers, (i+1)*lines/workers)
		}()
	}
	strip(0, lines/workers)
	wg.Wait()
	return ctx.Err()
}

func cropMask(ctx context.Context, src image.NRGBA, r pick.Region, p Params) ([]byte, error) {
	// Evidence outside the box is zero. Erosion needs one dilation radius
	// beyond the feather samples. Only a physical frame edge may clamp.
	box := r.Box
	padded := box.Inset(-p.CloseRadius - p.FeatherRadius).Intersect(src.Rect)
	w, h := padded.Dx(), padded.Dy()
	a := make([]byte, w*h)
	offset := box.Min.Sub(padded.Min)
	contrast := r.NeedsContrastMask()
	err := parallel(ctx, box.Dy(), box.Dx(), func(y int) {
		row := (y+offset.Y)*w + offset.X
		i := src.PixOffset(box.Min.X, box.Min.Y+y)
		for x := range box.Dx() {
			v := src.Pix[i : i+4]
			rgb := [3]float32{float32(v[0]) / 255, float32(v[1]) / 255, float32(v[2]) / 255}
			value := foregroundSupport(rgb[0], rgb[1], rgb[2], r.Background, p) * (float32(v[3]) / 255)
			if !contrast {
				value *= colorSupport(rgb, r.MaterialHue, p)
			}
			a[row+x] = quantize(value)
			i += 4
		}
	})
	if err != nil {
		return nil, err
	}
	if radius := p.CloseRadius; radius > 0 {
		b := make([]byte, len(a))
		for _, maximum := range []bool{true, false} {
			if err := parallel(ctx, h, w, func(y int) { extrema(b[y*w:], a[y*w:], w, 1, radius, maximum) }); err != nil {
				return nil, err
			}
			if err := parallel(ctx, w, h, func(x int) { extrema(a[x:], b[x:], h, w, radius, maximum) }); err != nil {
				return nil, err
			}
		}
	}
	if padded == box && p.FeatherRadius == 0 {
		return a, nil
	}
	// Preserve the full horizontal sum until the final integer division.
	radius := p.FeatherRadius
	width := box.Dx()
	sums := make([]uint16, h*width)
	if err := parallel(ctx, h, w, func(y int) {
		row := a[y*w : (y+1)*w]
		sum := 0
		for x := offset.X - radius; x <= offset.X+radius; x++ {
			sum += int(row[max(0, min(w-1, x))])
		}
		for x := range width {
			sums[y*width+x] = uint16(sum)
			sum += int(row[min(w-1, offset.X+x+radius+1)]) - int(row[max(0, offset.X+x-radius)])
		}
	}); err != nil {
		return nil, err
	}
	out := make([]byte, width*box.Dy())
	diameter := 2*radius + 1
	err = parallel(ctx, box.Dy(), width, func(y int) {
		for x := range width {
			sum := 0
			for j := offset.Y + y - radius; j <= offset.Y+y+radius; j++ {
				sum += int(sums[max(0, min(j, h-1))*width+x])
			}
			out[y*width+x] = byte(sum / (diameter * diameter))
		}
	})
	return out, err
}

// A monotone queue holds at most 2*radius+1 (63) sample indices.
// Repeating the nearest edge cannot change a minimum or maximum.
func extrema(dst, src []byte, n, stride, radius int, maximum bool) {
	var q [64]int
	head, tail, next := 0, 0, 0
	for x := range n {
		if head < tail && q[head&63] < x-radius {
			head++
		}
		for ; next <= min(n-1, x+radius); next++ {
			v := src[next*stride]
			for head < tail {
				last := src[q[(tail-1)&63]*stride]
				if maximum && last > v || !maximum && last < v {
					break
				}
				tail--
			}
			q[tail&63] = next
			tail++
		}
		dst[x*stride] = src[q[head&63]*stride]
	}
}

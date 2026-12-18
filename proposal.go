package mask

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/internal/frame"
	"github.com/eitamlabs/go-mask/internal/materialmask"
)

// Proposal describes a connected foreground mask in source pixels. Runs are
// disjoint filled rectangles, including partial tiles along the frame edges.
// Outline is the clockwise exterior polygon, without a repeated last vertex.
type Proposal struct {
	Box        image.Rectangle
	Area       int
	Runs       []image.Rectangle
	Outline    []image.Point
	Mean       color.NRGBA
	Hue        float64 // hue of the mean RGB in turns, zero for grey
	Elongation float64 // major/minor axis ratio from the second moments
	Aspect     float64 // box width/height
}

// Propose finds objects without a seed. Pass a reusable worker for CUDA, or
// nil for CPU. A failed GPU job falls back to CPU unless ctx was cancelled.
// Results are owned by the caller and ordered by first foreground sample.
func Propose(ctx context.Context, worker Worker, source *image.NRGBA) ([]Proposal, error) {
	if ctx == nil {
		return nil, errors.New("mask: context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	src, err := frame.View(source)
	if err != nil {
		return nil, err
	}
	g := newGrid(src)
	worker = optionalWorker(worker)
	if worker != nil {
		err = worker.Do(ctx, func(s *cudakit.Session) error { return g.foregroundCUDA(ctx, s, src) })
	}
	if worker == nil || err != nil {
		if err := g.foregroundCPU(ctx, src); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return g.components(ctx, src)
}

// VisitProposals streams geometry and colour to consumers that don't need
// the mask runs. Only Source is used from the request.
func (req Request) VisitProposals(ctx context.Context, worker Worker,
	visit func(box image.Rectangle, area int, outline []image.Point, mean color.NRGBA, hue, elongation, aspect float64)) error {
	if visit == nil {
		return errors.New("mask: visitor required")
	}
	objects, err := Propose(ctx, worker, req.Source)
	if err != nil {
		return err
	}
	for _, o := range objects {
		if err := ctx.Err(); err != nil {
			return err
		}
		visit(o.Box, o.Area, o.Outline, o.Mean, o.Hue, o.Elongation, o.Aspect)
	}
	return nil
}

type grid struct {
	w, h, step int
	rgb        [3]int
	threshold  int
	support    []byte
}

// The mat should occupy most of the visible frame. Use channel medians
// and median absolute deviation so a phone or a bright sleeve can't pull
// the estimate toward its colour. Sample on a coarser grid than the mask.
func newGrid(src image.NRGBA) grid {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	step := max(1, (max(w, h)+639)/640)
	g := grid{w: (w + step - 1) / step, h: (h + step - 1) / step, step: step}
	g.support = make([]byte, g.w*g.h)
	var hist [3][256]int
	count := 0
	for y := 0; y < h; y += max(1, h/64) {
		for x := 0; x < w; x += max(1, w/96) {
			i := src.PixOffset(x, y)
			if src.Pix[i+3] == 0 {
				continue
			}
			for k := range 3 {
				hist[k][src.Pix[i+k]]++
			}
			count++
		}
	}
	median := func(bins [256]int) int {
		n := 0
		for v, f := range bins {
			n += f
			if 2*n >= count {
				return v
			}
		}
		return 0
	}
	noise := 0
	for k := range hist {
		mid := median(hist[k])
		g.rgb[k] = mid
		var dev [256]int
		for v, n := range hist[k] {
			dev[max(mid-v, v-mid)] += n
		}
		noise = max(noise, median(dev))
	}
	// Squared RGB distance plus the squared change in channel spread.
	// The latter retains coloured parts on a mat of similar brightness.
	tolerance := min(65, max(24, 4*noise))
	g.threshold = 3 * tolerance * tolerance
	return g
}

func (g grid) foregroundCPU(ctx context.Context, src image.NRGBA) error {
	return parallel(ctx, g.h, g.w, func(y int) {
		i := src.PixOffset(0, y*g.step)
		for x := range g.w {
			c := src.Pix[i : i+4]
			dr, dg, db := int(c[0])-g.rgb[0], int(c[1])-g.rgb[1], int(c[2])-g.rgb[2]
			spread := max(dr, dg, db) - min(dr, dg, db)
			value := byte(0)
			if c[3] != 0 && dr*dr+dg*dg+db*db+spread*spread > g.threshold {
				value = 1
			}
			g.support[y*g.w+x] = value
			i += 4 * g.step
		}
	})
}

func (g grid) components(ctx context.Context, src image.NRGBA) ([]Proposal, error) {
	var objects []Proposal
	var spans []image.Rectangle
	for i, v := range g.support {
		if i%g.w == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if v != 1 {
			continue
		}
		spans = spans[:0]
		// Flood by runs, marking this component with 2 until traced.
		take := func(x, y int) int {
			row := g.support[y*g.w : (y+1)*g.w]
			left := x
			for left > 0 && row[left-1] == 1 {
				left--
			}
			for x < g.w && row[x] == 1 {
				x++
			}
			for j := left; j < x; j++ {
				row[j] = 2
			}
			spans = append(spans, image.Rect(left, y, x, y+1))
			return x
		}
		take(i%g.w, i/g.w)
		count := 0
		for j := 0; j < len(spans); j++ {
			s := spans[j]
			count += s.Dx()
			for _, y := range [2]int{s.Min.Y - 1, s.Min.Y + 1} {
				if y < 0 || y >= g.h {
					continue
				}
				for x := s.Min.X; x < s.Max.X; {
					if g.support[y*g.w+x] == 1 {
						x = take(x, y)
					} else {
						x++
					}
				}
			}
		}
		if count >= 9 {
			objects = append(objects, g.describe(src, spans))
		}
		for _, s := range spans {
			clear(g.support[s.Min.Y*g.w+s.Min.X : s.Min.Y*g.w+s.Max.X])
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return objects, nil
}

func (g grid) describe(src image.NRGBA, spans []image.Rectangle) Proposal {
	o := Proposal{Runs: make([]image.Rectangle, len(spans)), Outline: g.trace(spans[0].Min, src.Rect.Max)}
	var sums [3]int64
	var sx, sy, xx, yy, xy float64
	for j, s := range spans {
		rect := image.Rectangle{Min: s.Min.Mul(g.step), Max: s.Max.Mul(g.step)}.Intersect(src.Rect)
		o.Runs[j] = rect
		o.Box = o.Box.Union(rect)
		// Weight clipped tiles by their actual area, with continuous
		// rectangle moments so even one-tile-wide wires have finite axes.
		for x := rect.Min.X; x < rect.Max.X; x += g.step {
			w, h := min(g.step, rect.Max.X-x), rect.Dy()
			area := w * h
			o.Area += area
			i := src.PixOffset(x, rect.Min.Y)
			for k := range 3 {
				sums[k] += int64(src.Pix[i+k]) * int64(area)
			}
			a, u, v := float64(area), float64(x)+float64(w)/2, float64(rect.Min.Y)+float64(h)/2
			sx += u * a
			sy += v * a
			xx += (u*u + float64(w*w)/12) * a
			yy += (v*v + float64(h*h)/12) * a
			xy += u * v * a
		}
	}
	n := float64(o.Area)
	xx = xx/n - (sx/n)*(sx/n)
	yy = yy/n - (sy/n)*(sy/n)
	xy = xy/n - (sx/n)*(sy/n)
	d := math.Hypot(xx-yy, 2*xy)
	o.Elongation = math.Sqrt((xx + yy + d) / max(1e-9, xx+yy-d))
	o.Aspect = float64(o.Box.Dx()) / float64(o.Box.Dy())
	channel := func(k int) byte { return byte((sums[k] + int64(o.Area/2)) / int64(o.Area)) }
	o.Mean = color.NRGBA{channel(0), channel(1), channel(2), 255}
	hue, _ := materialmask.HueSaturation([3]float32{float32(o.Mean.R) / 255, float32(o.Mean.G) / 255, float32(o.Mean.B) / 255})
	o.Hue = float64(hue)
	return o
}

// Walk grid edges with foreground on the right. Emit only turns.
func (g grid) trace(start, limit image.Point) []image.Point {
	dirs := [4]image.Point{{X: 1}, {Y: 1}, {X: -1}, {Y: -1}}
	right := [4]image.Point{{}, {X: -1}, {X: -1, Y: -1}, {Y: -1}}
	inside := func(p image.Point) bool {
		return p.X >= 0 && p.Y >= 0 && p.X < g.w && p.Y < g.h && g.support[p.Y*g.w+p.X] == 2
	}
	outline := []image.Point{start.Mul(g.step)}
	p, d := start, 0
	for {
		p = p.Add(dirs[d])
		if p == start {
			return outline
		}
		switch {
		case !inside(p.Add(right[d])):
			d = (d + 1) % 4
		case inside(p.Add(right[(d+3)%4])):
			d = (d + 3) % 4
		default:
			continue
		}
		outline = append(outline, image.Pt(min(limit.X, p.X*g.step), min(limit.Y, p.Y*g.step)))
	}
}

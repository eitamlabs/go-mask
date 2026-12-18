package pick

import (
	"context"
	"errors"
	"image"
	"math"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/internal/frame"
)

var (
	ErrLowTexture  = errors.New("pick: low texture")
	ErrIndistinct  = errors.New("pick: indistinct shift")
	ErrSearchLimit = errors.New("pick: search limit reached")
)

// Worker runs one CUDA job at a time and waits for it to finish.
type Worker interface {
	Do(context.Context, func(*cudakit.Session) error) error
}

// ShiftParams controls the integer search and its confidence checks.
type ShiftParams struct {
	SearchRadius   int     // 2 to 64 pixels
	SampleStride   int     // 1 to 16 pixels
	MinContrast    float32 // minimum RGB RMS contrast in byte units
	MinDistinction float32 // minimum ratio of runner-up to best score
}

// DefaultShiftParams returns the editor's search settings.
func DefaultShiftParams() ShiftParams {
	return ShiftParams{SearchRadius: 24, SampleStride: 4, MinContrast: 2, MinDistinction: 1.15}
}

// ShiftRequest tracks Box in Previous to the frame identified by FrameID.
// Both frames use straight RGBA8 pixels. Zero Params uses DefaultShiftParams.
type ShiftRequest struct {
	FrameID  string
	Previous *image.NRGBA
	Current  *image.NRGBA
	Box      image.Rectangle
	Params   ShiftParams
}

// Shift moves the box right by DX and down by DY in source pixels.
// Confidence is the score ratio, or +Inf for a distinct exact match.
type Shift struct {
	FrameID    string
	DX, DY     int32
	Confidence float32
}

// EstimateShift borrows the worker and frames until it returns. It compares
// RGB only and returns a zero Shift on any error, including cancellation.
func EstimateShift(ctx context.Context, worker Worker, req ShiftRequest) (Shift, error) {
	if worker == nil {
		return Shift{}, errors.New("pick: worker required")
	}
	return req.estimate(ctx, worker)
}

// EstimateCPU performs the same bounded search when there is no CUDA
// worker. This keeps the motion check available before a CPU mask.
func (req ShiftRequest) EstimateCPU(ctx context.Context) (Shift, error) {
	return req.estimate(ctx, nil)
}

func (req ShiftRequest) estimate(ctx context.Context, worker Worker) (Shift, error) {
	if ctx == nil {
		return Shift{}, errors.New("pick: context required")
	}
	if err := ctx.Err(); err != nil {
		return Shift{}, err
	}
	if req.FrameID == "" {
		return Shift{}, errors.New("pick: frame ID required")
	}
	prev, err := frame.View(req.Previous)
	if err != nil {
		return Shift{}, err
	}
	curr, err := frame.View(req.Current)
	if err != nil {
		return Shift{}, err
	}
	if prev.Rect != curr.Rect {
		return Shift{}, errors.New("pick: frame dimensions differ")
	}
	p := req.Params
	if p == (ShiftParams{}) {
		p = DefaultShiftParams()
	}
	grid, err := p.samples(prev.Rect, req.Box)
	if err != nil {
		return Shift{}, err
	}

	var stats [4]uint64
	if worker == nil {
		stats = grid.searchCPU(ctx, prev, curr)
	} else {
		err = worker.Do(ctx, func(s *cudakit.Session) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return grid.search(ctx, s, prev, curr, &stats)
		})
	}
	if err != nil {
		return Shift{}, err
	}
	if err := ctx.Err(); err != nil {
		return Shift{}, err
	}
	return grid.match(req.FrameID, stats)
}

type sampleGrid struct {
	ShiftParams
	first      image.Point
	cols, rows int
}

func (p ShiftParams) samples(bounds, box image.Rectangle) (sampleGrid, error) {
	if box.Empty() || !box.In(bounds) {
		return sampleGrid{}, ErrInvalidBox
	}
	r, step := p.SearchRadius, p.SampleStride
	if r < 2 || r > 64 || step < 1 || step > 16 {
		return sampleGrid{}, errors.New("pick: invalid search radius or sample stride")
	}
	if !(p.MinContrast >= 0 && p.MinContrast <= math.MaxFloat32 &&
		p.MinDistinction >= 1 && p.MinDistinction <= math.MaxFloat32) {
		return sampleGrid{}, errors.New("pick: invalid contrast or distinction threshold")
	}
	if box.Dx() < step || box.Dy() < step {
		return sampleGrid{}, errors.New("pick: box smaller than sample stride")
	}
	// Keep the box's sampling phase where the search margin clips it.
	axis := func(low, high, size int) (first, count int) {
		first = low + step/2
		if first < r {
			first += (r - first + step - 1) / step * step
		}
		return first, (min(high, size-r) - first + step - 1) / step
	}
	x, cols := axis(box.Min.X, box.Max.X, bounds.Dx())
	y, rows := axis(box.Min.Y, box.Max.Y, bounds.Dy())
	if cols <= 0 || rows <= 0 {
		return sampleGrid{}, errors.New("pick: no samples support the full search")
	}
	side := 2*r + 1
	if cols*rows > (8<<20)/(side*side) {
		return sampleGrid{}, errors.New("pick: shift exceeds 8 Mi sample visits")
	}
	return sampleGrid{p, image.Pt(x, y), cols, rows}, nil
}

func (g sampleGrid) match(frameID string, stats [4]uint64) (Shift, error) {
	contrast, index, best, second := stats[0], int(stats[1]), stats[2], stats[3]
	n, threshold := float64(g.cols*g.rows), float64(g.MinContrast)
	if float64(contrast) < threshold*threshold*(3*n*n) {
		return Shift{}, ErrLowTexture
	}
	r := g.SearchRadius
	side := 2*r + 1
	x, y := index%side, index/side
	if x == 0 || x == side-1 || y == 0 || y == side-1 {
		return Shift{}, ErrSearchLimit
	}
	if second == best {
		return Shift{}, ErrIndistinct
	}
	ratio := math.Inf(1)
	if best != 0 {
		ratio = float64(second) / float64(best)
		if ratio < float64(g.MinDistinction) {
			return Shift{}, ErrIndistinct
		}
	}
	return Shift{FrameID: frameID, DX: int32(x - r), DY: int32(y - r), Confidence: float32(ratio)}, nil
}

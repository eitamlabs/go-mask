package mask

import (
	"context"
	"errors"
	"image"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/internal/frame"
	"github.com/eitamlabs/go-mask/pick"
)

// Worker runs one callback at a time and waits for it to finish.
type Worker interface {
	Do(context.Context, func(*cudakit.Session) error) error
}

// NewWorker returns a typed nil on failure. Accept it just like a nil
// interface in APIs with automatic CPU fallback.
func optionalWorker(worker Worker) Worker {
	if w, ok := worker.(*cudakit.Worker); ok && w == nil {
		return nil
	}
	return worker
}

// Request pairs a region with the straight RGBA8 frame it came from.
// A zero Params uses DefaultParams.
type Request struct {
	FrameID string
	Source  *image.NRGBA
	Region  pick.Region
	Params  Params
}

// Result owns one alpha byte per pixel in Box, packed in row order.
type Result struct {
	FrameID string
	Box     image.Rectangle
	Alpha   []byte
}

// ErrOccludedSeed means the seed pixel is transparent.
var ErrOccludedSeed = errors.New("mask: seed is not visible")

// RunRGBA borrows the source and worker until it returns. The caller owns
// the worker and can reuse it for other operations.
func RunRGBA(ctx context.Context, worker Worker, req Request) (Result, error) {
	return runRGBA(ctx, worker, req, nil, false)
}

// RunAuto uses the crop-only CPU implementation when no worker is available
// or a CUDA job fails. Invalid requests and cancellation are never retried.
func (req Request) RunAuto(ctx context.Context, worker Worker) (Result, error) {
	return runRGBA(ctx, optionalWorker(worker), req, nil, true)
}

// RunDebug returns the same mask as RunRGBA plus the CUDA material support
// before closing and feathering. Each pixel of the owned, zero-origin map is
// the mean of a 4x4 tile starting at Box.Min, clipped at the right and bottom.
// Values range from 0 (background) to 255 (full support).
func (req Request) RunDebug(ctx context.Context, worker Worker) (Result, *image.Gray, error) {
	var support image.Gray
	result, err := runRGBA(ctx, worker, req, &support, false)
	if err != nil {
		return Result{}, nil, err
	}
	return result, &support, nil
}

func runRGBA(ctx context.Context, worker Worker, req Request, support *image.Gray, auto bool) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("mask: context required")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if worker == nil && !auto || req.FrameID == "" {
		return Result{}, errors.New("mask: worker and frame ID required")
	}
	src, err := frame.View(req.Source)
	if err != nil {
		return Result{}, err
	}
	box, seed := req.Region.Box, req.Region.Seed
	if box.Empty() || !box.In(src.Rect) {
		return Result{}, pick.ErrInvalidBox
	}
	if !seed.In(box) {
		return Result{}, errors.New("mask: seed outside box")
	}
	if src.Pix[src.PixOffset(seed.X, seed.Y)+3] == 0 {
		return Result{}, ErrOccludedSeed
	}
	if req.Params == (Params{}) {
		req.Params = DefaultParams()
	}
	if err := req.Params.validate(src.Rect, req.Region); err != nil {
		return Result{}, err
	}

	var alpha []byte
	if worker != nil {
		err = worker.Do(ctx, func(s *cudakit.Session) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			alpha = make([]byte, box.Dx()*box.Dy())
			if support != nil {
				*support = *image.NewGray(image.Rect(0, 0, (box.Dx()+3)/4, (box.Dy()+3)/4))
			}
			return runCUDA(ctx, s, src.Rect, req.Region, req.Params, packRGBA(src, box), alpha, support)
		})
	}
	if auto && (worker == nil || err != nil) && ctx.Err() == nil {
		alpha, err = cropMask(ctx, src, req.Region, req.Params)
	}
	if err != nil {
		return Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	return Result{FrameID: req.FrameID, Box: box, Alpha: alpha}, nil
}

// Borrow contiguous pixels for the duration of the worker call.
func packRGBA(src image.NRGBA, box image.Rectangle) []byte {
	row := 4 * box.Dx()
	if row == src.Stride || box.Dy() == 1 {
		start := src.PixOffset(box.Min.X, box.Min.Y)
		end := start + row*box.Dy()
		return src.Pix[start:end:end]
	}
	packed := make([]byte, row*box.Dy())
	for y := range box.Dy() {
		i := src.PixOffset(box.Min.X, box.Min.Y+y)
		copy(packed[y*row:], src.Pix[i:i+row])
	}
	return packed
}

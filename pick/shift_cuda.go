package pick

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/kernels"
	"github.com/eitamring/gocudrv/cuda"
)

// Pack only the reference samples and the current crop they can reach.
func (g sampleGrid) pack(prev, curr image.NRGBA) []byte {
	step, radius := g.SampleStride, g.SearchRadius
	side := 2*radius + 1
	width, height := (g.cols-1)*step+side, (g.rows-1)*step+side
	data := make([]byte, 4*(g.cols*g.rows+width*height))
	dst := data
	for y := range g.rows {
		i := prev.PixOffset(g.first.X, g.first.Y+y*step)
		for range g.cols {
			copy(dst[:4], prev.Pix[i:i+4])
			dst = dst[4:]
			i += step * 4
		}
	}
	for y := range height {
		i := curr.PixOffset(g.first.X-radius, g.first.Y-radius+y)
		copy(dst, curr.Pix[i:i+width*4])
		dst = dst[width*4:]
	}
	return data
}

func (g sampleGrid) search(ctx context.Context, s *cudakit.Session, prev, curr image.NRGBA, stats *[4]uint64) (err error) {
	release := func(c io.Closer) { err = errors.Join(err, c.Close()) }
	gpu := s.Context()
	module, err := kernels.LoadShift(gpu)
	if err != nil {
		return fmt.Errorf("pick: load shift kernels: %w", err)
	}
	defer release(module)
	score, err := module.Function("shiftScores")
	if err != nil {
		return err
	}
	peaks, err := module.Function("shiftPeaks")
	if err != nil {
		return err
	}

	pixels := g.pack(prev, curr)
	input, err := s.AllocBuffer(len(pixels))
	if err != nil {
		return err
	}
	defer release(input)
	side := 2*g.SearchRadius + 1
	blocks := side*side + 3
	scores, err := cuda.Alloc[uint64](gpu, blocks)
	if err != nil {
		return err
	}
	defer release(scores)
	output, err := cuda.Alloc[uint64](gpu, len(stats))
	if err != nil {
		return err
	}
	defer release(output)
	if err := input.H2D(ctx, pixels); err != nil {
		return err
	}

	cfg := cuda.LaunchConfig{GridX: uint32(blocks), GridY: 1, GridZ: 1, BlockX: 128, BlockY: 1, BlockZ: 1}
	err = score.Launch(ctx, cfg, cuda.ArgDevicePtr(input.DevicePtr()),
		cuda.ArgValue(int32(g.cols)), cuda.ArgValue(int32(g.cols*g.rows)),
		cuda.ArgValue(int32(g.SampleStride)), cuda.ArgValue(int32(side)), cuda.Arg(scores))
	if err == nil {
		cfg.GridX = 1
		err = peaks.Launch(ctx, cfg, cuda.Arg(scores), cuda.ArgValue(int32(side)), cuda.Arg(output))
	}
	// Submitted work can outlive a cancelled launch.
	if err = errors.Join(err, gpu.Synchronize(context.Background())); err != nil {
		return fmt.Errorf("pick: run shift kernels: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return output.CopyTo(ctx, stats[:])
}

package mask

import (
	"context"
	_ "embed"
	"errors"
	"image"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/internal/cudaworker"
	"github.com/eitamring/gocudrv/cuda"
)

//go:embed kernels/foreground.ptx
var foregroundPTX []byte

func (g grid) foregroundCUDA(ctx context.Context, s *cudakit.Session, src image.NRGBA) (err error) {
	if err := cudaworker.CheckSession(ctx, s); err != nil {
		return err
	}
	gpu := s.Context()
	module, err := gpu.LoadModule(foregroundPTX)
	if err != nil {
		return err
	}
	defer release(&err, module)
	rgba := packRGBA(src, src.Rect)
	input, err := s.AllocBuffer(len(rgba))
	if err != nil {
		return err
	}
	defer release(&err, input)
	output, err := s.AllocBuffer(len(g.support))
	if err != nil {
		return err
	}
	defer release(&err, output)
	if err := input.H2D(ctx, rgba); err != nil {
		return err
	}
	// Drain a submitted launch before releasing either buffer on cancellation.
	defer func() { err = errors.Join(err, gpu.Synchronize(context.Background())) }()
	if err := kernel(ctx, module, "foreground", image.Rect(0, 0, g.w, g.h),
		cuda.ArgDevicePtr(input.DevicePtr()), cuda.ArgDevicePtr(output.DevicePtr()),
		cuda.ArgValue(int32(g.w)), cuda.ArgValue(int32(g.h)),
		cuda.ArgValue(int32(4*src.Rect.Dx())), cuda.ArgValue(int32(g.step)),
		cuda.ArgValue(int32(g.rgb[0])), cuda.ArgValue(int32(g.rgb[1])),
		cuda.ArgValue(int32(g.rgb[2])), cuda.ArgValue(int32(g.threshold))); err != nil {
		return err
	}
	return output.D2H(ctx, g.support)
}

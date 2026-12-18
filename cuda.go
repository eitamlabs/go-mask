package mask

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/pick"
	"github.com/eitamring/gocudrv/cuda"
	"github.com/eitamring/gocudrv/cudasys"
)

//go:embed kernels/materialmask.ptx
var materialPTX []byte

//go:embed kernels/support.ptx
var supportPTX []byte

func runCUDA(ctx context.Context, s *cudakit.Session, bounds image.Rectangle, r pick.Region, p Params, rgba, alpha []byte, support *image.Gray) (err error) {
	gpu := s.Context()
	module, err := gpu.LoadModule(materialPTX)
	if err != nil {
		return fmt.Errorf("mask: load material kernels: %w", err)
	}
	defer release(&err, module)
	input, err := s.AllocBuffer(len(rgba))
	if err != nil {
		return err
	}
	defer release(&err, input)
	output, err := s.AllocBuffer(len(alpha))
	if err != nil {
		return err
	}
	defer release(&err, output)

	// Closing uses the whole frame so only actual frame edges clamp.
	area := bounds.Dx() * bounds.Dy()
	a, err := cuda.Alloc[byte](gpu, area)
	if err != nil {
		return err
	}
	defer release(&err, a)
	b, err := s.AllocBuffer(area)
	if err != nil {
		return err
	}
	defer release(&err, b)
	if err := input.H2D(ctx, rgba); err != nil {
		return err
	}
	if err := a.Zero(ctx); err != nil {
		return err
	}
	job := schedule{
		module: module, frame: bounds, region: r, params: p,
		input: input.DevicePtr(), output: output.DevicePtr(), a: a.DevicePtr(), b: b.DevicePtr(),
	}
	var tiles *cudakit.Buffer
	if support != nil {
		job.support, err = gpu.LoadModule(supportPTX)
		if err != nil {
			return fmt.Errorf("mask: load material support: %w", err)
		}
		defer release(&err, job.support)
		tiles, err = s.AllocBuffer(len(support.Pix))
		if err != nil {
			return err
		}
		defer release(&err, tiles)
		job.tiles = tiles.DevicePtr()
	}
	if err := job.launch(ctx, gpu); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if support != nil {
		if err := tiles.D2H(ctx, support.Pix); err != nil {
			return err
		}
	}
	return output.D2H(ctx, alpha)
}

func release(err *error, resource io.Closer) {
	*err = errors.Join(*err, resource.Close())
}

type schedule struct {
	module, support     *cuda.Module
	tiles               cudasys.CUdeviceptr
	frame               image.Rectangle
	region              pick.Region
	params              Params
	input, output, a, b cudasys.CUdeviceptr
}

func (j schedule) launch(ctx context.Context, gpu *cuda.Context) (err error) {
	// Submitted kernels can outlive cancellation and failed launches.
	defer func() { err = errors.Join(err, gpu.Synchronize(context.Background())) }()
	if err := j.cues(ctx); err != nil {
		return err
	}
	w, h := int32(j.frame.Dx()), int32(j.frame.Dy())
	box := j.region.Box
	if j.support != nil {
		// Plane A holds the selected cue only until the first cleanup pass.
		offset := box.Min.Y*j.frame.Dx() + box.Min.X
		grid := image.Rect(0, 0, (box.Dx()+3)/4, (box.Dy()+3)/4)
		if err := kernel(ctx, j.support, "materialSupport", grid,
			cuda.ArgDevicePtr(j.a+cudasys.CUdeviceptr(offset)), cuda.ArgValue(w),
			cuda.ArgValue(int32(box.Dx())), cuda.ArgValue(int32(box.Dy())), cuda.ArgDevicePtr(j.tiles)); err != nil {
			return err
		}
	}
	if j.params.CloseRadius > 0 {
		src, dst := j.a, j.b
		for _, name := range []string{"r8MaxH", "r8MaxV", "r8MinH", "r8MinV"} {
			if err := kernel(ctx, j.module, name, j.frame,
				cuda.ArgDevicePtr(src), cuda.ArgValue(w), cuda.ArgDevicePtr(dst), cuda.ArgValue(w),
				cuda.ArgValue(int32(j.params.CloseRadius)), cuda.ArgValue(w), cuda.ArgValue(h)); err != nil {
				return err
			}
			src, dst = dst, src
		}
	}
	return kernel(ctx, j.module, "r8Feather", box,
		cuda.ArgDevicePtr(j.a), cuda.ArgValue(w), cuda.ArgDevicePtr(j.output), cuda.ArgValue(int32(box.Dx())),
		cuda.ArgValue(int32(j.params.FeatherRadius)), cuda.ArgValue(int32(box.Min.X)), cuda.ArgValue(int32(box.Min.Y)),
		cuda.ArgValue(int32(box.Dx())), cuda.ArgValue(int32(box.Dy())), cuda.ArgValue(w), cuda.ArgValue(h))
}

func (j schedule) cues(ctx context.Context) error {
	box, bg, p := j.region.Box, j.region.Background, j.params
	width := int32(box.Dx())
	offset := box.Min.Y*j.frame.Dx() + box.Min.X
	foreground, fgPitch := j.output, width
	evidence, evPitch := j.a+cudasys.CUdeviceptr(offset), int32(j.frame.Dx())
	// Route the selected plane into A. Later passes overwrite both scratch outputs.
	if j.region.NeedsContrastMask() {
		foreground, evidence = evidence, foreground
		fgPitch, evPitch = evPitch, fgPitch
	}
	return kernel(ctx, j.module, "materialCues", box,
		cuda.ArgDevicePtr(j.input), cuda.ArgValue(width*4),
		cuda.ArgDevicePtr(foreground), cuda.ArgValue(fgPitch),
		cuda.ArgDevicePtr(j.b), cuda.ArgValue(width),
		cuda.ArgDevicePtr(evidence), cuda.ArgValue(evPitch),
		cuda.ArgValue(bg[0]), cuda.ArgValue(bg[1]), cuda.ArgValue(bg[2]), cuda.ArgValue(j.region.MaterialHue),
		cuda.ArgValue(p.BackgroundNear), cuda.ArgValue(p.BackgroundFar),
		cuda.ArgValue(p.HueNear), cuda.ArgValue(p.HueFar),
		cuda.ArgValue(p.SaturationNear), cuda.ArgValue(p.SaturationFull),
		cuda.ArgValue(int32(0)), cuda.ArgValue(int32(0)), cuda.ArgValue(width), cuda.ArgValue(int32(box.Dy())))
}

func kernel(ctx context.Context, module *cuda.Module, name string, bounds image.Rectangle, args ...cuda.KernelArg) error {
	fn, err := module.Function(name)
	if err != nil {
		return fmt.Errorf("mask: find %s: %w", name, err)
	}
	grid := cuda.LaunchConfig{
		GridX: uint32((bounds.Dx() + 15) / 16), GridY: uint32((bounds.Dy() + 15) / 16), GridZ: 1,
		BlockX: 16, BlockY: 16, BlockZ: 1,
	}
	if err := fn.Launch(ctx, grid, args...); err != nil {
		return fmt.Errorf("mask: launch %s: %w", name, err)
	}
	return nil
}

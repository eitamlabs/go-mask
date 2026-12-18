package main

import (
	"context"
	_ "embed"
	"errors"
	"image"
	"io"

	"github.com/eitamlabs/go-cudakit"
	mask "github.com/eitamlabs/go-mask"
	"github.com/eitamring/gocudrv/cuda"
)

//go:embed tint.ptx
var tintPTX []byte

func arg(v int) cuda.KernelArg { return cuda.ArgValue(int32(v)) }

// All three kernels read tightly packed planes and write a separate output.
func launch(ctx context.Context, worker mask.Worker, name string, size image.Point, dst []byte, inputs [][]byte, params ...cuda.KernelArg) error {
	return worker.Do(ctx, func(s *cudakit.Session) (err error) {
		closeResource := func(c io.Closer) { err = errors.Join(err, c.Close()) }
		gpu := s.Context()
		module, err := gpu.LoadModule(tintPTX)
		if err != nil {
			return err
		}
		defer closeResource(module)
		fn, err := module.Function(name)
		if err != nil {
			return err
		}
		out, err := s.AllocBuffer(len(dst))
		if err != nil {
			return err
		}
		defer closeResource(out)
		args := []cuda.KernelArg{cuda.ArgDevicePtr(out.DevicePtr()), arg(size.X), arg(size.Y)}
		for _, data := range inputs {
			in, err := s.AllocBuffer(len(data))
			if err != nil {
				return err
			}
			defer closeResource(in)
			if err := in.H2D(ctx, data); err != nil {
				return err
			}
			args = append(args, cuda.ArgDevicePtr(in.DevicePtr()))
		}
		grid := cuda.LaunchConfig{
			GridX: uint32((size.X + 15) / 16), GridY: uint32((size.Y + 15) / 16), GridZ: 1,
			BlockX: 16, BlockY: 16, BlockZ: 1,
		}
		err = fn.Launch(ctx, grid, append(args, params...)...)
		if err = errors.Join(err, gpu.Synchronize(context.Background())); err != nil {
			return err
		}
		return out.D2H(ctx, dst)
	})
}

func tint(ctx context.Context, worker mask.Worker, src *image.NRGBA, m mask.Result, hue float32) (*image.NRGBA, error) {
	dst := image.NewNRGBA(src.Rect)
	err := launch(ctx, worker, "recolour", src.Rect.Size(), dst.Pix, [][]byte{src.Pix, m.Alpha},
		arg(m.Box.Min.X), arg(m.Box.Min.Y), arg(m.Box.Dx()), arg(m.Box.Dy()), cuda.ArgValue(hue))
	return dst, err
}

func comparison(ctx context.Context, worker mask.Worker, src, dst *image.NRGBA) (*image.NRGBA, error) {
	w, h := (src.Rect.Dx()+2)/3, (src.Rect.Dy()+2)/3
	pair := image.NewNRGBA(image.Rect(0, 0, 2*w, h))
	err := launch(ctx, worker, "compare", image.Pt(w, h), pair.Pix, [][]byte{src.Pix, dst.Pix},
		arg(src.Rect.Dx()), arg(src.Rect.Dy()))
	return pair, err
}

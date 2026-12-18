package main

import (
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"strings"

	"github.com/eitamlabs/go-cudakit"
	mask "github.com/eitamlabs/go-mask"
	"github.com/eitamlabs/go-mask/pick"
)

func still(ctx context.Context, path, point, bounds string, hue float64, out, alpha, pair string) (err error) {
	if !(hue >= 0 && hue < 1) {
		return errors.New("supply -hue in [0, 1)")
	}
	seed, err := parseSeed(point)
	if err != nil {
		return err
	}
	coords := strings.Split(bounds, ",")
	if len(coords) != 4 {
		return errors.New("supply -box left,top,right,bottom")
	}
	lo, err := parseSeed(strings.Join(coords[:2], ","))
	if err != nil {
		return err
	}
	hi, err := parseSeed(strings.Join(coords[2:], ","))
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	src, err := decode(f)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	worker, err := cudakit.NewWorker(ctx, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, worker.Close()) }()
	m, err := paintMask(ctx, worker, src, seed, image.Rectangle{Min: lo, Max: hi})
	if err != nil {
		return err
	}
	dst, err := tint(ctx, worker, src, m, float32(hue))
	if err != nil {
		return err
	}
	if err := savePNG(out, dst); err != nil {
		return err
	}
	if alpha != "" {
		plane := &image.Gray{Pix: m.Alpha, Stride: m.Box.Dx(), Rect: m.Box}
		if err := savePNG(alpha, plane); err != nil {
			return err
		}
	}
	if pair != "" {
		preview, err := comparison(ctx, worker, src, dst)
		if err != nil {
			return err
		}
		return savePNG(pair, preview)
	}
	return nil
}

func paintMask(ctx context.Context, worker mask.Worker, src *image.NRGBA, seed image.Point, box image.Rectangle) (mask.Result, error) {
	region, err := (pick.RegionPicker{}).Pick(src, seed, []image.Rectangle{box})
	if err != nil {
		return mask.Result{}, err
	}
	if region.NeedsContrastMask() {
		return mask.Result{}, errors.New("pick a more saturated patch of paint")
	}
	p := mask.DefaultParams()
	// Keep the gaps around trim. Closing and feathering spread colour into them.
	p.CloseRadius, p.FeatherRadius = 0, 0
	p.HueNear, p.HueFar = 0.04, 0.075
	p.SaturationNear, p.SaturationFull = 0.075, 0.24
	m, err := mask.RunRGBA(ctx, worker, mask.Request{FrameID: "photo", Source: src, Region: region, Params: p})
	if err != nil {
		return mask.Result{}, err
	}
	err = launch(ctx, worker, "denoise", box.Size(), m.Alpha, [][]byte{m.Alpha, src.Pix},
		arg(src.Rect.Dx()), arg(box.Min.X), arg(box.Min.Y))
	return m, err
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(f, img), f.Close())
}

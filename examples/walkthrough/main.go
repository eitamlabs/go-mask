// Command walkthrough rebuilds the LED illustrations from the repository root.
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/eitamlabs/go-cudakit"
	mask "github.com/eitamlabs/go-mask"
	"github.com/eitamlabs/go-mask/pick"
)

const dir = "docs/walkthrough"

func main() {
	if err := generate(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func generate(ctx context.Context) (err error) {
	file, err := os.Open(filepath.Join(dir, "input.png"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	input, err := png.Decode(file)
	if err != nil {
		return err
	}
	src := copyPhoto(input)
	box := image.Rect(90, 28, 224, 162)
	region, err := (pick.RegionPicker{}).Pick(src, image.Pt(146, 75), []image.Rectangle{box})
	if err != nil {
		return err
	}
	fmt.Printf("material %v, background %v\n", rgb(region.Material), rgb(region.Background))
	worker, err := cudakit.NewWorker(ctx, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, worker.Close()) }()

	// Ask for contrast alone, then contrast weighted by colour, before cleanup.
	raw := mask.DefaultParams()
	raw.CloseRadius, raw.FeatherRadius = 0, 0
	contrast := region
	contrast.LowSaturation = true
	var alpha *image.Gray
	for _, pass := range []struct {
		name   string
		region pick.Region
		params mask.Params
	}{
		{"foreground", contrast, raw},
		{"support", region, raw},
		{"alpha", region, mask.DefaultParams()},
	} {
		result, err := mask.RunRGBA(ctx, worker, mask.Request{
			FrameID: "led", Source: src, Region: pass.region, Params: pass.params,
		})
		if err != nil {
			return err
		}
		alpha = image.NewGray(src.Bounds())
		plane := &image.Gray{Pix: result.Alpha, Stride: box.Dx(), Rect: box}
		draw.Draw(alpha, box, plane, box.Min, draw.Src)
		count := 0
		for _, a := range result.Alpha {
			if a >= 128 {
				count++
			}
		}
		fmt.Printf("%s: %d pixels at or above 128\n", pass.name, count)
		if err := save(pass.name, alpha); err != nil {
			return err
		}
	}
	if err := save("pick", markPick(src, region)); err != nil {
		return err
	}

	cutout := image.NewNRGBA(src.Bounds())
	outline := copyPhoto(src)
	for y := range cutout.Rect.Dy() {
		for x := range cutout.Rect.Dx() {
			shade := uint8(206 + 32*((x/10+y/10)%2))
			cutout.SetNRGBA(x, y, color.NRGBA{shade, shade, shade, 255})
			if edge(alpha, x, y) {
				outline.SetNRGBA(x, y, color.NRGBA{0, 255, 185, 255})
			}
		}
	}
	matte := &image.Alpha{Pix: alpha.Pix, Stride: alpha.Stride, Rect: alpha.Rect}
	draw.DrawMask(cutout, box, src, box.Min, matte, box.Min, draw.Over)
	if err := save("cutout", cutout); err != nil {
		return err
	}
	return save("outline", outline)
}

func rgb(c [3]float32) [3]byte {
	return [3]byte{byte(c[0] * 255), byte(c[1] * 255), byte(c[2] * 255)}
}

func copyPhoto(src image.Image) *image.NRGBA {
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Rect, src, dst.Rect.Min, draw.Src)
	return dst
}

func markPick(src *image.NRGBA, r pick.Region) image.Image {
	dst := copyPhoto(src)
	// Show the default four-pixel ring without hiding its samples.
	ring := r.Box.Inset(-4)
	draw.Draw(dst, ring, image.NewUniform(color.NRGBA{0, 150, 255, 160}), image.Point{}, draw.Over)
	draw.Draw(dst, r.Box, image.NewUniform(color.NRGBA{255, 228, 35, 255}), image.Point{}, draw.Src)
	inside := r.Box.Inset(2)
	draw.Draw(dst, inside, src, inside.Min, draw.Src)
	for y := -10; y <= 10; y++ {
		for x := -10; x <= 10; x++ {
			d := x*x + y*y
			switch {
			case d >= 36 && d <= 64, d <= 4:
				dst.Set(r.Seed.X+x, r.Seed.Y+y, color.White)
			case d >= 25 && d <= 81, d <= 9:
				dst.Set(r.Seed.X+x, r.Seed.Y+y, color.Black)
			}
		}
	}
	return dst
}

func edge(a *image.Gray, x, y int) bool {
	return a.GrayAt(x, y).Y >= 128 && (a.GrayAt(x-2, y).Y < 128 || a.GrayAt(x+2, y).Y < 128 ||
		a.GrayAt(x, y-2).Y < 128 || a.GrayAt(x, y+2).Y < 128)
}

func save(name string, img image.Image) error {
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(f, img), f.Close())
}

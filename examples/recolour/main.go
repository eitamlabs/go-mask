// Command recolour changes a material's hue in a photo or a short sequence.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	_ "image/jpeg"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/eitamlabs/go-cudakit"
	mask "github.com/eitamlabs/go-mask"
	"github.com/eitamlabs/go-mask/pick"
)

const (
	cycle = 36
	delay = 10 // hundredths of a second
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) (err error) {
	folder := flag.String("frames", "", "folder of PNG or JPEG frames in filename order")
	live := flag.Bool("live", false, "serve a local webcam preview for one recording")
	demo := flag.String("synthetic", "", "write sample PNGs to a new folder and exit")
	seed := flag.String("seed", "", "point on the first frame, x,y")
	size := flag.Int("size", 144, "side of the square around the seed in pixels")
	photo := flag.String("image", "", "PNG or JPEG photo")
	pixel := flag.String("point", "1700,500", "point on the paint, x,y")
	box := flag.String("box", "1330,181,2242,756", "photo box, left,top,right,bottom (exclusive)")
	hue := flag.Float64("hue", 0.83, "photo hue in turns, from 0 up to 1")
	alpha := flag.String("mask", "", "optional photo mask PNG")
	pair := flag.String("compare", "", "optional side-by-side photo PNG at one third size")
	out := flag.String("out", "", "output PNG for a photo or GIF for a sequence")
	flag.Parse()
	if *demo != "" {
		return synthetic(*demo)
	}
	if *photo != "" {
		if *live || *folder != "" {
			return errors.New("choose one of -image, -live or -frames")
		}
		if *out == "" {
			*out = "recolour.png"
		}
		return still(ctx, *photo, *pixel, *box, *hue, *out, *alpha, *pair)
	}
	if (*folder != "") == *live || *size < 8 || *size > 224 {
		return errors.New("choose -image FILE, -live or -frames DIR (sequence size 8 to 224)")
	}
	if *out == "" {
		*out = "recolour.gif"
	}
	var point image.Point
	if !*live {
		point, err = parseSeed(*seed)
		if err != nil {
			return err
		}
	}
	worker, err := cudakit.NewWorker(ctx, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, worker.Close()) }()
	t := &tracker{worker: worker, seed: point, size: *size}
	if *live {
		err = webcam(ctx, t)
	} else {
		err = t.folder(ctx, *folder)
	}
	if err != nil {
		return err
	}
	if err := saveGIF(*out, &t.animation); err != nil {
		return err
	}
	dims := t.animation.Image[0].Bounds().Size()
	fmt.Printf("wrote %s (%dx%d, %d frames)\n", filepath.ToSlash(*out), dims.X, dims.Y, len(t.animation.Image))
	return nil
}

func parseSeed(s string) (image.Point, error) {
	x, y, ok := strings.Cut(s, ",")
	i, ex := strconv.Atoi(x)
	j, ey := strconv.Atoi(y)
	if !ok || ex != nil || ey != nil || i < 0 || j < 0 {
		return image.Point{}, errors.New("supply a point in pixels, e.g. 132,115")
	}
	return image.Pt(i, j), nil
}

type tracker struct {
	worker    mask.Worker
	size      int
	seed      image.Point
	previous  *image.NRGBA
	animation gif.GIF
}

func (t *tracker) folder(ctx context.Context, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".png", ".jpg", ".jpeg":
			f, err := os.Open(filepath.Join(dir, entry.Name()))
			if err != nil {
				return err
			}
			err = errors.Join(t.add(ctx, f), f.Close())
			if err != nil {
				return fmt.Errorf("%s: %w", entry.Name(), err)
			}
		}
	}
	if len(t.animation.Image) < 2 {
		return errors.New("need at least two PNG or JPEG frames")
	}
	return nil
}

func decode(r io.Reader) (*image.NRGBA, error) {
	input, _, err := image.Decode(r)
	if err != nil {
		return nil, err
	}
	frame := image.NewNRGBA(input.Bounds())
	draw.Draw(frame, frame.Rect, input, image.Point{}, draw.Src)
	return frame, nil
}

func (t *tracker) add(ctx context.Context, r io.Reader) error {
	frame, err := decode(r)
	if err != nil {
		return err
	}
	n := len(t.animation.Image)
	id := strconv.Itoa(n)
	box := image.Rect(0, 0, t.size, t.size).Add(t.seed.Sub(image.Pt(t.size/2, t.size/2)))
	if t.previous != nil {
		shift, err := pick.EstimateShift(ctx, t.worker, pick.ShiftRequest{
			FrameID: id, Previous: t.previous, Current: frame, Box: box,
		})
		if err != nil {
			return err
		}
		delta := image.Pt(int(shift.DX), int(shift.DY))
		box = box.Add(delta)
		t.seed = t.seed.Add(delta)
	}
	region, err := (pick.RegionPicker{}).Pick(frame, t.seed, []image.Rectangle{box})
	if err != nil {
		return err
	}
	result, err := mask.RunRGBA(ctx, t.worker, mask.Request{FrameID: id, Source: frame, Region: region})
	if err != nil {
		return err
	}
	dst, err := tint(ctx, t.worker, frame, result, float32(n%cycle)/cycle)
	if err != nil {
		return err
	}
	// Track the original pixels. The cycling colour would spoil the next match.
	t.previous = frame
	t.animation.Image = append(t.animation.Image, palettize(dst))
	t.animation.Delay = append(t.animation.Delay, delay)
	return nil
}

// Keep flat artwork exact. Dither photographs once they exceed GIF's palette.
func palettize(src *image.NRGBA) *image.Paletted {
	out := image.NewPaletted(src.Rect, nil)
	indices := make(map[color.NRGBA]byte)
	for i := range out.Pix {
		c := src.NRGBAAt(i%src.Rect.Dx(), i/src.Rect.Dx())
		index, ok := indices[c]
		if !ok {
			if len(indices) == 256 {
				out.Palette = palette.Plan9
				draw.FloydSteinberg.Draw(out, src.Rect, src, image.Point{})
				return out
			}
			index = byte(len(indices))
			indices[c] = index
			out.Palette = append(out.Palette, c)
		}
		out.Pix[i] = index
	}
	return out
}

func saveGIF(path string, animation *gif.GIF) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	return errors.Join(gif.EncodeAll(f, animation), f.Close())
}

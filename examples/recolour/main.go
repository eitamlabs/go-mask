// Command recolour tracks a material in a short sequence and saves a looping GIF.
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
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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
	out := flag.String("out", "recolour.gif", "output GIF")
	flag.Parse()
	if *demo != "" {
		return synthetic(*demo)
	}
	if (*folder != "") == *live || *size < 8 || *size > 224 {
		return errors.New("choose -live or -frames DIR and a -size from 8 to 224")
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
	fmt.Printf("wrote %d frames to %s, %s in Pick, EstimateShift and RunRGBA\n",
		len(t.animation.Image), *out, t.elapsed)
	return nil
}

func parseSeed(s string) (image.Point, error) {
	x, y, ok := strings.Cut(s, ",")
	i, ex := strconv.Atoi(x)
	j, ey := strconv.Atoi(y)
	if !ok || ex != nil || ey != nil || i < 0 || j < 0 {
		return image.Point{}, errors.New("supply a seed in pixels, e.g. -seed 132,115")
	}
	return image.Pt(i, j), nil
}

type tracker struct {
	worker    mask.Worker
	size      int
	seed      image.Point
	previous  *image.NRGBA
	animation gif.GIF
	elapsed   time.Duration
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

func (t *tracker) add(ctx context.Context, r io.Reader) error {
	input, _, err := image.Decode(r)
	if err != nil {
		return err
	}
	frame := image.NewNRGBA(input.Bounds())
	draw.Draw(frame, frame.Rect, input, image.Point{}, draw.Src)
	n := len(t.animation.Image)
	id := strconv.Itoa(n)
	start := time.Now()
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
	t.elapsed += time.Since(start)
	// Track the original pixels. The cycling colour would spoil the next match.
	t.previous = frame
	t.animation.Image = append(t.animation.Image, tint(frame, result, n))
	t.animation.Delay = append(t.animation.Delay, delay)
	return nil
}

func tint(src *image.NRGBA, result mask.Result, n int) *image.Paletted {
	// Keep the highlights and shade the new hue by the source brightness.
	var hue [3]float64
	for i := range hue {
		phase := float64(n)/cycle - float64(i)/3
		hue[i] = 0.55 + 0.45*math.Cos(2*math.Pi*phase)
	}
	dst := image.NewNRGBA(src.Rect)
	copy(dst.Pix, src.Pix)
	for i, a := range result.Alpha {
		if a == 0 {
			continue
		}
		x, y := i%result.Box.Dx()+result.Box.Min.X, i/result.Box.Dx()+result.Box.Min.Y
		p := dst.Pix[dst.PixOffset(x, y):][:3]
		bright := float64(max(p[0], p[1], p[2]))
		white := float64(max(0, int(min(p[0], p[1], p[2]))-128) * 2)
		for c, h := range hue {
			target := white + (bright-white)*h
			p[c] = byte((float64(255-a)*float64(p[c])+float64(a)*target)/255 + 0.5)
		}
	}
	return palettize(dst)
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

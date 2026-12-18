// Command bench draws whole-frame CUDA proposals and their masks.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask"
)

func main() {
	input := flag.String("image", "testdata/phone-01-clutter.jpg", "input JPEG or PNG")
	out := flag.String("out", "docs/bench", "output directory")
	flag.Parse()
	if err := run(*input, *out); err != nil {
		log.Fatal(err)
	}
}

func run(input, out string) error {
	data, err := os.ReadFile(input)
	if err != nil {
		return err
	}
	photo, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	src := image.NewNRGBA(photo.Bounds())
	draw.Draw(src, src.Rect, photo, image.Point{}, draw.Src)

	ctx := context.Background()
	worker, err := cudakit.NewWorker(ctx, 0)
	if err != nil {
		return err
	}
	proposals, err := mask.Propose(ctx, worker, src)
	if err := errors.Join(err, worker.Close()); err != nil {
		return err
	}
	fmt.Printf("%d proposals\n", len(proposals))

	masks := annotate(src, proposals)
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := save(filepath.Join(out, "proposals.png"), src); err != nil {
		return err
	}
	return save(filepath.Join(out, "masks.png"), masks)
}

func save(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

var colours = []color.RGBA{
	{0, 227, 255, 255}, {189, 255, 70, 255}, {160, 125, 255, 255},
	{255, 174, 39, 255}, {255, 79, 153, 255}, {0, 238, 177, 255},
	{78, 158, 255, 255}, {251, 241, 77, 255}, {255, 99, 67, 255},
	{227, 116, 255, 255},
}

var ink = image.NewUniform(color.RGBA{15, 22, 36, 255})

// Draw on the photo after Propose returns. Only the runs go into the mask image.
func annotate(photo *image.NRGBA, proposals []mask.Proposal) *image.RGBA {
	masks := image.NewRGBA(photo.Rect)
	draw.Draw(masks, masks.Rect, image.Black, image.Point{}, draw.Src)
	for i, p := range proposals {
		c := image.NewUniform(colours[i%len(colours)])
		for _, r := range p.Runs {
			draw.Draw(masks, r, c, image.Point{}, draw.Src)
		}
		a, b := p.Box.Min, p.Box.Max
		box := []image.Point{a, {X: b.X, Y: a.Y}, b, {X: a.X, Y: b.Y}}
		stroke(photo, box, c, 1)
		stroke(photo, p.Outline, ink, 3)
		stroke(photo, p.Outline, c, 2)
	}
	for i, p := range proposals {
		badge(photo, p.Box.Min, i+1, image.NewUniform(colours[i%len(colours)]))
	}
	return masks
}

// Both the box and the outline have axis-aligned edges.
func stroke(dst draw.Image, points []image.Point, c *image.Uniform, radius int) {
	prev := points[len(points)-1]
	for _, p := range points {
		edge := image.Rect(prev.X, prev.Y, p.X, p.Y).Inset(-radius)
		draw.Draw(dst, edge, c, image.Point{}, draw.Src)
		prev = p
	}
}

// Three pixels across and five down, one row per octal digit.
var digits = [...]int{0o75557, 0o26227, 0o71747, 0o71717, 0o55711, 0o74717, 0o74757, 0o71111, 0o75757, 0o75717}

func badge(dst draw.Image, at image.Point, index int, c *image.Uniform) {
	s := strconv.Itoa(index)
	w := 16*len(s) + 14
	x := max(0, min(at.X, dst.Bounds().Max.X-w))
	y := max(0, at.Y-34)
	r := image.Rect(x, y, x+w, y+34)
	draw.Draw(dst, r, c, image.Point{}, draw.Src)
	draw.Draw(dst, r.Inset(2), ink, image.Point{}, draw.Src)
	for i, d := range s {
		for bit := range 15 {
			if digits[d-'0']&(1<<(14-bit)) != 0 {
				p := image.Pt(x+9+16*i+4*(bit%3), y+7+4*(bit/3))
				draw.Draw(dst, image.Rect(0, 0, 4, 4).Add(p), image.White, image.Point{}, draw.Src)
			}
		}
	}
}

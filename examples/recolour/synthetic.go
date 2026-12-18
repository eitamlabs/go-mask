package main

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// synthetic makes one seamless loop of a pair of headphones in translation.
func synthetic(dir string) error {
	if err := os.Mkdir(dir, 0755); err != nil {
		return err
	}
	for n := range cycle {
		phase := 2 * math.Pi * float64(n) / cycle
		dx := int(math.Round(22 * math.Sin(phase)))
		dy := int(math.Round(6 * math.Sin(2*phase)))
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%03d.png", n)))
		if err != nil {
			return err
		}
		if err := errors.Join(png.Encode(f, headphones(dx, dy)), f.Close()); err != nil {
			return err
		}
	}
	return nil
}

func headphones(dx, dy int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 320, 240))
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			c := headphonePixel(x-dx, y-dy)
			img.SetNRGBA(x, y, color.NRGBA{byte(c >> 16), byte(c >> 8), byte(c), 255})
		}
	}
	return img
}

func headphonePixel(x, y int) int {
	const (
		ink   = 0x112233
		slate = 0x334455
		steel = 0x8899aa
	)
	// Rounded pads and the arch behind the near ear cup.
	pad := func(cx, cy, w, h, r int) bool {
		u := max(0, x-cx-w+r, cx-x-w+r)
		v := max(0, y-cy-h+r, cy-y-h+r)
		return u*u+v*v <= r*r
	}
	u, v := x-132, y-136
	r2 := u*u + v*v
	arch := (x-169)*(x-169) + (y-97)*(y-97)
	switch {
	case r2 < 38*38:
		// A small embossed mark and a bevel on the coloured shell.
		for i, height := range []int{5, 10, 15, 9, 4} {
			if pad(118+i*7, 136, 2, height, 2) {
				return 0xffeeee
			}
		}
		if r2 > 34*34 {
			return 0xcc2233
		}
		if u+v < -22 {
			return 0xff5566
		}
		return 0xee3344
	case r2 < 41*41:
		return ink
	case r2 < 44*44:
		return steel
	case r2 < 49*49:
		return slate
	case r2 < 52*52, pad(148, 136, 50, 51, 44):
		return ink
	case pad(239, 133, 10, 30, 9):
		return slate
	case pad(227, 135, 17, 40, 16):
		return ink
	case pad(213, 135, 13, 42, 12):
		return slate
	case pad(214, 136, 18, 46, 17):
		return ink
	case y <= 98 && arch >= 52*52 && arch <= 73*73:
		if arch > 64*64 && arch < 70*70 {
			return slate
		}
		return ink
	case pad(107, 96, 8, 20, 4), pad(231, 96, 8, 20, 4):
		return steel
	case (x-164)*(x-164)+55*(y-207)*(y-207) < 89*89:
		return 0xbbccdd
	}
	return 0xddeeff
}

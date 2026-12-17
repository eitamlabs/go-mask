package mask

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/eitamlabs/go-mask/pick"
)

func fixture(t *testing.T, name string) Request {
	t.Helper()
	// Padded rows with no trailing padding on the last row.
	const width, height = 79, 61
	const stride = 4*width + 11
	src := &image.NRGBA{
		Rect: image.Rect(0, 0, width, height), Stride: stride,
		Pix: make([]byte, (height-1)*stride+4*width),
	}
	paint := func(rect image.Rectangle, c color.NRGBA) {
		draw.Draw(src, rect, image.NewUniform(c), image.Point{}, draw.Src)
	}
	table := color.NRGBA{212, 214, 216, 255}
	paint(src.Rect, table)
	box, seed := image.Rect(17, 6, 62, 55), image.Pt(34, 26)
	var params Params
	switch name {
	case "dark can", "occluded seed", "no cleanup":
		paint(image.Rect(23, 11, 55, 50), color.NRGBA{22, 22, 22, 255})
		paint(image.Rect(23, 11, 26, 50), color.NRGBA{189, 191, 193, 188})
		if name == "occluded seed" {
			src.SetNRGBA(seed.X, seed.Y, color.NRGBA{})
		}
		if name == "no cleanup" {
			params = DefaultParams()
			params.CloseRadius, params.FeatherRadius = 0, 0
		}
	case "stripe":
		paint(image.Rect(23, 11, 55, 50), color.NRGBA{21, 40, 170, 255})
		paint(image.Rect(30, 11, 40, 50), color.NRGBA{230, 60, 25, 255})
		paint(image.Rect(30, 32, 40, 34), table)
	case "clipped crop":
		box, seed = image.Rect(0, 17, 29, height), image.Pt(5, 48)
		paint(image.Rect(0, 23, 23, height), color.NRGBA{98, 100, 98, 255})
	default:
		t.Fatalf("unknown fixture %q", name)
	}
	region, err := (pick.RegionPicker{}).Pick(src, seed, []image.Rectangle{box})
	if err != nil {
		t.Fatal(err)
	}
	return Request{FrameID: "frame " + name, Source: src, Region: region, Params: params}
}

func TestReference(t *testing.T) {
	for _, name := range []string{"dark can", "stripe", "clipped crop", "no cleanup"} {
		t.Run(name, func(t *testing.T) {
			req := fixture(t, name)
			box, seed := req.Region.Box, req.Region.Seed
			alpha := Reference(req)
			at := func(x, y int) byte { return alpha[(y-box.Min.Y)*box.Dx()+x-box.Min.X] }
			if at(seed.X, seed.Y) != 255 || at(box.Max.X-1, box.Min.Y) != 0 {
				t.Fatal("expected a solid seed and a clear background")
			}
			switch name {
			case "stripe":
				if at(34, 32) != 255 || at(48, 32) != 0 {
					t.Fatal("expected the gap to close and the other hue to stay clear")
				}
			case "clipped crop":
				if at(0, box.Max.Y-1) != 255 {
					t.Fatal("expected the frame edge to clamp")
				}
			case "no cleanup":
				if v := at(24, 33); v == 0 || v >= 188 {
					t.Fatalf("expected partial foreground support, got %d", v)
				}
			}
		})
	}
}

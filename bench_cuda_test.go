//go:build cuda_integration

package mask

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"image/jpeg"
	"os"
	"testing"
)

func TestBenchProposals(t *testing.T) {
	data, err := os.ReadFile("testdata/phone-01-clutter.json")
	if err != nil {
		t.Fatal(err)
	}
	var labels struct {
		Image   string
		Objects []struct {
			Kind, Colour string
			Box          [4]int
		}
	}
	if err := json.Unmarshal(data, &labels); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile("testdata/" + labels.Image)
	if err != nil {
		t.Fatal(err)
	}
	photo, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	src := image.NewNRGBA(photo.Bounds())
	draw.Draw(src, src.Rect, photo, image.Point{}, draw.Src)
	proposals, err := Propose(t.Context(), gpuWorker(t), src)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d proposals", len(proposals))
	if n := len(proposals); n < 9 || n > 11 {
		t.Errorf("got %d proposals, want 9 to 11", n)
	}

	// Touching parts can share a proposal. Check each box independently.
	checked := 0
	for _, obj := range labels.Objects {
		if obj.Kind != "capacitor" && obj.Kind != "led" {
			continue
		}
		checked++
		b := obj.Box
		box := image.Rect(b[0], b[1], b[2], b[3])
		var best float64
		var match int
		for i, p := range proposals {
			if score := boxIoU(box, p.Box); score > best {
				best, match = score, i+1
			}
		}
		name := obj.Kind
		if obj.Colour != "" {
			name = obj.Colour + " " + name
		}
		t.Logf("%s %v: proposal %d, IoU %.4f", name, box, match, best)
		if best < 0.3 {
			t.Errorf("%s %v: best IoU %.4f, want at least 0.3", name, box, best)
		}
	}
	if checked != 6 {
		t.Errorf("checked %d parts, want 6", checked)
	}
}

func boxIoU(a, b image.Rectangle) float64 {
	area := func(r image.Rectangle) int { return r.Dx() * r.Dy() }
	intersection := area(a.Intersect(b))
	return float64(intersection) / float64(area(a)+area(b)-intersection)
}

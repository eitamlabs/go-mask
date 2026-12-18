package pick_test

import (
	"errors"
	"image"
	"image/draw"
	"testing"

	"github.com/eitamlabs/go-mask/pick"
)

func TestPickDebug(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(src, src.Rect, image.White, image.Point{}, draw.Src)
	seed := image.Pt(6, 6)
	big, small := image.Rect(2, 2, 10, 10), image.Rect(4, 4, 8, 8)
	miss := image.Rect(0, 0, 6, 8)
	for _, tt := range []struct {
		name    string
		boxes   []image.Rectangle
		scores  []float64
		reasons []string
		err     error
	}{
		{"winner", []image.Rectangle{big, miss, small}, []float64{.25, 0, 1}, []string{"larger box", "misses seed", ""}, nil},
		{"tie", []image.Rectangle{small, small, big}, []float64{1, 1, .25}, []string{"tied", "tied", "larger box"}, pick.ErrTiedBoxes},
		{"miss", []image.Rectangle{miss}, []float64{0}, []string{"misses seed"}, pick.ErrNoCandidate},
		{"empty", []image.Rectangle{{}}, []float64{0}, []string{"too small"}, pick.ErrInvalidBox},
		{"outside", []image.Rectangle{small, src.Rect.Inset(-1)}, []float64{0, 0}, []string{"invalid candidate set", "outside frame"}, pick.ErrInvalidBox},
		{"no ring", []image.Rectangle{src.Rect}, []float64{1}, []string{pick.ErrEmptyRing.Error()}, pick.ErrEmptyRing},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := pick.RegionPicker{}
			want, wantErr := p.Pick(src, seed, tt.boxes)
			i := 0
			got, err := p.PickDebug(src, seed, tt.boxes, func(box image.Rectangle, score float64, reason string) {
				if i >= len(tt.boxes) || tt.boxes[i] != box || tt.scores[i] != score || tt.reasons[i] != reason {
					t.Fatalf("box %d: %v score %v rejection %q", i, box, score, reason)
				}
				i++
			})
			if got != want || !errors.Is(err, tt.err) || !errors.Is(wantErr, tt.err) || i != len(tt.boxes) {
				t.Fatalf("got %+v, %v, %d reports", got, err, i)
			}
		})
	}
}

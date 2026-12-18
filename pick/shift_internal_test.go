package pick

import (
	"errors"
	"image"
	"math"
	"testing"
)

func TestClippedSamples(t *testing.T) {
	p := ShiftParams{SearchRadius: 4, SampleStride: 5, MinDistinction: 1}
	got, err := p.samples(image.Rect(0, 0, 31, 24), image.Rect(0, 1, 31, 24))
	// Keep the original grid phase and exclude the far search margin.
	if err != nil || got.first != image.Pt(7, 8) || got.cols != 4 || got.rows != 3 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestMatch(t *testing.T) {
	grid := sampleGrid{
		ShiftParams: ShiftParams{SearchRadius: 2, MinContrast: 2, MinDistinction: 1.5},
		cols:        3, rows: 2,
	}
	// Six samples at contrast 2 require 3 * 6 * 6 * 2 * 2.
	for _, tc := range []struct {
		name  string
		stats [4]uint64
		want  Shift
		err   error
	}{
		{"low contrast", [4]uint64{431, 8, 0, 1}, Shift{}, ErrLowTexture},
		{"top", [4]uint64{432, 2, 0, 1}, Shift{}, ErrSearchLimit},
		{"bottom", [4]uint64{432, 22, 0, 1}, Shift{}, ErrSearchLimit},
		{"left", [4]uint64{432, 10, 0, 1}, Shift{}, ErrSearchLimit},
		{"right", [4]uint64{432, 14, 0, 1}, Shift{}, ErrSearchLimit},
		{"exact tie", [4]uint64{432, 8, 0, 0}, Shift{}, ErrIndistinct},
		{"weak match", [4]uint64{432, 8, 200, 299}, Shift{}, ErrIndistinct},
		{"at threshold", [4]uint64{432, 8, 200, 300}, Shift{"next", 1, -1, 1.5}, nil},
		{"exact match", [4]uint64{432, 16, 0, 1}, Shift{"next", -1, 1, float32(math.Inf(1))}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := grid.match("next", tc.stats)
			if got != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("got %+v, %v, want %+v, %v", got, err, tc.want, tc.err)
			}
		})
	}
}

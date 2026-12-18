package pick

import (
	"errors"
	"image"
)

func reportBoxes(bounds image.Rectangle, seed image.Point, boxes []image.Rectangle, best image.Rectangle, err error,
	report func(image.Rectangle, float64, string)) {
	for _, box := range boxes {
		switch {
		case box.Empty():
			report(box, 0, "too small")
		case !box.In(bounds):
			report(box, 0, "outside frame")
		case !seed.In(box):
			report(box, 0, "misses seed")
		case best.Empty():
			report(box, 0, "invalid candidate set")
		default:
			score := float64(best.Dx()*best.Dy()) / float64(box.Dx()*box.Dy())
			reason := ""
			switch {
			case score < 1:
				reason = "larger box"
			case errors.Is(err, ErrTiedBoxes):
				reason = "tied"
			case err != nil:
				reason = err.Error()
			}
			report(box, score, reason)
		}
	}
}

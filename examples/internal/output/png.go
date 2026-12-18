// Package output saves images for the example commands.
package output

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

// WritePNG reports the file and its dimensions after a successful write.
func WritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
		return err
	}
	size := img.Bounds().Size()
	fmt.Printf("wrote %s (%dx%d)\n", filepath.ToSlash(path), size.X, size.Y)
	return nil
}

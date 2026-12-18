// Package kernels loads precompiled CUDA kernels.
package kernels

import (
	_ "embed"

	"github.com/eitamring/gocudrv/cuda"
)

//go:embed shift.ptx
var shiftPTX []byte

// LoadShift loads the patch search kernels. The caller closes the module.
func LoadShift(gpu *cuda.Context) (*cuda.Module, error) {
	return gpu.LoadModule(shiftPTX)
}

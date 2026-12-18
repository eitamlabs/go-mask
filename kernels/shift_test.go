package kernels

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

func TestShiftKernelPair(t *testing.T) {
	source, err := os.ReadFile("shift.cu")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct {
		name string
		data []byte
		hash string
	}{
		{"shift.cu", source, "ae77403f580042451642739db17ea8acefecfe19810681d4394b66b2ae21e251"},
		{"shift.ptx", shiftPTX, "293c05e75078816f50e91d614b63b15cbf88066042860bed3a04a7633e4cc3bb"},
	} {
		data := bytes.ReplaceAll(file.data, []byte("\r\n"), []byte("\n"))
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != file.hash {
			t.Errorf("%s hash %s, want %s", file.name, got, file.hash)
		}
	}
}

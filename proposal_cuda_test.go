//go:build cuda_integration

package mask

import (
	"bytes"
	"context"
	"image"
	"reflect"
	"testing"

	"github.com/eitamlabs/go-cudakit"
)

func gpuWorker(t testing.TB) *cudakit.Worker {
	t.Helper()
	worker, err := cudakit.NewWorker(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := worker.Close(); err != nil {
			t.Error(err)
		}
	})
	return worker
}

func TestProposalParity(t *testing.T) {
	worker := gpuWorker(t)
	for _, src := range []*image.NRGBA{clutter(), fixture(t, "stripe").Source} {
		cpu, gpu := newGrid(*src), newGrid(*src)
		if err := cpu.foregroundCPU(t.Context(), *src); err != nil {
			t.Fatal(err)
		}
		// Call CUDA directly so automatic fallback cannot hide a launch error.
		if err := worker.Do(t.Context(), func(s *cudakit.Session) error { return gpu.foregroundCUDA(t.Context(), s, *src) }); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(cpu.support, gpu.support) {
			t.Fatal("foreground differs")
		}
		want, err := cpu.components(t.Context(), *src)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Propose(t.Context(), worker, src)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("component mismatch: %v", err)
		}
	}
	for _, name := range []string{"dark can", "stripe", "clipped crop", "no cleanup"} {
		req := fixture(t, name)
		gpu, err := RunRGBA(t.Context(), worker, req)
		if err != nil {
			t.Fatal(err)
		}
		cpu, err := req.RunAuto(t.Context(), nil)
		if err != nil || !bytes.Equal(cpu.Alpha, gpu.Alpha) {
			t.Fatalf("mask mismatch %s: %v", name, err)
		}
	}
}

func BenchmarkCUDA(b *testing.B) {
	worker := gpuWorker(b)
	strict := workerFunc(func(ctx context.Context, run func(*cudakit.Session) error) error {
		if err := worker.Do(ctx, run); err != nil {
			b.Fatal(err)
		}
		return nil
	})
	benchmarkBench(b, strict)
}

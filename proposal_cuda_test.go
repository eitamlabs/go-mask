//go:build cuda_integration

package mask

import (
	"bytes"
	"image"
	"image/draw"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/eitamlabs/go-cudakit"
	"github.com/eitamlabs/go-mask/pick"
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
	for _, src := range []*image.NRGBA{clutter(), edgeFixture(), fixture(t, "stripe").Source} {
		cpu, gpu := referenceGrid(*src), newGrid(*src)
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
}

func TestCropParity(t *testing.T) {
	worker := gpuWorker(t)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 28 {
		req := fixture(t, "stripe")
		for k := range req.Source.Pix {
			req.Source.Pix[k] = byte(rng.Uint32())
		}
		b := image.Rect(rng.IntN(40), rng.IntN(30), 40+rng.IntN(40), 30+rng.IntN(32))
		req.Region.Box = b
		req.Region.Seed = b.Min
		req.Source.Pix[req.Source.PixOffset(b.Min.X, b.Min.Y)+3] = 255
		req.Region.LowSaturation = i%2 == 0
		req.Params = DefaultParams()
		req.Params.CloseRadius = rng.IntN(32)
		req.Params.FeatherRadius = rng.IntN(9)
		got, err := RunRGBA(t.Context(), worker, req)
		if err != nil || !bytes.Equal(got.Alpha, Reference(req)) {
			t.Fatalf("case %d box %v params %+v: %v", i, b, req.Params, err)
		}
	}
}

func BenchmarkCUDA(b *testing.B) {
	w := gpuWorker(b)
	src := clutter()
	req := Request{FrameID: "bench", Source: src, Region: pick.Region{Box: image.Rect(200, 50, 425, 275), Seed: image.Pt(300, 140), Background: [3]float32{.4, .6, .4}, MaterialHue: .63}}
	b.Run("Proposals720p", func(b *testing.B) {
		for b.Loop() {
			got, err := Propose(b.Context(), w, src)
			if err != nil || len(got) != 4 {
				b.Fatal(err)
			}
		}
	})
	b.Run("Mask225_720p", func(b *testing.B) {
		for b.Loop() {
			if _, err := RunRGBA(b.Context(), w, req); err != nil {
				b.Fatal(err)
			}
		}
	})
	hd := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
	draw.Draw(hd, src.Rect, src, image.Point{}, draw.Src)
	req.Source = hd
	b.Run("Mask225_1080p", func(b *testing.B) {
		for b.Loop() {
			if _, err := RunRGBA(b.Context(), w, req); err != nil {
				b.Fatal(err)
			}
		}
	})
}

<p align="center">
  <img src="docs/logo.svg" alt="go-mask" width="150">
</p>

# go-mask

![Three toy cars before and after I changed the blue Beetle to magenta](docs/car/before-after.png)

## On my bench

I took a photo of my bench and ran `mask.Propose` once on the whole frame.
I got 10 proposals. I drew each box and its mask outline in the same colour.

![Ten numbered boxes and mask outlines on my bench](docs/bench/proposals.png)

Look at number 5. I put two LEDs there and got one mask back.
Touching objects can merge. The numbers just tell me which proposal I'm
looking at. Go-mask doesn't know what the parts are.

I used this command from the repo root. It needs CUDA.

```sh
go run ./examples/bench -image testdata/phone-01-clutter.jpg -out docs/bench
```

It also writes [just the masks](docs/bench/masks.png).

## Requirements

CUDA is required for masks, whole-frame proposals and patch tracking. These
operations share one NVIDIA GPU worker through `go-cudakit` and `gocudrv`.
A missing worker or device context returns `mask.ErrNoCUDA` (also available as
`pick.ErrNoCUDA`). Worker and CUDA errors propagate to the caller.
The region picker runs independently. The caller owns the tracking history.

## Pick a region and run a mask

Use a zero-origin `*image.NRGBA` with straight RGBA8 pixels. Row padding is fine.
Supply one or more half-open boxes in source coordinates. The smallest box containing
the seed wins. A tie or an empty sample returns an error and no region.

```go
region, err := (pick.RegionPicker{}).Pick(src, seed, boxes)
if err != nil {
    return mask.Result{}, err
}
return mask.RunRGBA(ctx, worker, mask.Request{
    FrameID: frameID,
    Source:  src,
    Region:  region,
})
```

Import `github.com/eitamlabs/go-mask` and `github.com/eitamlabs/go-mask/pick`.
Create the worker once with `cudakit.NewWorker(ctx, 0)` and close it after the last call.
Keep the source unchanged between picking and masking. Weak hues use background
contrast. A transparent seed returns `mask.ErrOccludedSeed`.

The result carries the frame ID, the source box and an owned alpha slice.
Each row has `Box.Dx()` bytes, starting at the top left of the box.

For inspection, `RegionPicker.PickDebug` accepts a callback with each box,
its score and a rejection reason. An empty reason marks the winner. The
score is the smallest eligible area divided by the box area, so a tie can
score 1 without winning. Ineligible boxes score 0. `req.RunDebug(ctx, worker)`
returns the same result plus a grayscale map of raw CUDA material support
before cleanup. Each byte averages a 4 by 4 tile from the crop origin, with
partial tiles at the edges. Ordinary calls skip both diagnostics.

## Find objects across a mat

Call `mask.Propose(ctx, worker, src)` once per frame. The mat should cover most
of the image. Its median colour and variation set the contrast threshold.
CUDA tests one sample per tile (2 by 2 at 720p). The proposal pass joins
adjacent foreground runs and drops specks smaller than nine samples. Each proposal
owns its mask runs, exterior outline, box, area, mean colour, hue, elongation
and aspect. Touching objects can merge. `req.VisitProposals` reports the same
measurements without handing the caller the runs.

## Track a box between frames

Pass the previous box and two equal-sized frames to the same worker. Keep both
frames unchanged until the call returns. Row strides may differ.

```go
shift, err := pick.EstimateShift(ctx, worker, pick.ShiftRequest{
    FrameID:  currentID,
    Previous: previous,
    Current:  current,
    Box:      region.Box,
})
```

On success, check `shift.FrameID` against the active frame before adding
`image.Pt(int(shift.DX), int(shift.DY))` to the box and seed. Check that both
still fit the frame. Any error leaves the result empty.

The default search compares RGB samples four pixels apart over shifts of up to
24 pixels per axis. It uses only samples that fit at every shift and limits
the search to 8 Mi sample visits. Adjust `pick.DefaultShiftParams()` for a
different box size or range.

The lowest sum of absolute RGB differences wins. Confidence is the best score
outside the winner's 3×3 neighborhood divided by the winning score. A distinct
exact match has infinite confidence. Low contrast returns `pick.ErrLowTexture`,
a tied or weak competing match returns `pick.ErrIndistinct`, and a winner on
the search perimeter returns `pick.ErrSearchLimit`.

## Recolour a moving part

![The near ear cup changes colour as the headphones move](examples/recolour/demo.gif)

I used synthetic headphones for this loop. [Try the webcam or replay a
folder of frames](examples/recolour/README.md) to track a part from one
point and write a GIF.

## Checks

Build and test with `CGO_ENABLED=0`. The embedded PTX needs an NVIDIA driver at
runtime. No CUDA toolkit is required. Ordinary tests run without a GPU.

```sh
go test ./...
go test -tags cuda_integration -count=1 -p 1 ./...
```

The mask test compares every alpha byte with the test reference. The tolerance
is zero for the dark can, stripe, clipped crop and unfiltered crop. The occluded
seed must return no mask. The shift test checks translations, confidence and
rejections against the Go reference. The shift and support PTX were built with NVRTC 12.6.85
using `--gpu-architecture=compute_75 --fmad=false`.

## CUDA timings

Median time per call on a shared GeForce RTX 4070 Ti, with Go 1.27.5 on
Windows, a reused worker and a warm, writable CUDA cache. Each measurement
includes transfers and host processing. GPU load can affect the results.

| Operation | Frame | Median of 5 runs, 20 calls each |
| --- | --- | ---: |
| Whole-frame proposals | 1280 × 720 | 3.49 ms |
| 225 × 225 mask | 1280 × 720 | 1.77 ms |
| 225 × 225 mask | 1920 × 1080 | 2.16 ms |

```sh
go test -tags cuda_integration -p 1 -run '^$' -bench '^BenchmarkCUDA$' -benchtime=20x -count=5 .
```

## License

MIT. See [LICENSE](LICENSE).

<p align="center">
  <img src="docs/logo.svg" alt="go-mask" width="150">
</p>

# go-mask

Point at a part and give it a box. The picker samples the part and its background.
The CUDA mask uses those colours to separate the part from its surroundings.

[Follow one red LED from a bench photo to the final mask](docs/how-the-mask-works.md).

## Status

The picker runs on the CPU. Masking and patch tracking share one NVIDIA GPU
worker through `go-cudakit` and `gocudrv`. The caller owns the tracking history.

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
go test -tags cuda_integration -v ./... -run TestMaskParity
go test -tags cuda_integration -v ./... -run TestShiftParity
```

The mask test compares every alpha byte with the test reference. The tolerance
is zero for the dark can, stripe, clipped crop and unfiltered crop. The occluded
seed must return no mask. The shift test checks translations, confidence and
rejections against the Go reference. The shift PTX was built with NVRTC 12.6.85
using `--gpu-architecture=compute_75 --fmad=false`.

## License

MIT. See [LICENSE](LICENSE).

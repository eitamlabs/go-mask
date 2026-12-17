<p align="center">
  <img src="docs/logo.svg" alt="go-mask" width="150">
</p>

# go-mask

Point at a part and give it a box. The picker samples the part and its background.
The CUDA mask uses those colours to separate the part from its surroundings.

## Status

GoSketch and Flux now need the same region picker and mask. Both are available here.
The picker runs on the CPU. The mask runs on an NVIDIA GPU through `go-cudakit`
and `gocudrv`. Tracking and observations still belong to the calling application.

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

## Checks

Build and test with `CGO_ENABLED=0`. The embedded PTX needs an NVIDIA driver at
runtime. No CUDA toolkit is required. Ordinary tests run without a GPU.

```sh
go test ./...
go test -tags cuda_integration -v ./... -run TestMaskParity
```

The hardware test compares every alpha byte with the test reference. The tolerance
is zero for the dark can, stripe, clipped crop and unfiltered crop. The occluded
seed must return no mask.

## License

MIT. See [LICENSE](LICENSE).

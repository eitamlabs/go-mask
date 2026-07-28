<p align="center">
  <img src="docs/logo.svg" alt="go-mask" width="150">
</p>

# go-mask

Point at a thing. Get a mask, an observation, and the means to keep both as the thing moves.

No object detector, anywhere. Because you point, nothing has to recognise. One point and one box
become colour cues, a GPU region plan, a cleaned-up mask, a timestamped observation, and the
per-frame quantities to follow it: first moments and a correlation-based shift.

Pure Go. `CGO_ENABLED=0`, no `import "C"`, ever. The GPU work reaches the NVIDIA driver through
gocudrv, which binds the CUDA Driver API with purego and `dlopen`.

## Status

No functionality yet, on purpose. The code runs today inside a private application under
`internal/`, where no other module can import it. The gate for moving it here is two consumers
compiling against it, never anticipation. The second does not exist yet, so this repository is a
bookmark.

## Dependencies

`go-video` for frames, `go-cudakit` for CUDA plumbing, nothing else. Needs an NVIDIA GPU and a
driver; no CUDA toolkit, because the PTX ships precompiled.

## License

MIT. See [LICENSE](LICENSE).

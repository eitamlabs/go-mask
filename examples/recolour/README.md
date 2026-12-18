# Click once and recolour a moving part

![Synthetic headphones moving as the near ear cup cycles through the colour wheel](demo.gif)

I drew the headphones in Go and gave the program one point on the red
shell in the first frame, (132, 115). CUDA tracks the movement and
computes the mask for each frame.

Run these commands from the repository root. You need Go 1.24 or later
and an NVIDIA driver for CUDA device 0. The kernels come with go-mask.

## Try a webcam

```sh
go run ./examples/recolour -live -size 144 -out headphones.gif
```

Open the local address printed in the terminal and allow camera access.
Hold a coloured ear cup against a plain wall. Move the pointer until the
square surrounds the cup with a little wall to spare. Click the plastic
once, then move slowly. The preview shows the pixels going into the GIF.

The browser sends 36 frames at 320 × 240 to a server on the loopback
interface. It requests video only. The server writes `headphones.gif`
in the current directory and exits. The browser stops the camera after
capture. Close the tab and press Ctrl+C in the terminal to cancel early.

## Rebuild the demo without a camera

```sh
go run ./examples/recolour -synthetic demo-frames
go run ./examples/recolour -frames demo-frames -seed 132,115 -size 144 -out examples/recolour/demo.gif
go test -count=1 -tags cuda_integration ./examples/recolour -run TestTrackFolder
```

The first command creates a new folder. Use a fresh name if it already
exists. To use your own recording, put equal-sized PNG or JPEG frames in
a folder in filename order, such as `000.png`, `001.png`, `002.png`.
Give `-seed` the first frame's x,y in pixels from the top left.

```sh
go run ./examples/recolour -frames my-frames -seed 160,120 -size 112 -out my-clip.gif
```

## What moves

The click centres a square. On each later frame, `pick.EstimateShift`
compares the previous square with the new frame on CUDA. I add the
winning shift to both the seed and the box. Keeping the original frames
for this comparison matters. Otherwise the tracker sees a different
colour every time.

On every frame, `RegionPicker.Pick` samples the material and background
on the CPU. `mask.RunRGBA` computes alpha on the same CUDA worker used
for tracking. Go blends the cycling hue into a copy using that alpha,
keeps the highlights and packs the result into a GIF.

On a GeForce RTX 4070 Ti with driver 610.88, I measured 3.91 seconds
across the 36 synthetic frames for picking, tracking and masking together.
That includes the first call and excludes decoding, tinting and GIF
encoding. The GIF plays at 10 frames per second. Live capture waits for
each result, so a slow frame stretches the recording.

## Honest limits

The tracker moves a fixed square. It can't follow a big rotation, a
change of scale or an object hidden by a hand. A hand with a similar
colour can get tinted too. For a grey or black shell the mask relies on
background contrast. Try a lighter wall.

Keep the whole square inside the picture and the motion under 24 pixels
per axis between frames. Use `-size` from 8 to 224. If a match is weak,
ambiguous or on the search boundary, the program stops. Start again with
a tighter box around a distinctive edge.

Keep clips short. The program holds all the paletted frames in memory
until it writes the GIF. Each frame has at most 256 colours, so a camera
image can look grainy.

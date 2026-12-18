# How the mask works

## 1. Start with two LEDs

I want the red plastic. The blue LED touches it, both cast shadows and the
metal legs run off the edge. I cropped a phone photo to 320 × 240 after
downscaling so we can follow the same pixels all the way through.

![Two LEDs on a pale bench, with the red one above the blue one](walkthrough/input.png)

## 2. Pick the plastic and sample the bench

I put the seed at (146, 75), inside the yellow box from (90, 28) up to but
excluding (224, 162). On the CPU, `RegionPicker.Pick` samples a 5 × 5 patch
around the dot and a four-pixel ring just outside the box, tinted blue here.
It picked RGB (162, 72, 75) for the plastic and (197, 186, 182) for the bench.

![Seed on the red body, yellow box and blue sampling ring](walkthrough/pick.png)

## 3. See what stands out

I set `LowSaturation` on a copy of the region and ran `RunRGBA` with both
cleanup radii at zero. This shows how different each pixel is from the
bench. At 128 or brighter, I get 8,645 pixels. Look at the bottom of the
box. The blue LED stands out just as well as the red one.

![Contrast alone keeps both LEDs and parts of the legs](walkthrough/foreground.png)

## 4. Ask for red

With the original region and cleanup still off, CUDA weights that contrast
by how closely the hue matches and how saturated the pixel is. Now 5,077
pixels make the same cutoff. The blue plastic drops out, along with most
of the metal. The pink shadow is trickier.

![Material support keeps the red body and some of its shadow](walkthrough/support.png)

## 5. Read the final alpha

I ran the original pick with the defaults. Closing with an eight-pixel
radius fills small gaps. A 5 × 5 average softens the edge. The result has
one byte per pixel in the box, 17,956 bytes here. I drew black outside
the box to keep the pictures lined up.

![Final alpha with a white centre and a soft grey edge](walkthrough/alpha.png)

## 6. Lift it off the bench

Here I used all 256 alpha levels to put the original pixels over a
checkerboard. White in the mask keeps the photo, black shows the board
and grey mixes the two. This is where I check for a fringe before I
change the colour.

![Red plastic over a checkerboard with a faint pink fringe](walkthrough/cutout.png)

## 7. Check the edge on the photo

I drew a green line just inside the 128 cutoff. There are 5,278 pixels
at or above it. See the little bulge under the red LED? Putting the line
back on the photo makes it easy to see where the shadow slipped in.

![Green outline following the red LED and part of the shadow below it](walkthrough/outline.png)

## Honest limits

I supplied the box. Given several boxes, `Pick` chooses the smallest one
containing the seed and rejects a tie. It returns no candidate scores or
rankings. A grey seed also loses the hue check, so the contrast picture
above is a good warning about what else might get through.

## Rebuild the pictures

I got these counts on a GeForce RTX 4070 Ti with driver 610.88. From the
repository root, run the [generator](../examples/walkthrough/main.go) on
CUDA device 0 with an NVIDIA driver installed.

```sh
go run ./examples/walkthrough
```

It reads the committed [crop](walkthrough/input.png), prints the sampled
colours and counts, and rewrites the other six PNGs beside it.

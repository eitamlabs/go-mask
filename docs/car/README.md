# A paint job for the Beetle

![I changed the blue car at the top right to magenta. The other two kept their paint.](before-after.png)

I picked the door at (1700, 500) in the [original photo](toy-cars.jpg).
I gave the picker a box from (1330, 181) up to, but excluding, (2242, 756).
I had to supply the box. I haven't taught it what a Beetle is.

## How it works

I use `RegionPicker.Pick` to sample a 5 × 5 patch of paint and a thin ring
outside the box. Then `mask.RunRGBA` weighs the colour match against the
background on CUDA. I turned off closing and feathering here. I want the
gaps around the glass.

The windscreen gave me a few blue pixels too. I check a 21 × 21 patch
around each match on CUDA and drop isolated specks. I also ignore weak
colour on the tyres. Here's the mask I actually used, cropped to the box.

![White paint mask with black gaps for the wheels, windows and chrome](mask.png)

White gets the new hue. Black keeps the original pixel. Grey gets a mix.
I keep the paint's saturation and brightness, so the dents and reflections
survive. The pale strip along the roof barely changes. A second blue car
inside the box would get a paint job too.

## Run it

CUDA is required. I ran this from the repository root on device 0.
The [example](../../examples/recolour/still.go) embeds the PTX. I compiled
[tint.cu](../../examples/recolour/tint.cu) with NVRTC 12.6.85 and
`--gpu-architecture=compute_75 --fmad=false`.

```sh
go run ./examples/recolour -image docs/car/toy-cars.jpg -point 1700,500 -box 1330,181,2242,756 -hue 0.83 -out beetle.png -mask docs/car/mask.png -compare docs/car/before-after.png
go test -tags cuda_integration -count=1 -run TestBeetle ./examples/recolour
```

I use turns for hue. Zero is red, a third is green and two thirds is blue.
`beetle.png` is full size. I shrink both photos to a third of their width
for the comparison. The test checks every unpicked pixel at full size.

I used [Toy Cars.jpg](https://commons.wikimedia.org/wiki/File:Toy_Cars.jpg)
by the National Museum of American Diplomacy, United States Department of
State. It's in the public domain in the United States as a work of the
United States federal government.

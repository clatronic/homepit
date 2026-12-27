package main

import (
	"image"
	"image/color"
	"image/png"
	"os"

	"cockpitfenster/cockpit"
)

// seats draws the neutral frames for three monitors: the usual view, and from the seat at two zooms.
func seats(file string) {
	const h = 430
	d := cockpit.Usual
	W := int(h*d.Left)*2 + int(h*d.Middle) + 16
	out := image.NewRGBA(image.Rect(0, 0, W, 3*(h+10)))
	for r, high := range []float64{0, 29.3, 44.4} {
		x0 := 0
		for _, place := range []string{"links", "mitte", "rechts"} {
			w := int(h * d.Left)
			if place == "mitte" {
				w = int(h * d.Middle)
			}
			v := cockpit.Plain.Look(place, d)
			if r > 0 {
				v = cockpit.Plain.FromSeat(place, cockpit.Outside{Height: high, Left: d.Between(high, d.Left), Right: d.Between(high, d.Right)})
			}
			px := cockpit.Plain.Model().Frame(v, w, h, true)
			for y := range h {
				for x := range w {
					i := (y*w + x) * 4
					k := 255 - int(px[i+3])
					out.SetRGBA(x0+x, r*(h+10)+y, color.RGBA{uint8(int(px[i+2]) + 150*k/255), uint8(int(px[i+1]) + 185*k/255), uint8(int(px[i]) + 220*k/255), 255})
				}
			}
			x0 += w + 8
		}
	}
	f, _ := os.Create(file)
	png.Encode(f, out)
	f.Close()
}

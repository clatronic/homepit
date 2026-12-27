// vergleich draws the frames of planes below each other: go run ./vergleich out.png [folder with packages, aircraft]
package main

import (
	"image"
	"image/color"
	"image/png"
	"os"

	"cockpitfenster/cockpit"
	"cockpitfenster/flugzeug"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "sitz" {
		seats(os.Args[2])
		return
	}
	rows := []*cockpit.Plane{cockpit.Plain}
	for i := 2; i+1 < len(os.Args); i += 2 {
		a, err := flugzeug.Open([]string{os.Args[i]}).Find(os.Args[i+1], "")
		if err != nil {
			panic(err)
		}
		p, fits, err := a.Make(cockpit.Usual)
		if err != nil {
			panic(err)
		}
		println(a.Name, fits)
		rows = append(rows, p)
	}
	const h, gap = 520, 8
	W := int(h*cockpit.Usual.Left)*2 + int(h*cockpit.Usual.Middle) + 2*gap
	out := image.NewRGBA(image.Rect(0, 0, W, len(rows)*(h+20)-20))
	for r, p := range rows {
		x0 := 0
		for _, place := range []string{"links", "mitte", "rechts"} {
			w := int(h * cockpit.Usual.Left)
			if place == "mitte" {
				w = int(h * cockpit.Usual.Middle)
			}
			px := p.Model().Frame(p.Look(place, cockpit.Usual), w, h, true)
			for y := range h {
				for x := range w {
					i := (y*w + x) * 4
					k := 255 - int(px[i+3])
					out.SetRGBA(x0+x, r*(h+20)+y, color.RGBA{uint8(int(px[i+2]) + 150*k/255), uint8(int(px[i+1]) + 185*k/255), uint8(int(px[i]) + 220*k/255), 255})
				}
			}
			x0 += w + gap
		}
	}
	f, _ := os.Create(os.Args[1])
	png.Encode(f, out)
	f.Close()
}

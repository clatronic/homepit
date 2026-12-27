package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"cockpitfenster/cockpit"
)

// Only draws pictures of the rain in flight: BILDER=folder go test -run Fahrtwind .
func TestFahrtwind(t *testing.T) {
	dir := os.Getenv("BILDER")
	if dir == "" {
		t.Skip()
	}
	for _, flow := range []float64{0, .5, 1} {
		for _, place := range []string{"links", "mitte", "rechts"} {
			w, h := 1280, 720
			if place == "mitte" {
				w = 1720
			}
			p := newPicture(place, w, h, make([]byte, w*h*4))
			p.look(cockpit.Plain, options{}.look(cockpit.Plain, place, cockpit.Usual, usualHeight), true)
			p.setLight(lights[0].light)
			p.flow = flow
			p.setRain(1)
			n := 0
			for range 90 {
				n += len(p.move(.066))
			}
			t.Log(place, flow, n/90, "parts a picture")
			p.paint(p.all())
			m := image.NewRGBA(p.all())
			for i := range w * h {
				a, back := int(p.out[i*4+3]), [3]int{200, 170, 150}
				if i/w > h*55/100 {
					back = [3]int{90, 110, 95}
				}
				var c [3]uint8
				for n := range 3 {
					c[n] = uint8(int(p.out[i*4+n]) + back[n]*(255-a)/255)
				}
				m.SetRGBA(i%w, i/w, color.RGBA{c[2], c[1], c[0], 255})
			}
			f, _ := os.Create(dir + "/wind-" + string(rune('0'+int(flow*2))) + place + ".png")
			png.Encode(f, m)
			f.Close()
		}
	}
}

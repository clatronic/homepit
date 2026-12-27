package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"

	"cockpitfenster/cockpit"
)

// The wipers must take the drops away, leave nothing behind, and stop where they rest.
func TestWipers(t *testing.T) {
	for _, place := range []string{"mitte", "rechts"} {
		w, h := 1720, 720
		if place == "rechts" {
			w = 1280
		}
		out := make([]byte, w*h*4)
		p := newPicture(place, w, h, out)
		p.look(cockpit.Plain, options{}.look(cockpit.Plain, place, cockpit.Usual, usualHeight), true)
		p.setLight(lights[0].light)
		p.setRain(1)
		p.paint(p.all())
		save := func(name string) {
			dir := os.Getenv("BILDER")
			if dir == "" {
				return
			}
			m := image.NewRGBA(image.Rect(0, 0, w, h))
			for i := range w * h {
				a, back := int(out[i*4+3]), [3]int{200, 160, 120}
				if i/w > h*55/100 {
					back = [3]int{70, 95, 80}
				}
				var c [3]uint8
				for n := range 3 {
					c[n] = uint8(int(out[i*4+n]) + back[n]*(255-a)/255)
				}
				m.SetRGBA(i%w, i/w, color.RGBA{c[2], c[1], c[0], 255})
			}
			f, _ := os.Create(dir + "/" + name + ".png")
			png.Encode(f, m)
			f.Close()
		}
		save(place + "-aus")
		wet := func() (n int) {
			for _, d := range p.drops {
				if d.wait <= 0 {
					n++
				}
			}
			return n
		}
		before := wet()
		p.running = [2]int{2, 2}
		for i := range 60 {
			for _, r := range p.move(.033) {
				p.paint(r)
			}
			if i == 38 || i == 45 {
				save(place + "-" + string(rune('a'+i-38)))
			}
		}
		parts := string(out)
		p.paint(p.all())
		if parts != string(out) {
			t.Errorf("%s: a rest of the wiper", place)
		}
		t.Log(place, "drops", before, wet())
		if wet() > before*93/100 {
			t.Errorf("%s: %d drops of %d are left", place, wet(), before)
		}
		p.running = [2]int{}
		for range 60 {
			p.move(.033)
		}
		if p.wiping() {
			t.Error("still wiping")
		}
	}
}

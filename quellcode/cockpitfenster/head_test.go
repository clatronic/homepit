package main

import (
	"testing"

	"cockpitfenster/cockpit"
)

func BenchmarkFollow(b *testing.B) {
	for _, place := range []string{"mitte", "links"} {
		b.Run(place, func(b *testing.B) {
			w, h := 3440, 1440
			if place == "links" {
				w, h = 1920, 1080
			}
			p := newPicture(place, w, h, make([]byte, w*h*4))
			v := options{}.look(cockpit.Plain, place, cockpit.Usual, usualHeight)
			p.look(cockpit.Plain, v, true)
			p.setLight(lights[0].light)
			for i := range b.N {
				v.X += float64(i%2*2-1) * .01
				p.follow(cockpit.Plain, v, nil)
				p.paint(p.all())
			}
		})
	}
}

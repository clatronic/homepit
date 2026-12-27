package main

import (
	"testing"

	"cockpitfenster/cockpit"
)

func BenchmarkMove(b *testing.B) {
	for _, run := range []int{-1, 0, 2} {
		w, h := 3440, 1440
		p := newPicture("mitte", w, h, make([]byte, w*h*4))
		p.look(cockpit.Plain, options{}.look(cockpit.Plain, "mitte", cockpit.Usual, usualHeight), true)
		p.setLight(lights[0].light)
		p.setRain(1)
		p.running = [2]int{run, run}
		b.Run([]string{"ohne", "ruhend", "", "schnell"}[run+1], func(b *testing.B) {
			n := 0
			for range b.N {
				for _, r := range p.move(.033) {
					p.paint(r)
					n++
				}
			}
			b.ReportMetric(float64(n)/float64(b.N), "teile")
		})
	}
}

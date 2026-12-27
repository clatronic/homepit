package main

import "testing"

func TestMenuBelowTheMouse(t *testing.T) {
	const w, h = 200, 40
	paint := func(at func(x, y int) [3]byte) []byte {
		px := make([]byte, w*h*4)
		for y := range h {
			for x := range w {
				c := at(x, y)
				copy(px[(y*w+x)*4:], c[:])
			}
		}
		return px
	}
	button := paint(func(x, y int) [3]byte {
		if x > 20 && x < 180 && y > 10 && y < 24 {
			return [3]byte{251, 201, 76}
		}
		return [3]byte{80, 71, 63}
	})
	if !menuIn(button, w, h) {
		t.Error("the only button is below the mouse")
	}
	sky := paint(func(x, y int) [3]byte { return [3]byte{251, byte(195 + x/15), byte(70 + x/15)} })
	if menuIn(sky, w, h) {
		t.Error("the sky is taken for a button")
	}
}

package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"testing"

	"cockpitfenster/cockpit"
	"cockpitfenster/kopf"
)

// BILDER names a folder for pictures of what the pilot sees at the limits of the head's movement.
func TestGrenzen(t *testing.T) {
	dir := os.Getenv("BILDER")
	if dir == "" {
		t.Skip("BILDER nennt keinen Ordner")
	}
	for i, s := range []kopf.Shift{{}, {Right: -.24}, {Right: .24}, {Right: -.18, Ahead: .10}, {Right: -.14, Up: .063, Ahead: .087}, {Right: .14, Up: -.063, Ahead: .087}, {Up: .11}} {
		sheet := image.NewRGBA(image.Rect(0, 0, 640*2+1147, 480))
		x0 := 0
		for _, place := range []string{"links", "mitte", "rechts"} {
			w, h := 640, 360
			if place == "mitte" {
				w, h = 1147, 480
			}
			v := moved(options{}.look(cockpit.Plain, place, cockpit.Usual, usualHeight), cockpit.Plain.Front.Turn, s)
			pix := cockpit.Plain.Model().Frame(v, w, h, true)
			for y := range h {
				for x := range w {
					q, p := pix[(y*w+x)*4:][:4], sheet.Pix[sheet.PixOffset(x0+x, y):][:4]
					bg := [3]int{120, 170, 220}
					if y > h*55/100 {
						bg = [3]int{90, 115, 65}
					}
					if x > w*45/100 && x < w*47/100 && y > h/2 && y < h*56/100 {
						bg = [3]int{200, 60, 50}
					}
					for c := range 3 {
						p[c] = byte(int(q[2-c]) + bg[c]*(255-int(q[3]))/255)
					}
					p[3] = 255
				}
			}
			x0 += w
		}
		f, _ := os.Create(fmt.Sprintf("%s/kopf-%d.png", dir, i))
		png.Encode(f, sheet)
		f.Close()
	}
}

package main

import (
	"fmt"
	"image"
	"log"
	"time"
)

// beamwork is what the windows' thread keeps for projectors.
type beamwork struct {
	covers  []*layer // black, at the edges
	covered string   // what they were made for
	test    string   // the same of the picture for aligning, which lies in overlay.signs
}

// cover keeps the edges of the pictures black that the pilot does not want on the canvas.
func (o *overlay) cover() {
	type strip struct {
		at  display
		how cover
	}
	var all []strip
	if d := o.opt.Desk; d != nil && d.Kind != "" && !o.missing {
		for _, s := range d.screens() {
			for _, at := range o.displays() {
				if s.Name != "" && s.is(at) && s.Cover != (cover{}) {
					all = append(all, strip{at, s.Cover})
				}
			}
		}
	}
	if key := fmt.Sprint(all); key != o.beam.covered {
		for _, l := range o.beam.covers {
			l.close()
		}
		o.beam.covers, o.beam.covered = nil, key
		for _, s := range all {
			for _, r := range s.how.strips(s.at.W, s.at.H) {
				l, px, err := newWindow(0, "Rand", display{X: s.at.X + r.Min.X, Y: s.at.Y + r.Min.Y, W: r.Dx(), H: r.Dy()})
				if err != nil {
					log.Printf("Rand: %v", err)
					continue
				}
				for i := 3; i < len(px); i += 4 {
					px[i] = 255
				}
				if err := l.send(image.Rect(0, 0, r.Dx(), r.Dy())); err != nil {
					log.Printf("Rand: %v", err)
				}
				showWindow.Call(l.hwnd, 8)
				o.beam.covers = append(o.beam.covers, l)
			}
		}
	}
	for _, l := range o.beam.covers { // the frames come up again now and then
		o.lift(l)
	}
}

// testPicture shows the picture for aligning on the monitors of this desk. The page has to ask again and again, otherwise
// it goes away: it covers everything, also the way to turn it off.
func (o *overlay) testPicture(d desk) {
	key := fmt.Sprint(d.screens())
	if o.beam.test != key {
		o.clearNumbers()
		o.beam.test = key
		for _, s := range d.screens() {
			for _, at := range o.displays() {
				if s.Name == "" || !s.is(at) {
					continue
				}
				l, px, err := newWindow(0, "Testbild", at)
				if err != nil {
					log.Printf("Testbild: %v", err)
					continue
				}
				drawTest(px, at.W, at.H, s.Cover)
				if err := l.send(image.Rect(0, 0, at.W, at.H)); err != nil {
					log.Printf("Testbild: %v", err)
				}
				showWindow.Call(l.hwnd, 8)
				o.signs = append(o.signs, l)
			}
		}
	}
	for _, l := range o.signs {
		o.lift(l)
	}
	o.signsTill = time.Now().Add(8 * time.Second)
	o.raisePages()
}

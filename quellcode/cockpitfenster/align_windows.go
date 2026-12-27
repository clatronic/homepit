package main

import (
	"image"
	"log"
	"strings"
	"time"

	"cockpitfenster/cockpit"
)

var (
	setCapture     = user32.NewProc("SetCapture")
	releaseCapture = user32.NewProc("ReleaseCapture")
	loadCursor     = user32.NewProc("LoadCursorW")
	setCursor      = user32.NewProc("SetCursor")
)

// aligning is the work of putting the frames right with the mouse.
type aligning struct {
	glass []*layer         // one on each monitor, it catches the mouse
	by    map[string]*drag // not drawn yet
	held  *layer           // the mouse button is down on this one
	at    point
	used  time.Time
}

const alignEnds = 5 * time.Minute // without a movement, so that nobody wonders why the simulator does not take the mouse

func (o *overlay) toggleAlign() {
	if o.align != nil {
		o.endAlign()
		return
	}
	if o.simCockpit() || o.opt.mode("view") == viewBare { // there is nothing to put right in the simulator's own cockpit or without an aircraft
		return
	}
	if !o.visible && !o.sim.Outside {
		o.turn(true)
	}
	a := &aligning{by: map[string]*drag{}, used: time.Now()}
	for _, l := range o.layers {
		if l.off {
			continue
		}
		g, px, err := newWindow(0, "Ausrichten", l.at)
		if err != nil {
			log.Printf("Ausrichten: %v", err)
			continue
		}
		g.place = l.place
		style, _, _ := windowLong.Call(g.hwnd, ^uintptr(19))
		setWindowLong.Call(g.hwnd, ^uintptr(19), style&^exTransparent)
		drawAlign(px, l.at.W, l.at.H, language(o.dir, windowsLanguage()))
		if err := g.send(image.Rect(0, 0, l.at.W, l.at.H)); err != nil {
			log.Printf("Ausrichten: %v", err)
		}
		showWindow.Call(g.hwnd, 8)
		a.glass = append(a.glass, g)
	}
	if len(a.glass) == 0 {
		return
	}
	o.align = a
	o.liftAlign()
	log.Print("Ausrichten an")
}

// liftAlign keeps the glass above the frames, and our pages above both.
func (o *overlay) liftAlign() {
	for _, g := range o.align.glass {
		o.lift(g)
	}
	o.raisePages()
}

func (o *overlay) endAlign() {
	if o.align == nil {
		return
	}
	releaseCapture.Call()
	for _, g := range o.align.glass {
		g.close()
	}
	o.align = nil
	log.Print("Ausrichten aus")
}

// alignMouse takes a message of the mouse, if it is for one of the windows here.
func (o *overlay) alignMouse(m *message) {
	a := o.align
	if a == nil {
		return
	}
	var g *layer
	for _, l := range a.glass {
		if l.hwnd == m.hwnd {
			g = l
		}
	}
	if g == nil {
		return
	}
	d := a.by[g.place]
	if d == nil {
		d = &drag{}
		a.by[g.place] = d
	}
	const move, leftDown, leftUp, rightDown, wheel, allWays = 0x200, 0x201, 0x202, 0x204, 0x20a, 32646
	switch m.id {
	case move:
		if c, _, _ := loadCursor.Call(0, allWays); c != 0 {
			setCursor.Call(c)
		}
		if a.held == g {
			d.right += float64(m.pt.x - a.at.x)
			d.down += float64(m.pt.y - a.at.y)
			a.at, a.used = m.pt, time.Now()
		}
	case leftDown:
		a.held, a.at, a.used = g, m.pt, time.Now()
		setCapture.Call(g.hwnd)
	case leftUp:
		a.held = nil
		releaseCapture.Call()
	case rightDown:
		*d, a.used = drag{}, time.Now()
		delete(o.opt.Each, g.place)
		o.look(true)
	case wheel: // the simulator turns its zoom at the same time, see holdZoom
		d.wheel += float64(int16(m.wParam>>16)) / 120
		a.used = time.Now()
	}
}

// alignStep draws what the mouse has done, and ends when the pilot is done.
func (o *overlay) alignStep() {
	a := o.align
	if a == nil {
		return
	}
	if v, _, _ := keyState.Call(0x1b); v&0x8001 != 0 {
		h, _, _ := inFront.Call()
		if strings.Contains(nameOf(windowText, h), "Flight Simulator") || ownPage(h) || h == 0 {
			o.endAlign()
			return
		}
	}
	if time.Since(a.used) > alignEnds || o.simCockpit() || o.opt.mode("view") == viewBare {
		o.endAlign()
		return
	}
	changed := false
	for place, d := range a.by {
		l := o.layer(place)
		if *d == (drag{}) || l == nil {
			continue
		}
		now := d.moved(o.opt.Each[place], o.viewOf(place).Height, l.at.H)
		*d = drag{}
		if now == o.opt.Each[place] {
			continue
		}
		if o.opt.Each == nil {
			o.opt.Each = map[string]cockpit.Adjust{}
		}
		o.opt.Each[place], changed = now, true
	}
	if changed {
		o.look(false)
	}
}

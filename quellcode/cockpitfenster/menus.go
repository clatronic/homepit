package main

// The frames step aside for the simulator's own menus, which lie below them. No event tells when one is open, so this
// goes by the mouse, the escape key, the colour of the menus' buttons and a clock that stands still.

import "time"

const (
	mouseNear  = 10                      // pixels that a nudge of the desk may move the mouse
	afterMouse = 2500 * time.Millisecond // that the frames wait once the mouse rests
	afterClick = 6 * time.Second         // a click may just have opened something that is still loading
	afterEsc   = 4 * time.Second
	afterShow  = 3 * time.Second
	clockStops = 3 * time.Second // without a new time the simulator is paused
)

type point struct{ x, y int32 }

// aside remembers for each window until when it stays hidden.
type aside struct {
	from  point // the mouse rested here
	since time.Time
	till  map[string]time.Time
	fresh time.Time // the frames have just come, until then it looks for a menu that was open before
	hold  time.Time // the pilot moves a slider: until then the frames show

	looked  time.Time
	covered map[string]bool // monitors with another program over the simulator
}

// touch is what the mouse and the keyboard did since the last step.
type touch struct {
	at        point
	on        string // the window below the mouse, empty over the page with the sliders
	down      bool
	escape    bool   // while the simulator is in front
	simulator string // the window that lies over the simulator's main one
}

// step returns which windows stay aside. busy looks whether a menu shows there, it is only asked when the time is up.
func (a *aside) step(now time.Time, t touch, busy func(place string) bool) map[string]bool {
	if a.till == nil {
		a.till, a.from, a.since, a.fresh = map[string]time.Time{}, t.at, now, now.Add(afterShow)
	}
	if _, known := a.till[t.simulator]; !known && now.Before(a.fresh) && t.simulator != "" {
		a.till[t.simulator] = now // looks at once
	}
	later := func(place string, d time.Duration) {
		if end := now.Add(d); place != "" && end.After(a.till[place]) {
			a.till[place] = end
		}
	}
	dx, dy := t.at.x-a.from.x, t.at.y-a.from.y
	if dx*dx+dy*dy > mouseNear*mouseNear {
		a.from, a.since = t.at, now
		later(t.on, afterMouse)
	} else if now.Sub(a.since) > time.Second { // slow drifting is no movement
		a.from, a.since = t.at, now
	}
	if t.down {
		later(t.on, afterClick)
	}
	if t.escape {
		later(t.simulator, afterEsc)
	}
	out := map[string]bool{}
	for place, end := range a.till {
		if !now.Before(end) {
			if !busy(place) {
				delete(a.till, place)
				continue
			}
			a.till[place] = now.Add(time.Second) // look again then
		}
		out[place] = now.After(a.hold)
	}
	return out
}

const menuW, menuH = 860, 360 // points that are looked at for the menus' buttons

// menuIn finds the pure blue of the simulator's buttons in blue, green, red, nothing: green is 179 on a real PC, on
// pictures of an HDR monitor up to 255. Nothing outside is as pure, and a button is wider than a spark of light. The
// button below the mouse is paler. The sky can be like that too, but it is not the same all along a wide bar.
func menuIn(px []byte, w, h int) bool {
	n, bars := 0, 0
	for y := range h {
		run, same, last := 0, 0, [3]byte{}
		for x := range w {
			p := px[(y*w+x)*4:]
			if p[0] > 225 && p[1] > 160 && p[2] < 40 {
				if run++; run >= 3 {
					n++
				}
			} else {
				run = 0
			}
			if q := [3]byte(p[:3]); q == last && pale(q) {
				if same++; same == barWide {
					bars++
				}
			} else {
				last, same = q, 1
			}
		}
	}
	return n >= 12 || bars >= 4
}

const barWide = 40

// pale is the blue of a button below the mouse, 251, 201, 76 on a real PC.
func pale(p [3]byte) bool {
	return p[0] > 243 && p[1] > 192 && p[1] < 210 && p[2] > 66 && p[2] < 86
}

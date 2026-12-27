package main

// The frames follow the head: another program or a camera here tells where it is, see kopf.

import (
	"log"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"

	"cockpitfenster/cockpit"
	"cockpitfenster/kopf"
)

type headwork struct {
	mode  int // as chosen: 0 off, 1 from the network, 2 a camera here
	stop  chan struct{}
	track *kopf.Tracker
	new   atomic.Pointer[kopf.Shift] // from the camera's thread, until the windows have it
	wake  windows.Handle             // the thread of the windows waits for this too
	drawn int
	film  string // for tests
}

// followHead starts and stops the camera as the pilot wants it.
func (o *overlay) followHead() {
	h := &o.head
	mode := o.opt.mode("head")
	if mode != h.mode {
		if h.stop != nil {
			close(h.stop)
			h.stop, h.track = nil, nil
		}
		if h.mode = mode; mode == 0 {
			h.new.Store(nil)
			if o.shift != (kopf.Shift{}) {
				o.shift = kopf.Shift{}
				o.look(false)
			}
			return
		}
		t, stop := &kopf.Tracker{}, make(chan struct{})
		h.track, h.stop = t, stop
		last := kopf.Shift{}
		take := func(p kopf.Pose) {
			if s := t.Take(p, time.Now()); s != last {
				select {
				case <-stop:
					return
				default:
				}
				last = s
				h.new.Store(&s)
				windows.SetEvent(h.wake)
			}
		}
		o.opt.Head = mode
		log.Printf("Kopfbewegung: Weg %d", mode)
		if mode == 1 {
			go t.Listen(stop, take)
		} else {
			go t.Watch("", h.film, stop, func(_ kopf.Picture, p kopf.Pose) { take(p) })
		}
	}
	if h.track != nil {
		h.track.SetStrength(o.opt.level("head") / 100)
	}
}

// headMoved draws the frames from where the head is now. What moves on the glass gets its share of time at once, so it need
// not be drawn on its own.
func (o *overlay) headMoved(passed time.Duration) bool {
	s := o.head.new.Swap(nil)
	if s == nil || o.head.mode == 0 || *s == o.shift {
		return false
	}
	if o.shift = *s; !o.visible {
		o.stale = true // show draws them when they come back
		return false
	}
	began := time.Now()
	for _, l := range o.layers {
		if l.off || !o.opt.onAt(l.place, "head") {
			continue
		}
		p := o.planeAt(l.place)
		l.pic.follow(p, taller(o.viewOf(l.place), l), o.fx.inside[p])
		l.pic.move(min(passed.Seconds(), .2)) // all of it is drawn below
		l.flashOf = -1
		l.redraw()
	}
	if o.head.drawn++; o.head.drawn == 20 { // the first ones are slow
		log.Printf("Kopfbewegung: ein Bild in %v", time.Since(began))
	}
	o.rough, o.gentle = time.Now(), true
	return true
}

// viewOf is the point of view for a window with everything that moves it. The landscape is so far away that it stays.
func (o *overlay) viewOf(place string) cockpit.View {
	p := o.planeAt(place)
	v := o.opt.look(p, place, shape(o.shown, o.opt.Desk), o.height)
	if !o.opt.onAt(place, "head") {
		return v
	}
	return moved(v, o.opt.ahead(p), o.shift)
}

// headNote says in a few words how it goes.
func (o *overlay) headNote() string {
	t := o.head.track
	if t == nil {
		return ""
	}
	switch s := t.State(); {
	case s.Fault != "":
		return s.Fault
	case s.Camera == "":
		return "Die Kamera startet."
	case !s.Face:
		return "Kamera " + strings.TrimSpace(s.Camera) + ": kein Gesicht zu sehen."
	case !s.Set:
		return "Schau geradeaus auf den mittleren Monitor."
	default:
		return "Dein Kopf wird erkannt."
	}
}

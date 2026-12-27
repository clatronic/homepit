package main

// The effects of the package effekte on the windows. What changes often costs the simulator nothing: a flash only moves
// a second window into place for a moment, and shaking only moves the windows. Neither draws or uploads a picture.

import (
	"log"
	"math"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"cockpitfenster/cockpit"
	"cockpitfenster/effekte"
)

type effects struct {
	ice      map[string]*effekte.Ice // on each window
	shake    effekte.Shake
	bolt     effekte.Lightning
	inside   map[*cockpit.Plane]*cockpit.Mesh // the cockpits in the light of their instruments
	daylight float64
	up       float64 // where the shaking has moved the windows, as a share of their height
	light    float64 // of lightning now
	flash    float64 // that is shown now
	begin    time.Time
	stepped  time.Time
	seen     time.Time
	next     time.Duration // until something has to happen
}

// room is how many pixels a window needs above and below its monitor, so that no gap opens when it shakes. There is none
// where another monitor would show it.
func room(d display, all []display) int {
	m := int(math.Ceil(float64(d.H) * effekte.MostShake))
	for _, o := range all {
		if o != d && o.X < d.X+d.W && d.X < o.X+o.W && o.Y < d.Y+d.H+m && d.Y-m < o.Y+o.H {
			return 0
		}
	}
	return m
}

// taller makes the picture higher by that room, without changing what the monitor itself shows.
func taller(v cockpit.View, l *layer) cockpit.View {
	k := float64(l.at.H+2*l.room) / float64(l.at.H)
	v.Height = 360 / math.Pi * math.Atan(math.Tan(v.Height*math.Pi/360)*k)
	return v
}

// dress brings the glass and the light inside to a new point of view. It is only worth it for a fine picture.
func (o *overlay) dress(l *layer) {
	p := l.pic
	p.glass.View(p.view, p.raw)
	if p.inside = nil; o.opt.onAt(l.place, "glow") {
		m := o.fx.inside[p.plane]
		if m == nil {
			keep := map[*cockpit.Plane]*cockpit.Mesh{} // only of the frames that show
			for _, l := range o.layers {
				if m := o.fx.inside[l.pic.plane]; m != nil {
					keep[l.pic.plane] = m
				}
			}
			m = effekte.Inside(p.plane.Model())
			keep[p.plane] = m
			o.fx.inside = keep
		}
		p.inside = m.Frame(p.view, p.w, p.h, true)
		p.setLight(p.light)
	}
	l.flashOf = -1
}

func (o *overlay) glow(place string) tone {
	if !o.opt.onAt(place, "glow") {
		return tone{}
	}
	return tone(effekte.Glow(o.sim.Fx, o.daylightAt(place)))
}

// tidy says what is on the glass now. The glass paints itself when that has changed.
func (o *overlay) tidy() {
	s := o.sim.Fx
	for _, l := range o.layers {
		dark, g := math.Pow(1-min(o.daylightAt(l.place), 1), 2), o.glow(l.place)
		if l.pic.glow.off(g) && l.pic.inside != nil {
			l.pic.glow = g
			l.pic.setLight(l.pic.light)
			l.redraw()
		}
		look := effekte.Look{Ice: o.iceAt(l.place), Sky: l.pic.light.sky, Ground: l.pic.light.ground, Glow: g}
		if o.opt.onAt(l.place, "dirt") {
			look.Dirt = o.opt.levelAt(l.place, "dirt") / 100
		}
		if o.opt.onAt(l.place, "mirror") {
			look.Mirror = s.Screens * dark * o.opt.levelAt(l.place, "mirror") / 100
		}
		l.pic.glass.Set(look)
	}
}

// off tells whether the eye would notice the difference.
func (t tone) off(u tone) bool {
	d := 0.
	for i := range t {
		d = max(d, math.Abs(t[i]-u[i]))
	}
	return d > .015
}

// live lets time pass for the effects.
func (o *overlay) live() {
	f, s := &o.fx, o.sim.Fx
	now := time.Now()
	if f.begin.IsZero() {
		f.begin, f.stepped = now, now
	}
	dt := now.Sub(f.stepped).Seconds()
	f.stepped = now
	for _, place := range allPlaces {
		if f.ice == nil {
			f.ice = map[string]*effekte.Ice{}
		}
		if f.ice[place] == nil {
			f.ice[place] = &effekte.Ice{}
		}
		f.ice[place].Step(s, map[int]int{0: effekte.Off, 1: effekte.Auto, 2: effekte.On}[o.opt.modeAt(place, "ice")], min(dt, 1))
	}
	o.tidy()
	f.next = 250 * time.Millisecond
	if !o.visible {
		o.blink(0)
		return
	}
	if s := o.latest(); o.somewhere("shake") && s.On {
		o.move(f.shake.Step(s, true, dt))
		f.next = 33 * time.Millisecond
	} else {
		f.shake = effekte.Shake{}
		o.move(0)
	}
	if !o.somewhere("flash") {
		f.light, f.bolt = 0, effekte.Lightning{}
		o.blink(0)
		return
	}
	strobe, wait := effekte.Strobe(s, f.daylight, now.Sub(f.begin))
	f.next = min(f.next, wait)
	if m := o.middle(); m != nil && m.aside { // the menu or another program would look like lightning
		f.light, f.bolt = 0, effekte.Lightning{}
	} else if effekte.Worth(s, f.daylight) {
		if past := now.Sub(f.seen); past >= 90*time.Millisecond && strobe == 0 {
			f.seen = now
			if bright, ok := o.eye.glance(o.middle()); ok {
				f.light = f.bolt.See(bright, min(past.Seconds(), .5))
			}
		}
		f.next = min(f.next, 50*time.Millisecond)
	} else {
		f.light, f.bolt = 0, effekte.Lightning{}
	}
	o.blink(max(strobe, f.light))
}

// somewhere tells whether at least one window has the effect.
func (o *overlay) somewhere(key string) bool {
	for _, l := range o.layers {
		if !l.off && o.opt.onAt(l.place, key) {
			return true
		}
	}
	return false
}

func (o *overlay) iceAt(place string) effekte.Ice {
	if i := o.fx.ice[place]; i != nil {
		return *i
	}
	return effekte.Ice{}
}

// daylightAt is the daylight for a window, which the pilot may have fixed.
func (o *overlay) daylightAt(place string) float64 {
	if m := o.opt.modeAt(place, "light"); m > 1 {
		return []float64{1, .3, 0}[m-2]
	}
	return o.fx.daylight
}

func (o *overlay) middle() *layer {
	for _, l := range o.layers {
		if l.place == "mitte" {
			return l
		}
	}
	if len(o.layers) > 0 {
		return o.layers[0]
	}
	return nil
}

// move shifts the windows up by a share of the height of the monitor.
func (o *overlay) move(up float64) {
	if up == o.fx.up {
		return
	}
	o.fx.up = up
	const noSize, noOrder, noActivate, noCopy = 1, 4, 0x10, 0x100
	for _, l := range o.layers {
		y := 0
		if o.opt.onAt(l.place, "shake") {
			y = -int(math.Round(up * o.opt.levelAt(l.place, "shake") / 100 * float64(l.at.H)))
		}
		if y = min(max(y, -l.room), l.room); y == l.down {
			continue
		}
		l.down = y
		setWindowPos.Call(l.hwnd, 0, uintptr(int32(l.at.X)), uintptr(int32(l.top())), 0, 0, noSize|noOrder|noActivate|noCopy)
		if l.flash.here {
			l.placeFlash(true)
		}
	}
}

// blink shows the flash as bright as that. The picture is only sent when it or its brightness is new, and the strobes are
// always equally bright.
func (o *overlay) blink(level float64) {
	level = math.Round(min(level, 1)*8) / 8
	if level == o.fx.flash {
		return
	}
	o.fx.flash = level
	for _, l := range o.layers {
		if level == 0 || l.aside || l.off || !o.opt.onAt(l.place, "flash") {
			l.placeFlash(false)
			continue
		}
		if l.flash.hwnd == 0 && !l.openFlash() {
			continue
		}
		now, alpha := l.pic.glass.Version(), byte(level*255)
		if l.flashOf != now {
			l.pic.glass.Flash(l.pic.raw, l.flash.px)
		}
		if l.flashOf != now || alpha != l.flash.alpha {
			l.flashOf, l.flash.alpha = now, alpha
			l.sendFlash()
		}
		l.placeFlash(true)
		showWindow.Call(l.flash.hwnd, 8) // it does nothing once it shows
		if o.fixed != nil {              // Wine forgets the picture of a window that nobody could see
			l.sendFlash()
		}
	}
}

const away = 30000 // pixels below, no monitor is there

// flash is the second window of a layer.
type flash struct {
	hwnd, dc, bmp uintptr
	px            []byte
	alpha         byte // as it was sent
	here          bool // over the monitor, not away
}

func (l *layer) openFlash() bool {
	f := &l.flash
	if f.dc, f.bmp, f.px = bitmap(l.pic.w, l.pic.h); f.px == nil {
		return false
	}
	var err error
	title, _ := windows.UTF16PtrFromString("Cockpitfenster Blitz " + l.place)
	if f.hwnd, _, err = createWindow.Call(exTopmost|exTransparent|exTool|exLayered|exNoActivate, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
		popup, uintptr(int32(l.at.X)), away, uintptr(l.pic.w), uintptr(l.pic.h), 0, 0, 0, 0); f.hwnd == 0 {
		log.Printf("Blitz %s: %v", l.place, err)
		f.close()
		return false
	}
	l.flashOf = -1
	return true
}

func (f *flash) close() {
	if f.hwnd != 0 {
		destroyWindow.Call(f.hwnd)
	}
	if f.dc != 0 {
		deleteDC.Call(f.dc)
	}
	if f.bmp != 0 {
		deleteObject.Call(f.bmp)
	}
	*f = flash{}
}

// placeFlash brings the window over the monitor, or far away from all of them. Hiding it would be the usual way, but then its
// picture might have to be sent again each time.
func (l *layer) placeFlash(here bool) {
	if l.flash.hwnd == 0 {
		return
	}
	y := away
	if here {
		y = l.top()
	}
	const noSize, noActivate = 1, 0x10
	setWindowPos.Call(l.flash.hwnd, ^uintptr(0), uintptr(int32(l.at.X)), uintptr(int32(y)), 0, 0, noSize|noActivate)
	l.flash.here = here
}

func (l *layer) sendFlash() {
	y := away
	if l.flash.here {
		y = l.top()
	}
	at, extent, zero := point{int32(l.at.X), int32(y)}, point{int32(l.pic.w), int32(l.pic.h)}, point{}
	blend := [4]byte{0, 0, l.flash.alpha, 1}
	info := layeredInfo{dst: &at, extent: &extent, hdcSrc: l.flash.dc, src: &zero, blend: &blend, flags: 2}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := updateLayered.Call(l.flash.hwnd, uintptr(unsafe.Pointer(&info))); ok == 0 {
		log.Printf("Blitz %s: %v", l.place, err)
	}
}

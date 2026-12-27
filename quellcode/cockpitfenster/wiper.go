package main

// The wipers of the front windows, and what else can lie on the glass.

import (
	"image"
	"math"

	"cockpitfenster/cockpit"
)

// A film is something on the glass: ice, dirt, a reflection. It lies below the drops and the frame.
type film interface {
	Move(dt float64) []image.Rectangle                    // lets time pass and says what has to be drawn again
	Paint(out []byte, area image.Rectangle)               // over what is there: blue, green, red, alpha, multiplied by alpha
	Wipe(in func(x, y float64) bool, box image.Rectangle) // the rubber of a wiper has just gone over this
}

type wiper struct {
	w     *cockpit.Wiper
	turn  float64 // 0 to 1 is there and back
	part  image.Rectangle
	pix   []byte
	near  float32
	drawn float64
}

// Seconds there and back, slow and fast. The A32NX has no wiper in its cockpit to copy, these are guessed from real ones.
var strokes = [3]float64{0, 1.5, .92}

func (w *wiper) at() float64 { return .5 - .5*math.Cos(2*math.Pi*w.turn) }

func (p *picture) side(w *wiper) int {
	if w.w.Left {
		return p.running[0]
	}
	return p.running[1]
}

// findWipers gets those of the aircraft that this window can show.
func (p *picture) findWipers() {
	old := p.wipers
	p.wipers, p.reach = nil, image.Rectangle{}
	if p.plane.Wipers == nil {
		return
	}
	eye := p.plane.Model().Eye
	for i, one := range p.plane.Wipers() {
		w := &wiper{w: one}
		for k := range 11 {
			part, _ := one.Box(eye, p.view, float64(k)/10, p.w, p.h)
			p.reach = p.reach.Union(part)
		}
		if i < len(old) && old[i].w == one {
			w.turn = old[i].turn
		}
		p.wipers = append(p.wipers, w)
		p.draw(w)
	}
	p.reach = p.reach.Inset(-3).Intersect(p.all())
}

func (p *picture) draw(w *wiper) {
	w.drawn = w.turn
	w.part, w.pix, w.near = w.w.Draw(p.plane.Model().Eye, p.view, w.at(), p.w, p.h)
}

// wiping tells whether one is moving.
func (p *picture) wiping() bool {
	for _, w := range p.wipers {
		if s := p.side(w); s > 0 || s == 0 && w.turn > 0 {
			return true
		}
	}
	return false
}

// wipe moves the wipers and takes the drops away that they meet.
func (p *picture) wipe(dt float64, add func(image.Rectangle)) {
	eye := p.plane.Model().Eye
	for _, w := range p.wipers {
		s := p.side(w)
		if s < 0 || s == 0 && w.turn == 0 {
			continue
		}
		from := w.turn
		if w.turn += dt / strokes[max(s, 1)]; w.turn >= 1 {
			if w.turn -= 1; s == 0 { // it goes back to its place before it stops
				w.turn = 0
			}
		}
		to := w.turn
		if to < from {
			to++
		}
		// in small steps, the rubber moves on an arc
		n := int(math.Ceil((to - from) / .04))
		at := func(k int) float64 { return .5 - .5*math.Cos(2*math.Pi*(from+(to-from)*float64(k)/float64(n))) }
		a, okA := w.w.Rubber(eye, p.view, at(0), p.w, p.h)
		for k := 1; k <= n; k++ {
			b, okB := w.w.Rubber(eye, p.view, at(k), p.w, p.h)
			if okA && okB {
				p.sweep([4][2]float64{a[0], a[1], b[1], b[0]}, add)
			}
			a, okA = b, okB
		}
		old := w.part
		p.draw(w)
		add(old.Union(w.part))
	}
}

// sweep dries the glass between two places of the rubber.
func (p *picture) sweep(q [4][2]float64, add func(image.Rectangle)) {
	x0, y0, x1, y1 := q[0][0], q[0][1], q[0][0], q[0][1]
	for _, c := range q {
		x0, y0, x1, y1 = min(x0, c[0]), min(y0, c[1]), max(x1, c[0]), max(y1, c[1])
	}
	box := image.Rect(int(x0)-1, int(y0)-1, int(x1)+2, int(y1)+2)
	if !box.Overlaps(p.all()) {
		return
	}
	in := func(x, y float64) bool {
		if x < x0 || x > x1 || y < y0 || y > y1 {
			return false
		}
		plus, minus := false, false
		for i := range q {
			a, b := q[i], q[(i+1)%4]
			side := (b[0]-a[0])*(y-a[1]) - (b[1]-a[1])*(x-a[0])
			plus, minus = plus || side > 0, minus || side < 0
		}
		return !(plus && minus)
	}
	for _, d := range p.drops {
		if d.wait <= 0 && in(d.x, d.y) {
			add(d.box())
			x, y := d.x, d.y
			*d = *p.newDrop()
			d.x, d.y = x+(p.rng.Float64()-.5)*.03*float64(p.h), y+(p.rng.Float64()-.5)*.03*float64(p.h)
			d.wait = .15 + p.rng.ExpFloat64()*2.2/max(p.rain, .2)
		}
	}
	for _, f := range p.films {
		f.Wipe(in, box)
	}
}

// paintWipers draws the parts of the wipers that lie behind the frame, or those before it.
func (p *picture) paintWipers(area image.Rectangle, front bool) {
	for _, w := range p.wipers {
		if p.side(w) < 0 {
			continue
		}
		part := w.part.Intersect(area)
		for y := part.Min.Y; y < part.Max.Y; y++ {
			for x := part.Min.X; x < part.Max.X; x++ {
				s := w.pix[((y-w.part.Min.Y)*w.part.Dx()+x-w.part.Min.X)*4:][:4]
				a := uint32(s[3])
				if a == 0 || front != (p.deep[(y-p.reach.Min.Y)*p.reach.Dx()+x-p.reach.Min.X] < w.near) {
					continue
				}
				o := p.out[(y*p.w+x)*4:][:4]
				for c := range 3 {
					o[c] = byte(min(uint32(p.by[c][s[c]]), a) + uint32(o[c])*(255-a)/255)
				}
				o[3] = byte(a + uint32(o[3])*(255-a)/255)
			}
		}
	}
}

package main

// The picture of one window: the frame from the aircraft's model, and the rain on the glass behind it. All pixels are
// blue, green, red, alpha with the colour already multiplied by alpha, the way Windows wants them.

import (
	"image"
	"math"
	"math/rand/v2"

	"cockpitfenster/cockpit"
	"cockpitfenster/effekte"
)

// lights are what the pilot can choose instead of the light outside.
var lights = []struct {
	Name string
	light
}{
	{"Tag", light{frame: tone{1, 1, 1}, sky: tone{1, .97, .92}, ground: tone{.13, .12, .11}}},
	{"Dämmerung", light{frame: tone{.42, .42, .42}, sky: tone{.5, .48, .46}, ground: tone{.06, .06, .06}}},
	{"Nacht", light{frame: tone{.1, .1, .1}, sky: tone{.16, .155, .15}, ground: tone{.02, .02, .02}}},
}

type picture struct {
	w, h    int
	raw     []byte // the frame as it was drawn
	frame   []byte // and in the present light
	out     []byte // what is on the screen, memory of Windows
	light   light
	flow    float64 // how hard the air blows over the glass, 0 to 1
	drops   []*drop
	rain    float64
	films   []film         // what else is on the glass, below the frame
	glass   *effekte.Glass // one of the films
	inside  []byte         // the frame in the light of the instruments, nil if there is none
	glow    tone           // how bright that is
	view    cockpit.View
	plane   *cockpit.Plane
	wipers  []*wiper
	wind    [2]float64      // where the air of the flight blows on this window
	reach   image.Rectangle // where a wiper can be
	deep    []float32       // there, one through the distance of the frame
	running [2]int          // left and right: -1 none, 0 at rest, 1 slow, 2 fast
	canvas  [2]cockpit.Canvas
	slide   [2]float64   // how far what is on the glass has moved with the head, in pixels
	by      [3][256]byte // what the light makes of a colour
	rng     *rand.Rand
}

type drop struct {
	x, y, r float64
	bend    [2]float64 // how far it is from round
	speed   float64    // pixels a second, 0 while it sticks
	dir     [2]float64 // where it runs to
	long    float64    // how far the air has drawn it out, 1 is round
	age     float64
	wait    float64 // seconds until it falls, after a wiper has taken the last one
}

func newPicture(place string, w, h int, out []byte) *picture {
	wind := map[string][2]float64{"links": {-.97, -.24}, "mitte": {-.3, -.95}, "rechts": {.4, -.92}, "links2": {-.99, -.1}, "rechts2": {.95, -.3}}[place]
	g := effekte.NewGlass(place, w, h)
	return &picture{glass: g, films: []film{g}, wind: wind, w: w, h: h, raw: make([]byte, w*h*4), frame: make([]byte, w*h*4), out: out, rng: rand.New(rand.NewPCG(uint64(w), uint64(len(place))))}
}

// look draws the frame from another point of view.
func (p *picture) look(plane *cockpit.Plane, v cockpit.View, smooth bool) {
	p.plane, p.view = plane, v
	p.findWipers()
	p.raw, p.deep = plane.Model().Deep(v, p.w, p.h, p.reach, smooth)
	p.setLight(p.light)
}

// slip takes along what is on the glass when the point of view moves a little.
func (p *picture) slip(plane *cockpit.Plane, v cockpit.View) {
	if p.plane != plane || p.view.Turn != v.Turn || p.view.Height != v.Height {
		return
	}
	dx, dy := plane.Slide(p.view, v, p.h)
	if dx == 0 && dy == 0 {
		return
	}
	p.slide[0], p.slide[1] = p.slide[0]+dx, p.slide[1]+dy
	round := func(v, d, size float64) float64 { // who leaves on one side comes in on the other
		if v += d; v < 0 && d < 0 {
			v += size
		} else if v > size && d > 0 {
			v -= size
		}
		return v
	}
	for _, d := range p.drops {
		d.x, d.y = round(d.x, dx, float64(p.w)), round(d.y, dy, float64(p.h))
	}
	p.glass.Shift(int(math.Round(p.slide[0])), int(math.Round(p.slide[1])))
}

// follow draws the frame quickly from a point of view that has only moved a little. inside is the cockpit in the light of its
// instruments, if that is wanted.
func (p *picture) follow(plane *cockpit.Plane, v cockpit.View, inside *cockpit.Mesh) {
	p.slip(plane, v)
	p.plane, p.view = plane, v
	p.findWipers()
	p.raw, p.deep = plane.Model().DeepOn(&p.canvas[0], v, p.w, p.h, p.reach, false)
	if p.inside != nil && inside != nil && p.glow != (tone{}) {
		p.inside, _ = inside.DeepOn(&p.canvas[1], v, p.w, p.h, image.Rectangle{}, false)
	} else {
		p.inside = nil // the fine picture brings it back
	}
	p.setLight(p.light)
}

func (p *picture) all() image.Rectangle { return image.Rect(0, 0, p.w, p.h) }

func (p *picture) setLight(l light) {
	p.light = l
	by := &p.by
	for c := range by {
		for v := range by[c] {
			by[c][v] = byte(min(float64(v)*l.frame[c]+.5, 255))
		}
	}
	if p.inside != nil && p.glow != (tone{}) {
		p.setBoth(by)
		return
	}
	cockpit.Bands(p.h, func(y0, y1 int) {
		raw, frame := p.raw[y0*p.w*4:y1*p.w*4], p.frame[y0*p.w*4:y1*p.w*4]
		for i := 0; i+3 < len(raw) && i+3 < len(frame); i += 4 {
			a := raw[i+3] // no colour may exceed it, they are multiplied by it
			if a == 0 {
				frame[i], frame[i+1], frame[i+2], frame[i+3] = 0, 0, 0, 0
				continue
			}
			frame[i], frame[i+1], frame[i+2], frame[i+3] = min(by[0][raw[i]], a), min(by[1][raw[i+1]], a), min(by[2][raw[i+2]], a), a
		}
	})
}

// setBoth adds the light of the instruments to that from outside.
func (p *picture) setBoth(by *[3][256]byte) {
	var in [3][256]byte
	for c := range in {
		for v := range in[c] {
			in[c][v] = byte(min(float64(v)*p.glow[c]+.5, 255))
		}
	}
	cockpit.Bands(p.h, func(y0, y1 int) {
		for i := y0 * p.w * 4; i < y1*p.w*4; i += 4 {
			a := p.raw[i+3]
			if p.frame[i+3] = a; a == 0 {
				p.frame[i], p.frame[i+1], p.frame[i+2] = 0, 0, 0
				continue
			}
			for c := range 3 {
				p.frame[i+c] = byte(min(uint(by[c][p.raw[i+c]])+uint(in[c][p.inside[i+c]]), uint(a)))
			}
		}
	})
}

// setRain covers the glass with drops, or dries it. 1 is a good shower.
func (p *picture) setRain(strength float64) {
	p.rain = strength
	n := int(float64(p.w*p.h) / 3800 * strength)
	for len(p.drops) < n {
		p.drops = append(p.drops, p.newDrop())
	}
	clear(p.drops[n:])
	p.drops = p.drops[:n]
}

func (p *picture) newDrop() *drop {
	// Many small ones and a few large ones.
	r := (.0016 + .0075*math.Pow(p.rng.Float64(), 5)) * float64(p.h) * (1 - .3*p.flow)
	return &drop{long: 1, bend: [2]float64{p.rng.Float64()*.36 - .18, p.rng.Float64()*.2 - .1}, x: p.rng.Float64() * float64(p.w), y: p.rng.Float64() * float64(p.h), r: r}
}

func (d *drop) box() image.Rectangle {
	r := int(d.r*1.8*max(d.long, 1)) + 2
	return image.Rect(int(d.x)-r, int(d.y)-r, int(d.x)+r+1, int(d.y)+r+1)
}

// move lets time pass for the rain and returns what has to be drawn again.
func (p *picture) move(dt float64) (dirty []image.Rectangle) {
	add := func(r image.Rectangle) {
		if r = r.Intersect(p.all()); !r.Empty() {
			dirty = append(dirty, r)
		}
	}
	for _, f := range p.films {
		for _, r := range f.Move(dt) {
			add(r)
		}
	}
	p.wipe(dt, add)
	if len(p.drops) == 0 {
		return dirty
	}
	running := 0
	for _, d := range p.drops {
		if d.wait > 0 {
			if d.wait -= dt; d.wait <= 0 {
				add(d.box())
			}
			continue
		}
		if d.speed == 0 {
			continue
		}
		running++
		was := d.box()
		d.age += dt
		// In flight the air drives the drops up the glass.
		vx, vy := 2.6*p.flow*p.wind[0], 1-p.flow+2.6*p.flow*p.wind[1]
		l := max(math.Hypot(vx, vy), .05)
		d.dir = [2]float64{vx / l, vy / l}
		wag := math.Sin(d.age*3+d.r*9) * .1 * (1 - .6*p.flow)
		d.x += (d.dir[0] - wag*d.dir[1]) * d.speed * l * dt
		d.y += (d.dir[1] + wag*d.dir[0]) * d.speed * l * dt
		d.speed = min(d.speed*(1+(.8+3*p.flow)*dt), float64(p.h)*(.35+.3*p.flow))
		d.long = 1.3 + 5*p.flow*min(d.speed/float64(p.h)/.5, 1)
		if out := d.r * 2 * d.long; d.y-out > float64(p.h) || d.y+out < 0 || d.x-out > float64(p.w) || d.x+out < 0 { // it has left, another one falls on the glass
			*d = *p.newDrop()
		}
		add(was)
		add(d.box())
	}
	for range 6 { // new drops fall all the time, the old one there has dried
		d := p.drops[p.rng.IntN(len(p.drops))]
		if d.wait <= 0 && d.speed == 0 && d.r < .004*float64(p.h) {
			add(d.box())
			*d = *p.newDrop()
			add(d.box())
		}
	}
	for range 1 + int(6*p.flow) { // the faster the flight, the smaller the drops that the air takes along
		if d := p.drops[p.rng.IntN(len(p.drops))]; running < 12+int(.3*p.flow*float64(len(p.drops))) && d.wait <= 0 && d.speed == 0 && d.r > (.0035-.0022*p.flow)*float64(p.h) {
			d.speed = float64(p.h) * (.05 + .1*p.flow)
			running++
			add(d.box())
		}
	}
	return dirty
}

// paint draws one part of the picture anew.
func (p *picture) paint(area image.Rectangle) {
	area = area.Intersect(p.all())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		clear(p.out[(y*p.w+area.Min.X)*4 : (y*p.w+area.Max.X)*4])
	}
	for _, f := range p.films {
		if area.Dx()*area.Dy() < 100000 {
			f.Paint(p.out, area)
			continue
		}
		cockpit.Bands(area.Dy(), func(y0, y1 int) {
			f.Paint(p.out, image.Rect(area.Min.X, area.Min.Y+y0, area.Max.X, area.Min.Y+y1))
		})
	}
	for _, d := range p.drops {
		if b := d.box().Intersect(area); d.wait <= 0 && !b.Empty() {
			p.paintDrop(d, b)
		}
	}
	p.paintWipers(area, false) // behind a post
	lay := func(y int) {
		for i, end := (y*p.w+area.Min.X)*4, (y*p.w+area.Max.X)*4; i < end; i += 4 {
			switch a := uint32(p.frame[i+3]); a {
			case 0:
			case 255:
				copy(p.out[i:i+4], p.frame[i:i+4])
			default:
				for c := range 4 {
					p.out[i+c] = byte(uint32(p.frame[i+c]) + uint32(p.out[i+c])*(255-a)/255)
				}
			}
		}
	}
	if area.Dx()*area.Dy() < 100000 {
		for y := area.Min.Y; y < area.Max.Y; y++ {
			lay(y)
		}
	} else {
		cockpit.Bands(area.Dy(), func(y0, y1 int) {
			for y := y0; y < y1; y++ {
				lay(area.Min.Y + y)
			}
		})
	}
	p.paintWipers(area, true) // before the nose
}

// paintDrop draws a drop as a small lens: it turns the world upside down, so it has the colour of the ground above and
// that of the sky below.
func (p *picture) paintDrop(d *drop, area image.Rectangle) {
	long, dir, thin := 1., [2]float64{0, 1}, 1.
	if d.speed > 0 {
		long, dir = max(d.long, 1), d.dir
		thin = 1 / math.Sqrt(math.Sqrt(long)) // the water stays about the same
	}
	if dir == [2]float64{} {
		dir[1] = 1
	}
	sky, ground := p.light.sky, p.light.ground
	for y := area.Min.Y; y < area.Max.Y; y++ {
		dy := float64(y) + .5 - d.y
		for x := area.Min.X; x < area.Max.X; x++ {
			i := (y*p.w + x) * 4
			if p.frame[i+3] == 255 {
				continue
			}
			dx := float64(x) + .5 - d.x
			v, u := (dx*dir[0]+dy*dir[1])/(d.r*long), (dx*dir[1]-dy*dir[0])/(d.r*thin)
			l := math.Sqrt(u*u + v*v)
			if l > 0 {
				l *= 1 + d.bend[0]*(u*u-v*v)/(l*l) + d.bend[1]*u*(3*v*v-u*u)/(l*l*l)
			}
			edge := min(max((1-l)*d.r*thin+.5, 0), 1)
			if edge == 0 {
				continue
			}
			rim := l * l * l
			// light from below, a dark crescent above, a small glint
			if long > 1.01 { // light and glint stay upright
				u, v = dx/(d.r*(1+(long-1)*math.Abs(dir[0]))), dy/(d.r*(1+(long-1)*math.Abs(dir[1])))
			}
			bright := min(max(.5+.55*v, 0), 1)
			glint := max(0, 1-math.Hypot(u+.34, v+.4)*4.2)
			a := edge * min(.12+.42*rim+glint*.5, .85)
			for n := range 3 {
				c := min(ground[n]+(sky[n]-ground[n])*bright*bright+glint*sky[n], 1)
				p.out[i+n] = byte(min(255*a*c+float64(p.out[i+n])*(1-a), 255))
			}
			p.out[i+3] = byte(min(255*a+float64(p.out[i+3])*(1-a), 255))
		}
	}
}

// free tells whether nothing but what sticks to the glass covers a point, and that not too much.
func (p *picture) free(i int) bool {
	at := p.glass.At(i)
	return p.frame[i*4+3] == 0 && p.out[i*4+3] == at[3] && at[3] < 200
}

// behind takes away what sticks to the glass from a colour on the screen.
func (p *picture) behind(v byte, x, y, c int) float64 {
	at := p.glass.At(y*p.w + x)
	return min(max(float64(v)-float64(at[c]), 0)/(255-float64(at[3])), 1)
}

// outside averages a small copy of the screen where nothing of ours covers it.
func (p *picture) outside(px []byte, w, h int) (s scene, ok bool) {
	var sum [2]tone
	var n [2]float64
	for y := range h {
		for x := range w {
			// Which point Windows took is not certain to the pixel, so the glass has to be free all around.
			cx, cy, free := (2*x+1)*p.w/(2*w), (2*y+1)*p.h/(2*h), true
			for _, d := range [][2]int{{0, 0}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
				px, py := cx+d[0]*p.w/(2*w), cy+d[1]*p.h/(2*h)
				if px < 0 || py < 0 || px >= p.w || py >= p.h || !p.free(py*p.w+px) {
					free = false
				}
			}
			if !free {
				continue
			}
			half := 0
			if 2*y >= h {
				half = 1
			}
			for c := range 3 {
				sum[half][c] += p.behind(px[(y*w+x)*4+c], cx, cy, c)
			}
			n[half]++
		}
	}
	if n[0] < 8 || n[1] < 8 {
		return s, false
	}
	for c := range 3 {
		s.sky[c], s.ground[c] = sum[0][c]/n[0], sum[1][c]/n[1]
	}
	return s, true
}

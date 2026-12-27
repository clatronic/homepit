package effekte

import (
	"image"
	"math"
	"runtime"
	"sync"

	"cockpitfenster/cockpit"
)

// A Glass is all that sticks to one pane: dirt, mist, ice, and the reflection of the instruments. It is mixed once, when
// something has changed, and only copied after that. All its methods belong to one thread.
type Glass struct {
	w, h   int
	place  string
	is     *pattern
	next   chan *pattern
	mix    []byte // blue green red alpha, multiplied by alpha; a reflection has colour and hardly any alpha, so it adds light
	show   Look
	drawn  Look
	dx, dy int // see Shift
	empty  bool
	dirty  bool // to be painted
	old    bool // to be mixed
	count  int  // how often it was
}

// Look is what can be seen on the glass.
type Look struct {
	Ice         Ice
	Dirt        float64 // 1 is usual
	Mirror      float64 // brightness of the instruments in the glass
	Sky, Ground Color   // the light outside, as for the drops
	Glow        Color   // the light inside
}

func NewGlass(place string, w, h int) *Glass {
	return &Glass{w: w, h: h, place: place, next: make(chan *pattern, 1), empty: true}
}

// View says from where the pane is seen, and which part of the picture the frame covers. frame is the picture of the frame,
// w × h × 4 bytes, and must not change afterwards. The new pattern follows a moment later, it is made aside.
func (g *Glass) View(v cockpit.View, frame []byte) {
	next, w, h, place, dx, dy := g.next, g.w, g.h, g.place, g.dx, g.dy
	go func() {
		p := newPattern(place, v, frame, w, h)
		p.dx, p.dy = dx, dy
		for {
			select {
			case next <- p:
				return
			default: // the older one is no longer wanted
				select {
				case <-next:
				default:
				}
			}
		}
	}()
}

// off is the way since the pattern was made.
func (g *Glass) off() (dx, dy int) { return g.dx - g.is.dx, g.dy - g.is.dy }

// Shift says how many pixels the glass has moved since the beginning, for a head that moves a little. That is cheap; for a larger way View has to
// draw it anew.
func (g *Glass) Shift(dx, dy int) {
	if dx != g.dx || dy != g.dy {
		g.dx, g.dy = dx, dy
		g.dirty = g.dirty || !g.empty
	}
}

// Version grows with each change of what is on the glass.
func (g *Glass) Version() int { return g.count }

// Pending tells whether the pattern for the first View is still being made. Only tests wait for it.
func (g *Glass) Pending() bool { return g.is == nil && len(g.next) == 0 }

// Set says what is to be seen. It costs nothing until the eye would notice the difference.
func (g *Glass) Set(l Look) { g.show = l }

func (g *Glass) all() image.Rectangle { return image.Rect(0, 0, g.w, g.h) }

// Move returns what has to be painted anew.
func (g *Glass) Move(float64) []image.Rectangle {
	select {
	case g.is = <-g.next:
		g.dirty, g.old = true, true
	default:
	}
	g.old = g.old || g.is != nil && g.show.far(g.drawn)
	if g.is == nil || !g.dirty && !g.old {
		return nil
	}
	was := g.empty
	if g.old {
		g.count++
		g.draw()
	}
	g.dirty, g.old = false, false
	if was && g.empty {
		return nil
	}
	return []image.Rectangle{g.all()}
}

func (l Look) bare() bool {
	return l.Ice.Frost == 0 && l.Ice.Mist == 0 && l.Dirt == 0 && l.Mirror < .02
}

func (l Look) far(m Look) bool {
	if l.bare() != m.bare() || (l.Dirt == 0) != (m.Dirt == 0) {
		return true
	}
	if l.bare() {
		return false
	}
	gone := func(a, b float64) bool { return (a == 0) != (b == 0) }
	d := max(math.Abs(l.Ice.Frost-m.Ice.Frost)/.012, math.Abs(l.Ice.Mist-m.Ice.Mist)/.04, math.Abs(l.Mirror-m.Mirror)/.06, math.Abs(l.Dirt-m.Dirt)/.05)
	for c := range 3 {
		d = max(d, math.Abs(l.Sky[c]-m.Sky[c])/.04, math.Abs(l.Ground[c]-m.Ground[c])/.04, math.Abs(l.Glow[c]-m.Glow[c])/.05)
	}
	return d > 1 || gone(l.Ice.Frost, m.Ice.Frost) || gone(l.Ice.Mist, m.Ice.Mist)
}

func (g *Glass) draw() {
	l, p := g.show, g.is
	g.drawn = l
	if g.empty = l.bare(); g.empty {
		g.mix = nil
		return
	}
	if g.mix == nil {
		g.mix = make([]byte, g.w*g.h*4)
	}
	// What is white takes the light from outside, and at night a little of the light in the cockpit.
	var white, high, low Color
	for c := range 3 {
		white[c] = min(.62*l.Sky[c]+.30*l.Ground[c]+.10*l.Glow[c], 1)
		high[c] = min(.90*l.Sky[c]+.10*l.Glow[c], 1)
		low[c] = min(.45*l.Sky[c]+.55*l.Ground[c]+.10*l.Glow[c], 1)
	}
	// Ice is full of edges that gather the light, so it is brighter than what lies behind it, and nearly without colour.
	grey := .07*(l.Sky[0]+l.Ground[0])/2 + .72*(l.Sky[1]+l.Ground[1])/2 + .21*(l.Sky[2]+l.Ground[2])/2
	shine, shade := Color{}, Color{}
	for c := range 3 {
		shine[c] = min(1.24*(.55*l.Sky[c]+.45*grey+.05)*[3]float64{1.04, 1.01, .98}[c]+.12*l.Glow[c], 1)
		shade[c] = shine[c] * [3]float64{.82, .75, .70}[c]
	}
	// how much ice there is at a point that it reaches at level a, for each a
	var ice, thick [256]float64
	reach := l.Ice.Frost * 1.12
	for a := range ice {
		t := (reach - float64(a)/255) / .30
		ice[a] = part(t*3.2) * (.45 + .55*part(t))
		thick[a] = .40 + .42*part((reach-float64(a)/255-.30)/.55)
		if l.Ice.Frost == 0 {
			ice[a] = 0
		}
	}
	bands(g.h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			down := float64(y) / float64(g.h)
			var tint Color
			for c := range 3 {
				tint[c] = high[c] + (low[c]-high[c])*down
			}
			for x := range g.w {
				i := y*g.w + x
				o := g.mix[i*4 : i*4+4 : i*4+4]
				if p.covered[i] {
					o[0], o[1], o[2], o[3] = 0, 0, 0, 0
					continue
				}
				var col Color
				a := 0.
				over := func(c Color, k float64) {
					for n := range 3 {
						col[n] = c[n]*k + col[n]*(1-k)
					}
					a = k + a*(1-k)
				}
				if l.Dirt > 0 {
					if k := min(float64(p.haze[i])/255*l.Dirt, .9); k > 0 {
						over(tint, k)
					}
					if k := min(float64(p.spot[i])/255*math.Sqrt(l.Dirt), 1); k > 0 { // what is left of an insect
						s := &p.paint[p.kind[i]]
						over(Color{s[0] * white[0], s[1] * white[1], s[2] * white[2]}, k)
					}
				}
				if f := ice[p.frost[i]]; f > 0 {
					crystal := float64(p.crystal[i]) / 255
					// one sees through the thin ice between the needles
					light := 1 - .16*down
					var c Color
					for n := range 3 {
						c[n] = (shade[n] + (shine[n]-shade[n])*crystal) * light
					}
					k := thick[p.frost[i]]
					over(c, f*(k+(.98-k)*crystal))
				}
				if l.Ice.Mist > 0 {
					over(white, min(l.Ice.Mist*float64(p.mist[i])/255*1.05, .9))
				}
				for n := range 3 {
					o[n] = byte(min(255*col[n]+float64(p.mirror[i*3+n])*.15*l.Mirror, 255))
				}
				if o[3] = byte(255*a + .5); o[3] == 0 && o[0]|o[1]|o[2] != 0 {
					o[3] = 1 // or it might count as a hole in the window
				}
			}
		}
	})
}

// Paint lays the glass over what is there already.
func (g *Glass) Paint(out []byte, area image.Rectangle) {
	area = area.Intersect(g.all())
	if g.empty || g.mix == nil {
		return
	}
	dx, dy := g.off()
	var line []byte
	if dx != 0 {
		line = make([]byte, g.w*4)
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := g.mix[min(max(y-dy, 0), g.h-1)*g.w*4:][:g.w*4]
		if dx == 0 {
			row = row[area.Min.X*4 : area.Max.X*4]
		} else {
			moved := line[:area.Dx()*4]
			for x := range area.Dx() {
				copy(moved[x*4:x*4+4], row[min(max(x+area.Min.X-dx, 0), g.w-1)*4:])
			}
			row = moved
		}
		to, from := out[(y*g.w+area.Min.X)*4:(y*g.w+area.Max.X)*4], row
		for i := 0; i+3 < len(to) && i+3 < len(from); i += 4 {
			if from[i]|from[i+1]|from[i+2]|from[i+3] == 0 {
				continue
			}
			if to[i]|to[i+1]|to[i+2]|to[i+3] == 0 {
				copy(to[i:i+4], from[i:i+4])
				continue
			}
			k := 255 - uint32(from[i+3])
			for c := range 4 {
				to[i+c] = byte(min(uint32(from[i+c])+(uint32(to[i+c])*k+127)/255, 255))
			}
		}
	}
}

// At is what sticks to the glass at one pixel: blue, green, red, alpha.
func (g *Glass) At(i int) [4]byte {
	if g.mix == nil {
		return [4]byte{}
	}
	dx, dy := g.off()
	x, y := min(max(i%g.w-dx, 0), g.w-1), min(max(i/g.w-dy, 0), g.h-1)
	return [4]byte(g.mix[(y*g.w+x)*4:][:4])
}

// Wipe does nothing: a wiper takes neither ice nor what dried on the glass.
func (g *Glass) Wipe(func(x, y float64) bool, image.Rectangle) {}

// Flash is the picture that is shown for the moment of a flash above everything else: the frame and what is on the glass,
// lit from outside. It only adds light. frame is the frame in full daylight, out as large as that.
func (g *Glass) Flash(frame, out []byte) {
	bands(g.h, func(y0, y1 int) {
		for i := y0 * g.w * 4; i < y1*g.w*4; i += 4 {
			cover := 0.
			if g.mix != nil {
				cover = float64(g.mix[i+3]) * .55 * float64(255-frame[i+3]) / 255
			}
			out[i], out[i+1], out[i+2] = byte(min(float64(frame[i])*.80+cover, 255)), byte(min(float64(frame[i+1])*.74+cover*.95, 255)), byte(min(float64(frame[i+2])*.70+cover*.9, 255))
			if out[i+3] = 0; out[i]|out[i+1]|out[i+2] != 0 {
				out[i+3] = 6 // or it might count as a hole in the window
			}
		}
	})
}

func bands(h int, f func(y0, y1 int)) {
	n := max(runtime.NumCPU()/2, 1) // the simulator needs the others
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { f(h*i/n, h*(i+1)/n) })
	}
	wg.Wait()
}

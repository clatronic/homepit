package effekte

import (
	"math"
	"math/rand/v2"

	"cockpitfenster/cockpit"
)

// A pattern is what lies where on one pane, a byte for each pixel.
type pattern struct {
	dx, dy  int // the Shift for which it was made
	w, h    int
	covered []bool  // by the frame, so far from the glass that it never shows, not even when the head moves
	frost   []uint8 // at which level the ice gets there
	crystal []uint8 // how much of a needle there is
	mist    []uint8
	haze    []uint8 // dust
	spot    []uint8 // insects
	kind    []uint8 // and the paint of each
	paint   []Color
	mirror  []uint8 // three for each pixel
	seed    uint32
}

func newPattern(place string, v cockpit.View, frame []byte, w, h int) *pattern {
	n := w * h
	p := &pattern{w: w, h: h, covered: make([]bool, n), frost: make([]uint8, n), crystal: make([]uint8, n), mist: make([]uint8, n),
		haze: make([]uint8, n), spot: make([]uint8, n), kind: make([]uint8, n), mirror: make([]uint8, n*3), seed: uint32(len(place))*77 + uint32(place[0])}
	frames := func(x, y int) bool { return frame[(y*w+x)*4+3] == 255 }
	deep, _ := p.distance(func(x, y int) bool { return !frames(x, y) })
	bands(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range w {
				p.covered[y*w+x] = frames(x, y) && p.at(deep, float64(x), float64(y)) > Reach*float64(h)
			}
		}
	})
	r := rand.New(rand.NewPCG(uint64(p.seed), 9))
	far, most := p.distance(frames)
	p.ice(r, far, most)
	p.dust(r, far, most)
	p.insects(r)
	p.reflect(v)
	return p
}

const coarse = 4 // pixels for one of the distance

// Reach is how far Shift may move the glass before gaps show at the frame, as a share of the height.
const Reach = .12

// distance measures how far each point is from those that are in, in pixels, and the largest distance.
func (p *pattern) distance(in func(x, y int) bool) (far []float32, most float64) {
	w, h := (p.w+coarse-1)/coarse, (p.h+coarse-1)/coarse
	far = make([]float32, w*h)
	for y := range h {
		for x := range w {
			if !in(min(x*coarse+coarse/2, p.w-1), min(y*coarse+coarse/2, p.h-1)) {
				far[y*w+x] = 1e6
			}
		}
	}
	pass := func(x, y, dx, dy int, by float32) {
		if X, Y := x+dx, y+dy; X >= 0 && Y >= 0 && X < w && Y < h {
			far[y*w+x] = min(far[y*w+x], far[Y*w+X]+by)
		}
	}
	const one, two = coarse, coarse * 1.4142
	for y := range h {
		for x := range w {
			pass(x, y, -1, 0, one)
			pass(x, y, 0, -1, one)
			pass(x, y, -1, -1, two)
			pass(x, y, 1, -1, two)
		}
	}
	for y := h - 1; y >= 0; y-- {
		for x := w - 1; x >= 0; x-- {
			pass(x, y, 1, 0, one)
			pass(x, y, 0, 1, one)
			pass(x, y, 1, 1, two)
			pass(x, y, -1, 1, two)
		}
	}
	for i, d := range far {
		if d >= 1e6 { // there is no frame at all, so the pane ends where the monitor does
			x, y := i%w, i/w
			far[i] = float32(coarse * min(x, y, w-1-x, h-1-y))
		}
		most = max(most, float64(far[i]))
	}
	return far, max(most, 1)
}

func (p *pattern) at(far []float32, x, y float64) float64 {
	w, h := (p.w+coarse-1)/coarse, (p.h+coarse-1)/coarse
	x, y = min(max(x/coarse-.5, 0), float64(w-1)), min(max(y/coarse-.5, 0), float64(h-1))
	x0, y0 := int(x), int(y)
	x1, y1 := min(x0+1, w-1), min(y0+1, h-1)
	fx, fy := x-float64(x0), y-float64(y0)
	a := float64(far[y0*w+x0])*(1-fx) + float64(far[y0*w+x1])*fx
	b := float64(far[y1*w+x0])*(1-fx) + float64(far[y1*w+x1])*fx
	return a*(1-fy) + b*fy
}

// ice lets needles grow from the frame into the glass, with side needles like a fern, and fine grain between them.
func (p *pattern) ice(r *rand.Rand, far []float32, most float64) {
	size := float64(p.h)
	arrive := func(x, y float64) float64 {
		n := waves(x/size*7, y/size*7, p.seed)*.7 + waves(x/size*26, y/size*26, p.seed+5)*.3
		return .06 + .78*math.Pow(p.at(far, x, y)/most, .8) + .42*(n-.5)
	}
	bands(p.h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range p.w {
				i := y*p.w + x
				if p.covered[i] {
					continue
				}
				X, Y := float64(x), float64(y)
				p.frost[i] = uint8(255 * part(arrive(X, Y)))
				grain := waves(X/size*150, Y/size*150, p.seed+11)
				p.crystal[i] = uint8(255 * part((grain-.38)*1.1))
				edge := 1 - p.at(far, X, Y)/most
				p.mist[i] = uint8(255 * part(.34+.42*edge*edge+.34*Y/size-.2+.5*(waves(X/size*3, Y/size*3, p.seed+3)-.5)))
			}
		}
	})
	var needle func(x, y, dir, long, wide, bright float64, deep int)
	needle = func(x, y, dir, long, wide, bright float64, deep int) {
		bend := (r.Float64() - .5) * 1.1 / long
		side := .055 * long
		if deep == 1 {
			side = max(.10*long, 5)
		}
		next, left := side, r.IntN(2) == 0
		early := .05 + .10*r.Float64()
		for s := 0.; s < long; s++ {
			t := s / long
			p.dot(x, y, wide*(1-.75*t)*min(.25+s/(wide*9+1), 1)+.35, bright*(1-.5*t), arrive, early*(1-t))
			x += math.Cos(dir)
			y += math.Sin(dir)
			dir += bend
			if x < -9 || y < -9 || x > float64(p.w)+9 || y > float64(p.h)+9 {
				return
			}
			if deep < 2 && s > next {
				next = s + side*(.55+.7*r.Float64())
				left = !left
				turn := .85 + .25*r.Float64()
				if left {
					turn = -turn
				}
				k := .42
				if deep == 1 {
					k = .30
				}
				if l := long * k * (1 - .75*t) * (.6 + .5*r.Float64()); l > 4 {
					needle(x, y, dir+turn, l, wide*.60, bright*.86, deep+1)
				}
			}
		}
	}
	for range int(300 * float64(p.w) / float64(p.h) / 2) {
		x, y := r.Float64()*float64(p.w), r.Float64()*float64(p.h)
		// along the way from the frame to the middle
		e := size * .01
		dir := math.Atan2(p.at(far, x, y+e)-p.at(far, x, y-e), p.at(far, x+e, y)-p.at(far, x-e, y)) + r.NormFloat64()*.55
		needle(x, y, dir, size*(.06+.26*math.Pow(r.Float64(), 1.6)), size*.0016, .85+.2*r.Float64(), 0)
	}
}

// dot is one point of a needle.
func (p *pattern) dot(x, y, rad, bright float64, arrive func(x, y float64) float64, early float64) {
	x0, x1 := max(int(x-rad), 0), min(int(x+rad)+1, p.w-1)
	y0, y1 := max(int(y-rad), 0), min(int(y+rad)+1, p.h-1)
	if x0 > x1 || y0 > y1 {
		return
	}
	a := -1.
	for Y := y0; Y <= y1; Y++ {
		for X := x0; X <= x1; X++ {
			k := part(rad + .5 - math.Hypot(float64(X)+.5-x, float64(Y)+.5-y))
			i := Y*p.w + X
			if b := uint8(255 * bright * k); k > 0 && !p.covered[i] && b > p.crystal[i] {
				if a < 0 {
					a = 255 * part(arrive(x, y)-early)
				}
				p.crystal[i] = b
				if k > .5 {
					p.frost[i] = min(p.frost[i], uint8(a))
				}
			}
		}
	}
}

// dust is a thin veil, thicker in the corners, with the rings of dried drops.
func (p *pattern) dust(r *rand.Rand, far []float32, most float64) {
	size := float64(p.h)
	bands(p.h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range p.w {
				i := y*p.w + x
				if p.covered[i] {
					continue
				}
				X, Y := float64(x), float64(y)
				edge := math.Exp(-p.at(far, X, Y) / size * 14)
				streak := waves(X/size*42, Y/size*2.2, p.seed+21) // rain has run down here
				k := .025 + .14*edge*waves(X/size*9, Y/size*9, p.seed+23) + .11*max(streak-.5, 0)*waves(X/size*2, Y/size*2, p.seed+25)*2
				p.haze[i] = uint8(255 * k)
			}
		}
	})
	for range int(90 * float64(p.w) / float64(p.h)) {
		x, y, rad := r.Float64()*float64(p.w), r.Float64()*float64(p.h), size*(.0018+.006*math.Pow(r.Float64(), 3))
		strong := .10 + .16*r.Float64()
		p.around(x, y, rad*1.3, func(i int, dx, dy float64) {
			d := math.Hypot(dx, dy)/rad + (waves(x+dx/rad*1.5, y+dy/rad*1.5, p.seed)-.5)*.35
			ring := math.Exp(-math.Pow((d-.85)/.13, 2)) + .25*part((.85-d)*4)
			p.haze[i] = uint8(min(float64(p.haze[i])+255*strong*ring, 255))
		})
	}
}

func (p *pattern) around(x, y, rad float64, f func(i int, dx, dy float64)) {
	for Y := max(int(y-rad), 0); Y <= min(int(y+rad), p.h-1); Y++ {
		for X := max(int(x-rad), 0); X <= min(int(x+rad), p.w-1); X++ {
			if i := Y*p.w + X; !p.covered[i] {
				f(i, float64(X)+.5-x, float64(Y)+.5-y)
			}
		}
	}
}

// insects hit the glass and the air smears them upwards.
func (p *pattern) insects(r *rand.Rand) {
	size := float64(p.h)
	p.paint = []Color{{.10, .16, .20}, {.20, .42, .50}, {.34, .52, .56}, {.12, .14, .30}}
	put := func(i int, k float64, kind int) {
		if b := uint8(255 * part(k)); b > p.spot[i] {
			p.spot[i], p.kind[i] = b, uint8(kind)
		}
	}
	blob := func(x, y, rad float64, strong float64, kind int) {
		s := r.Uint32N(1000)
		p.around(x, y, rad*1.6, func(i int, dx, dy float64) {
			d := math.Hypot(dx, dy)/rad + (waves(dx/rad*2+50, dy/rad*2+50, s)-.5)*1.3
			put(i, strong*part((1-d)*2.2), kind)
		})
	}
	for range int(9 * float64(p.w) / float64(p.h)) {
		x, y := r.Float64()*float64(p.w), r.Float64()*float64(p.h)
		rad := size * (.0026 + .0056*math.Pow(r.Float64(), 2))
		lean := (r.Float64() - .5) * .5
		juice := 1 + r.IntN(2)
		blob(x, y, rad*1.5, .40, juice)
		blob(x, y, rad*.8, .85, r.IntN(2)*3)
		for range 5 + r.IntN(9) { // what flew off
			a, d := -math.Pi/2+lean+r.NormFloat64()*.55, rad*(1.2+4.5*r.Float64())
			blob(x+math.Cos(a)*d, y+math.Sin(a)*d, rad*(.12+.30*r.Float64()), .35+.4*r.Float64(), []int{0, juice, juice}[r.IntN(3)])
		}
		long := rad * (4 + 7*r.Float64())
		p.around(x, y-long/2, long, func(i int, dx, dy float64) { // the smear
			up := part(.5 - dy/long)
			if dy > long/2 || up >= 1 {
				return
			}
			off := math.Abs(dx-(up*long)*math.Tan(lean)*.6) / (rad * (.9 - .5*up))
			k := .30 * (1 - up) * part(1.4-off*1.4) * (.4 + 1.2*waves(dx/rad*3, dy/rad*.3+9, uint32(x)))
			put(i, k, juice)
		})
	}
}

// reflect draws the screens as the glass throws them back: the wrong way round, faint, and twice, because glass has two sides.
func (p *pattern) reflect(v cockpit.View) {
	type picture struct {
		x, y, z, size float64 // metres right of, above and ahead of the eyepoint
		what          int
	}
	pictures := []picture{{-.40, 1.02, -.95, .15, 0}, {-.20, 1.02, -.93, .15, 1}, {.33, .93, -.80, .14, 2}, {.52 + .72, 1.02, -.93, .15, 1}, {.52 + .92, 1.02, -.95, .15, 0},
		// in the side windows those of the other pilot
		{-1.62, .86, -1.75, .17, 1}, {-1.55, .86, -1.45, .17, 0}, {2.62, .86, -1.75, .17, 1}, {2.55, .86, -1.45, .17, 0}}
	const n = 96
	tex := [3][]float32{}
	for i := range tex {
		tex[i] = screen(i, n)
	}
	s, c := math.Sincos(v.Turn * math.Pi / 180)
	f := float64(p.h) / 2 / math.Tan(v.Height*math.Pi/360)
	for _, q := range pictures {
		dx, dy, dz := q.x-v.X, q.y-v.Y, q.z-v.Z
		ahead, right := dx*s+dz*c, dx*c-dz*s
		if ahead < .2 {
			continue
		}
		X, Y, half := float64(p.w)/2+right/ahead*f, float64(p.h)/2-dy/ahead*f, q.size/2/ahead*f
		for twin, k := range []float64{1, .55} {
			x, y := X+float64(twin)*half*.05, Y-float64(twin)*half*.09
			p.around(x, y, half*1.3, func(i int, dx, dy float64) {
				u, w := (-dx/half*.5+.5)*n*.77+n*.115, (dy/half*.5+.5)*n*.77+n*.115
				u0, w0 := int(math.Floor(u)), int(math.Floor(w))
				if u0 < 0 || w0 < 0 || u0 >= n-1 || w0 >= n-1 {
					return
				}
				fu, fw := float32(u-float64(u0)), float32(w-float64(w0))
				for ch := range 3 {
					at := func(a, b int) float32 { return tex[q.what][(b*n+a)*3+ch] }
					l := (at(u0, w0)*(1-fu)+at(u0+1, w0)*fu)*(1-fw) + (at(u0, w0+1)*(1-fu)+at(u0+1, w0+1)*fu)*fw
					p.mirror[i*3+ch] = uint8(min(float64(p.mirror[i*3+ch])+255*float64(l)*k, 255))
				}
			})
		}
	}
}

// screen is a picture of the PFD, the ND or the ECAM, with a dark edge and out of focus.
func screen(what, n int) []float32 {
	const fine = 3
	N := n * fine
	big := make([]float32, N*N*3)
	for y := range N {
		for x := range N {
			u, v := (float64(x)+.5)/float64(N)*1.3-.15, (float64(y)+.5)/float64(N)*1.3-.15
			if u < 0 || v < 0 || u > 1 || v > 1 {
				continue
			}
			c := Color{.035, .03, .03}
			line := func(d, wide float64, k Color) {
				if math.Abs(d) < wide {
					c = k
				}
			}
			white, green, yellow, cyan, pink := Color{.9, .9, .9}, Color{.2, .95, .1}, Color{0, .85, .95}, Color{.95, .8, .1}, Color{.9, .3, .9}
			switch what {
			case 0:
				if X, Y := u-.46, v-.47; math.Hypot(X, Y) < .27 {
					if c = (Color{.95, .55, .12}); Y > .03 {
						c = Color{.12, .32, .5}
					}
					if line(Y-.03, .006, white); math.Abs(X) < .05 && math.Mod(Y+2, .05) < .008 {
						c = white
					}
					if math.Abs(Y) < .012 && math.Abs(X) > .11 && math.Abs(X) < .2 {
						c = yellow
					}
				}
				if u > .04 && u < .16 && v > .18 && v < .76 || u > .79 && u < .90 && v > .18 && v < .76 {
					if c = (Color{.32, .30, .30}); math.Mod(v, .07) < .012 {
						c = white
					}
				}
				if v > .03 && v < .1 && math.Mod(u, .2) < .13 {
					c = scale(green, .8)
				}
				if v > .86 && v < .92 && u > .2 && u < .75 {
					c = Color{.35, .33, .33}
				}
			case 1:
				X, Y := u-.5, v-.82
				d, a := math.Hypot(X, Y), math.Atan2(X, -Y)
				if math.Abs(a) < .95 {
					line(d-.62, .007, white)
					if d > .62 && d < .66 && math.Mod(a+3, .0873) < .012 {
						c = white
					}
					if line(d-.31, .004, scale(white, .6)); d < .6 {
						line(X+.05*math.Sin(d*7), .007, green)
					}
				}
				if math.Hypot(X-.04, Y+.4) < .018 || math.Hypot(X+.05, Y+.23) < .018 {
					c = pink
				}
				if line(Y, .007, yellow); math.Abs(X) > .06 && math.Abs(Y) < .008 {
					c = Color{.035, .03, .03}
				}
				if v < .1 && v > .04 && (u < .3 || u > .78) {
					c = cyan
				}
			case 2:
				for _, x := range []float64{.3, .7} {
					for _, y := range []float64{.24, .54} {
						d, a := math.Hypot(u-x, v-y), math.Atan2(u-x, v-y)
						if math.Abs(d-.11) < .008 && math.Abs(a) > .9 {
							c = white
						}
						if math.Abs(u-x) < .05 && math.Abs(v-y-.04) < .018 {
							c = green
						}
					}
				}
				if v > .74 && v < .93 && math.Mod(v, .06) < .03 && u > .08 && u < .5 {
					c = green
				}
			}
			for ch := range 3 {
				big[(y*N+x)*3+ch] = float32(c[ch])
			}
		}
	}
	for range 3 { // three times a box is nearly a bell
		big = blur(big, N, 5)
	}
	out := make([]float32, n*n*3)
	for y := range n {
		for x := range n {
			for ch := range 3 {
				out[(y*n+x)*3+ch] = big[((y*fine+1)*N+x*fine+1)*3+ch]
			}
		}
	}
	return out
}

func blur(in []float32, n, r int) []float32 {
	for pass := range 2 {
		out := make([]float32, len(in))
		for y := range n {
			for x := range n {
				for ch := range 3 {
					var s float32
					for d := -r; d <= r; d++ {
						X, Y := x, y
						if pass == 0 {
							X = min(max(x+d, 0), n-1)
						} else {
							Y = min(max(y+d, 0), n-1)
						}
						s += in[(Y*n+X)*3+ch]
					}
					out[(y*n+x)*3+ch] = s / float32(2*r+1)
				}
			}
		}
		in = out
	}
	return in
}

// waves is a soft random landscape between 0 and 1, .5 on average.
func waves(x, y float64, seed uint32) float64 {
	s, a := 0., .5
	for range 4 {
		s += a * noise(x, y, seed)
		x, y, a, seed = x*2.03+17, y*2.03+17, a/2, seed+1
	}
	return s / .9375
}

func noise(x, y float64, seed uint32) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	ix, iy := uint32(int32(fx)), uint32(int32(fy))
	x, y = x-fx, y-fy
	x, y = x*x*(3-2*x), y*y*(3-2*y)
	a, b := random(ix, iy, seed), random(ix+1, iy, seed)
	c, d := random(ix, iy+1, seed), random(ix+1, iy+1, seed)
	return (a+(b-a)*x)*(1-y) + (c+(d-c)*x)*y
}

func random(x, y, seed uint32) float64 {
	h := x*0x9E3779B1 ^ y*0x85EBCA77 ^ seed*0xC2B2AE3D
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	h *= 0x297A2D39
	h ^= h >> 15
	return float64(h) / (1 << 32)
}

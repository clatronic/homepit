package kopf

import "math"

// A Picture comes from the camera: four bytes per pixel, blue, green, red and one that does not matter.
type Picture struct {
	W, H   int
	Stride int // bytes from one row to the next
	Px     []byte
}

// A face in pixels of the picture. The points are the two eyes, the tip of the nose and the corners of the mouth, those at
// the left in the picture first.
type face struct {
	x, y, w, h float64
	at         [5][2]float64
	tilt       float64 // of the line between the eyes, in radians
	sure       float64
}

type finder struct {
	net  *network
	in   sheet
	last *face // where to look first, follows the face slowly: each other cut through the picture gives slightly other points
	lost int
}

const (
	wholeW, wholeH = 320, 192 // the whole picture
	partSize       = 160      // around a face that is known already
	partFace       = 84       // how high the face is there
)

// find returns the face of the pilot, that is the one from before or else the largest.
func (f *finder) find(p Picture) (face, bool) {
	if f.net == nil {
		f.net = newNetwork()
	}
	if l := f.last; l != nil {
		k := l.h / partFace
		if got, ok := f.look(p, l.x+l.w/2-k*partSize/2, l.y+l.h/2-k*partSize/2, k, l.tilt, partSize, partSize, true); ok {
			// far off it has to go there at once
			off := math.Hypot(got.x+got.w/2-l.x-l.w/2, got.y+got.h/2-l.y-l.h/2) / l.h
			a := min(max(.15+3*(off-.08), .15), 1)
			l.x, l.y, l.w, l.h = l.x+a*(got.x-l.x), l.y+a*(got.y-l.y), l.w+a*(got.w-l.w), l.h+a*(got.h-l.h)
			l.tilt += .4 * (got.tilt - l.tilt)
			return got, true
		}
		f.last = nil
	}
	k := max(float64(p.W)/wholeW, float64(p.H)/wholeH)
	// A head that leans far to the side is only found when the picture leans too.
	got, ok := f.look(p, (float64(p.W)-k*wholeW)/2, (float64(p.H)-k*wholeH)/2, k, []float64{0, .6, 0, -.6}[f.lost%4], wholeW, wholeH, false)
	if f.lost++; !ok {
		return got, false
	}
	f.lost = 0
	l := got
	f.last = &l
	return got, true
}

// look searches a part of the picture that begins at x, y and is turned around its middle by tilt. k pixels of the picture
// become one.
func (f *finder) look(p Picture, x, y, k, tilt float64, w, h int, middle bool) (face, bool) {
	f.in.shape(w, h, 3)
	c := newCut(x, y, k, tilt, w, h)
	p.sample(c, k, &f.in)
	out := f.net.run(&f.in)
	var all []face
	for i, step := range []float64{8, 16, 32} {
		cls, box, obj, kps := &out[0][i], &out[1][i], &out[2][i], &out[3][i]
		for j := range cls.w * cls.h {
			s := math.Sqrt(sigmoid(cls.v[j]) * sigmoid(obj.v[j]))
			if s < .55 {
				continue
			}
			cx, cy := float64(j%cls.w), float64(j/cls.w)
			b, q := box.v[j*4:][:4], kps.v[j*10:][:10]
			one := face{sure: s, w: math.Exp(float64(b[2])) * step, h: math.Exp(float64(b[3])) * step}
			one.x, one.y = (cx+float64(b[0]))*step-one.w/2, (cy+float64(b[1]))*step-one.h/2
			for n := range one.at {
				one.at[n] = [2]float64{(float64(q[n*2]) + cx) * step, (float64(q[n*2+1]) + cy) * step}
			}
			all = append(all, one)
		}
	}
	best, most := -1, 0.
	for i, c := range all { // which one
		v := c.sure * c.h
		if middle { // the one we follow is in the middle
			v = c.sure - math.Hypot(c.x+c.w/2-float64(w)/2, c.y+c.h/2-float64(h)/2)/float64(h)
		}
		if c.sure > .7 && (best < 0 || v > most) {
			best, most = i, v
		}
	}
	if best < 0 {
		return face{}, false
	}
	// Many places of the network see the same face. Their mean is much calmer than the best one alone.
	var sum face
	weight := 0.
	for _, c := range all {
		if overlap(c, all[best]) < .55 {
			continue
		}
		g := c.sure * c.sure * c.sure * c.sure
		weight += g
		sum.x, sum.y, sum.w, sum.h = sum.x+g*c.x, sum.y+g*c.y, sum.w+g*c.w, sum.h+g*c.h
		for n := range sum.at {
			sum.at[n][0] += g * c.at[n][0]
			sum.at[n][1] += g * c.at[n][1]
		}
	}
	g := 1 / weight
	mx, my := c.at((sum.x+sum.w/2)*g, (sum.y+sum.h/2)*g)
	res := face{w: sum.w * g * k, h: sum.h * g * k, sure: all[best].sure}
	res.x, res.y = mx-res.w/2, my-res.h/2
	for n := range sum.at {
		res.at[n][0], res.at[n][1] = c.at(sum.at[n][0]*g, sum.at[n][1]*g)
	}
	// Seen from the side the eyes lie close together, then the way down to the mouth tells more.
	e, m := [2]float64{}, [2]float64{}
	for n := range 2 {
		e[n], m[n] = sum.at[1][n]-sum.at[0][n], (sum.at[3][n]+sum.at[4][n]-sum.at[0][n]-sum.at[1][n])/2
	}
	res.tilt = min(max(tilt+math.Atan2(e[1]-m[0], max(e[0]+m[1], 1e-9)), -1.1), 1.1)
	return res, true
}

// A cut maps places in a small picture to those in the large one.
type cut struct{ x, y, ux, uy float64 }

func newCut(x, y, k, tilt float64, w, h int) cut {
	s, c := math.Sincos(tilt)
	u, v := k*c, k*s
	mx, my := x+k*float64(w)/2, y+k*float64(h)/2
	return cut{mx - u*float64(w)/2 + v*float64(h)/2, my - v*float64(w)/2 - u*float64(h)/2, u, v}
}

func (c cut) at(x, y float64) (float64, float64) { return c.x + x*c.ux - y*c.uy, c.y + x*c.uy + y*c.ux }

func sigmoid(v float32) float64 { return 1 / (1 + math.Exp(-float64(v))) }

func overlap(a, b face) float64 {
	w := min(a.x+a.w, b.x+b.w) - max(a.x, b.x)
	h := min(a.y+a.h, b.y+b.h) - max(a.y, b.y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h / (a.w*a.h + b.w*b.h - w*h)
}

// sample copies a part of the picture, larger or smaller, and evens out the brightness: in a dark cockpit the face is dim.
func (p Picture) sample(c cut, k float64, to *sheet) {
	n := max(int(math.Round(k)), 1) // points per direction for one new pixel
	n = min(n, 4)
	bright, lit := 0., 0. // of what lies within the picture
	for v := range to.h {
		for u := range to.w {
			var sum [3]float32
			for j := range n {
				for i := range n {
					fx, fy := c.at(float64(u)+(float64(i)+.5)/float64(n), float64(v)+(float64(j)+.5)/float64(n))
					fx, fy = fx-.5, fy-.5
					x0, y0 := math.Floor(fx), math.Floor(fy)
					ax, ay := float32(fx-x0), float32(fy-y0)
					xi, yi := int(x0), int(y0)
					if xi < 0 || yi < 0 || xi+1 >= p.W || yi+1 >= p.H {
						continue // black
					}
					a, b := p.Px[yi*p.Stride+xi*4:][:8], p.Px[(yi+1)*p.Stride+xi*4:][:8]
					for c := range 3 {
						sum[c] += (float32(a[c])*(1-ax)+float32(a[c+4])*ax)*(1-ay) + (float32(b[c])*(1-ax)+float32(b[c+4])*ax)*ay
					}
				}
			}
			if mu, mv := c.at(float64(u)+.5, float64(v)+.5); mu > 0 && mv > 0 && mu < float64(p.W) && mv < float64(p.H) {
				lit += 3
			}
			for c := range 3 {
				s := sum[c] / float32(n*n)
				to.v[(v*to.w+u)*3+c] = s
				bright += float64(s)
			}
		}
	}
	if mean := bright / max(lit, 1); mean > 1 && mean < 70 {
		up := float32(min(90/mean, 8))
		for i, v := range to.v {
			to.v[i] = min(v*up, 255)
		}
	}
}

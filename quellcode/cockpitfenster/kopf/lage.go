package kopf

import "math"

type vec [3]float64

func (a vec) add(b vec) vec     { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec) sub(b vec) vec     { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec) mul(k float64) vec { return vec{a[0] * k, a[1] * k, a[2] * k} }
func (a vec) len() float64      { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }

type mat [3]vec // rows

func (m mat) mul(v vec) (o vec) {
	for i := range m {
		o[i] = m[i][0]*v[0] + m[i][1]*v[1] + m[i][2]*v[2]
	}
	return o
}

// An average head in centimetres. The middle between the eyes is the origin, x to the right in the picture, y down, z
// away from the camera, for somebody who looks straight into it.
var head = [5]vec{{-3.2, 0, 0}, {3.2, 0, 0}, {0, 3.4, -2.7}, {-2.7, 6.4, -.3}, {2.7, 6.4, -.3}}

// place is where the middle between the eyes is, in centimetres from the camera, and how the head is turned in radians.
type place struct {
	at               vec
	pitch, yaw, roll float64
}

func (p place) turn() mat {
	sx, cx := math.Sincos(p.pitch)
	sy, cy := math.Sincos(p.yaw)
	sz, cz := math.Sincos(p.roll)
	// roll after pitch after yaw
	return mat{
		{cz*cy - sz*sx*sy, -sz * cx, cz*sy + sz*sx*cy},
		{sz*cy + cz*sx*sy, cz * cx, sz*sy - cz*sx*cy},
		{-cx * sy, sx, cx * cy},
	}
}

func (p place) seen(focus float64) (out [10]float64) {
	m := p.turn()
	for i, q := range head {
		c := m.mul(q).add(p.at)
		out[i*2], out[i*2+1] = focus*c[0]/c[2], focus*c[1]/c[2]
	}
	return out
}

// solve finds the place for which the average head looks like this face. cx, cy is the middle of the picture, and focus its
// focal length in pixels.
func solve(f face, cx, cy, focus float64, guess *place) (place, float64) {
	var want [10]float64
	for i, q := range f.at {
		want[i*2], want[i*2+1] = q[0]-cx, q[1]-cy
	}
	size := max(f.h, 1)
	p := place{}
	if guess != nil {
		p = *guess
	} else {
		z := focus * 13 / size
		p.at = vec{(want[0] + want[2]) / 2 * z / focus, (want[1] + want[3]) / 2 * z / focus, z}
	}
	before := p
	cost := func(p place) (r [10]float64, sum float64) {
		got := p.seen(focus)
		for i := range r {
			r[i] = (got[i] - want[i]) / size * 100 // percent of the face
			sum += r[i] * r[i]
		}
		return r, sum + rest(p, before, guess != nil)
	}
	r, now := cost(p)
	damp := 1e-3
	for range 25 {
		var j [6][10]float64
		for k := range 6 {
			q := p
			d := q.nudge(k, 1e-4)
			got, _ := cost(q)
			for i := range got {
				j[k][i] = (got[i] - r[i]) / d
			}
		}
		var a [6][7]float64
		pull := pulls(p, before, guess != nil)
		for k := range 6 {
			for l := range 6 {
				for i := range r {
					a[k][l] += j[k][i] * j[l][i]
				}
			}
			for i := range r {
				a[k][6] -= j[k][i] * r[i]
			}
			a[k][k] += pull[k][0]
			a[k][6] -= pull[k][1]
			a[k][k] *= 1 + damp
		}
		step, ok := gauss(a)
		if !ok {
			break
		}
		q := p
		for k, d := range step {
			q.nudge(k, d)
		}
		q.at[2] = min(max(q.at[2], 15), 400)
		q.pitch, q.yaw, q.roll = min(max(q.pitch, -1.2), 1.2), min(max(q.yaw, -1.5), 1.5), min(max(q.roll, -1.2), 1.2)
		nr, next := cost(q)
		if next < now {
			done := now-next < 1e-7*now
			p, r, now, damp = q, nr, next, damp/4
			if done {
				break
			}
		} else if damp *= 6; damp > 1e6 {
			break
		}
	}
	miss := 0.
	for _, v := range r {
		miss += v * v
	}
	return p, math.Sqrt(miss / 10)
}

// Five points do not fix the turn of a head well, so it is held a little: near straight ahead, and near where it was.
const (
	straight = 1.5
	steady   = 6.
)

func pulls(p, before place, known bool) (out [6][2]float64) {
	was := [3]float64{before.pitch, before.yaw, before.roll}
	for i, v := range [3]float64{p.pitch, p.yaw, p.roll} {
		out[3+i] = [2]float64{straight, straight * v}
		if known {
			out[3+i][0] += steady
			out[3+i][1] += steady * (v - was[i])
		}
	}
	return out
}

func rest(p, before place, known bool) (sum float64) {
	was := [3]float64{before.pitch, before.yaw, before.roll}
	for i, v := range [3]float64{p.pitch, p.yaw, p.roll} {
		sum += straight * v * v
		if known {
			sum += steady * (v - was[i]) * (v - was[i])
		}
	}
	return sum
}

func (p *place) nudge(k int, d float64) float64 {
	switch k {
	case 0, 1, 2:
		p.at[k] += d
	case 3:
		p.pitch += d
	case 4:
		p.yaw += d
	case 5:
		p.roll += d
	}
	return d
}

func gauss(a [6][7]float64) (x [6]float64, ok bool) {
	for i := range 6 {
		p := i
		for j := i + 1; j < 6; j++ {
			if math.Abs(a[j][i]) > math.Abs(a[p][i]) {
				p = j
			}
		}
		a[i], a[p] = a[p], a[i]
		if math.Abs(a[i][i]) < 1e-12 {
			return x, false
		}
		for j := i + 1; j < 6; j++ {
			k := a[j][i] / a[i][i]
			for l := i; l < 7; l++ {
				a[j][l] -= k * a[i][l]
			}
		}
	}
	for i := 5; i >= 0; i-- {
		x[i] = a[i][6]
		for j := i + 1; j < 6; j++ {
			x[i] -= a[i][j] * x[j]
		}
		x[i] /= a[i][i]
	}
	return x, true
}

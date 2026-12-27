// bake makes the neutral frames, for aircraft whose model cannot be read: go run ./bake cockpit/neutral.bin.gz
//
// They are drawn from the numbers in this file alone and copy no aircraft. Only the layout follows what the monitors need:
// a pane to the front, one on the other side of the middle post, and one to each side.
package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"math"
	"os"

	"cockpitfenster/cockpit"
	"cockpitfenster/flugzeug"
)

// A point is counted in metres from the front eye: right, up, ahead.
type point [3]float64

func (a point) add(b point, k float64) point {
	return point{a[0] + b[0]*k, a[1] + b[1]*k, a[2] + b[2]*k}
}
func (a point) sub(b point) point   { return a.add(b, -1) }
func (a point) dot(b point) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a point) cross(b point) point {
	return point{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (a point) unit() point { return point{}.add(a, 1/math.Sqrt(a.dot(a))) }

const (
	middle                             = .38 // of the aircraft, right of the eye
	frame, seal, shield, panel, screen = 0, 1, 2, 3, 4
)

var faces []flugzeug.Face

func tri(kind uint8, p ...point) {
	f := flugzeug.Face{Kind: kind}
	for i, q := range p {
		e := cockpit.Plain
		f.P[i] = cockpit.Vec{cockpit.Eye0[0] - float32(e.Front.X+q[0]), cockpit.Eye0[1] + float32(e.EyeHeight+q[1]), cockpit.Eye0[2] + float32(e.Front.Z+q[2])}
	}
	faces = append(faces, f)
}

func quad(kind uint8, a, b, c, d point) { tri(kind, a, b, c); tri(kind, a, c, d) }

// both draws something and its mirror image on the first officer's side.
func both(f func(m func(point) point)) {
	f(func(p point) point { return p })
	f(func(p point) point { return point{2*middle - p[0], p[1], p[2]} })
}

// from is the point that an eye sees at a place of its picture: across and up as tangents, at a distance ahead.
func from(eye point, turn, across, up, ahead float64) point {
	s, c := math.Sincos(turn * math.Pi / 180)
	return point{eye[0] + ahead*(s+across*c), eye[1] + ahead*up, eye[2] + ahead*(c-across*s)}
}

// A side of a pane: how wide the frame is there.
type pane struct {
	corners [4]point
	wide    [4]float64 // of the frame beside the edge from this corner to the next one
	round   float64
}

// ring draws the frame around a pane: a dark seal on the glass, a slope towards the cabin, and the frame itself.
func ring(p pane, m func(point) point) {
	n := p.corners[1].sub(p.corners[0]).cross(p.corners[3].sub(p.corners[0])).unit()
	if n.dot(point{}.sub(p.corners[0])) < 0 { // towards the pilot
		n = point{}.sub(n)
	}
	mid := point{}
	for _, c := range p.corners {
		mid = mid.add(c, .25)
	}
	// outward beside each edge
	var out [4]point
	for i := range 4 {
		d := p.corners[(i+1)%4].sub(p.corners[i]).unit()
		o := d.cross(n).unit()
		if o.dot(p.corners[i].sub(mid)) < 0 {
			o = point{}.sub(o)
		}
		out[i] = o
	}
	// the corner of the outline that lies this far outside
	corner := func(i int, a, b float64) point { // a beside the edge before, b beside the edge after
		u, v := out[(i+3)%4], out[i]
		k := u.dot(v)
		return p.corners[i].add(u, (a-b*k)/(1-k*k)).add(v, (b-a*k)/(1-k*k))
	}
	const steps = 8
	loop := func(off func(i int) float64, up float64, round float64) (l []point) {
		for i := range 4 {
			c := corner(i, off((i+3)%4), off(i)).add(n, up)
			to, on := p.corners[(i+3)%4].sub(p.corners[i]).unit(), p.corners[(i+1)%4].sub(p.corners[i]).unit()
			a, b := c.add(to, round), c.add(on, round)
			for s := range steps + 1 {
				t := float64(s) / steps
				l = append(l, point{}.add(a, (1-t)*(1-t)).add(c, 2*t*(1-t)).add(b, t*t))
			}
		}
		return l
	}
	same := func(v float64) func(int) float64 { return func(int) float64 { return v } }
	rows := []struct {
		l    []point
		kind uint8
	}{
		{loop(same(0), 0, p.round), seal},
		{loop(same(.014), .004, p.round+.004), seal},
		{loop(same(.030), .034, p.round+.012), frame},
		{loop(same(.040), .040, p.round+.016), frame},
		{loop(func(i int) float64 { return p.wide[i] }, .046, .02), frame},
	}
	for r := 1; r < len(rows); r++ {
		a, b := rows[r-1].l, rows[r].l
		for i := range a {
			j := (i + 1) % len(a)
			quad(rows[r].kind, m(a[i]), m(a[j]), m(b[j]), m(b[i]))
		}
	}
}

// loft joins outlines that have the same number of points.
func loft(kind uint8, rows ...[]point) {
	for r := 1; r < len(rows); r++ {
		for i := 1; i < len(rows[r]); i++ {
			quad(kind, rows[r-1][i-1], rows[r-1][i], rows[r][i], rows[r][i-1])
		}
	}
}

// box is a slab with a slanted edge, its face towards n. u and v are half its sides.
func box(kind uint8, at, u, v, n point, deep float64) {
	top := at.add(n, deep)
	b := min(deep, .006)
	uu, vv := u.unit(), v.unit()
	c := func(o point, a, d, less float64) point {
		return o.add(u, a).add(v, d).add(uu, -a*less).add(vv, -d*less)
	}
	s := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for i := range 4 {
		j := (i + 1) % 4
		quad(kind, c(at, s[i][0], s[i][1], 0), c(at, s[j][0], s[j][1], 0), c(top, s[j][0], s[j][1], b), c(top, s[i][0], s[i][1], b))
	}
	quad(kind, c(top, -1, -1, b), c(top, 1, -1, b), c(top, 1, 1, b), c(top, -1, 1, b))
}

func build() {
	e := cockpit.Plain
	front := point{}
	side := point{e.Side.X - e.Front.X, 0, e.Side.Z - e.Front.Z}
	turnS := e.Edge - 30
	tl, tr := from(front, e.Front.Turn, -.86, .50, .48), from(front, e.Front.Turn, .72, .195, .62)
	br, bl := from(front, e.Front.Turn, .58, -.30, .80), from(front, e.Front.Turn, -.46, -.36, .66)
	sideTop, sideBottom := from(side, turnS, .06, .62, .56), from(side, turnS, .49, -.345, .62)
	both(func(m func(point) point) {
		// behind the post between the two panes
		up, down := tl.sub(bl), sideTop.sub(sideBottom)
		a, b := tl.add(up, .8), sideTop.add(down, .8)
		c, d := sideBottom.add(down, -.8), bl.add(up, -.8)
		quad(seal, m(a.add(b.sub(a), .36)), m(b.add(a.sub(b), .36)), m(c.add(d.sub(c), .36)), m(d.add(c.sub(d), .36)))
		ring(pane{corners: [4]point{
			tl, tr, br, bl},
			wide: [4]float64{.30, .075, .10, .092}, round: .035}, m)
		ring(pane{corners: [4]point{
			from(side, turnS, -1.7, .62, .50), sideTop,
			sideBottom, from(side, turnS, -1.7, -.42, .50)},
			wide: [4]float64{.30, .046, .30, .30}, round: .05}, m)
		// the wall behind the side pane, which shows on the right when the view is wide
		quad(frame, m(from(side, turnS, -5, 2.2, .50)), m(from(side, turnS, -1.85, 2.2, .50)), m(from(side, turnS, -1.85, -1.4, .50)), m(from(side, turnS, -5, -1.4, .50)))
	})
	// the wall behind the pilots, which only the outermost of five monitors can show
	quad(frame, point{middle - 1.91, 2.2, -1.7}, point{middle + 1.91, 2.2, -1.7}, point{middle + 1.91, -1.4, -1.7}, point{middle - 1.91, -1.4, -1.7})
	// the middle post
	t, b := tr, br
	post := func(p point) []point {
		w := middle - p[0]
		return []point{{p[0], p[1], p[2] - .02}, {middle - w*.35, p[1], p[2] - .085}, {middle + w*.35, p[1], p[2] - .085}, {middle + w, p[1], p[2] - .02}}
	}
	d := t.sub(b).unit()
	loft(frame, post(t.add(d, .3)), post(b.add(d, -.15)))
	// the ceiling, rising towards the back
	line := func(y, z float64) (l []point) {
		for i := range 25 {
			x := float64(i)/12 - 1
			l = append(l, point{middle + x*1.25, y + .14*x*x*1.25, z - .33*x*x*1.25})
		}
		return l
	}
	loft(frame, line(.33, .62), line(.42, .45), line(.50, .2), line(.55, -.2), line(.56, -.9))
	// above it, up to the walls
	quad(frame, point{middle - 1.25, .75, .1}, point{middle + 3, .75, .1}, point{middle + 3, .75, -3}, point{middle - 1.25, .75, -3})
	// the glareshield: a round lip over the panel, and its top up to the panes
	lip := func(x float64) []point {
		s := x - middle
		y, z := -.225-.05*s*s, .60-.12*s*s
		l := []point{{x, y - .045, max(1.0-.5*s*s, z+.08)}, {x, y, z + .06}}
		for i := range 7 {
			a := float64(i) / 6 * math.Pi
			l = append(l, point{x, y - .022 + .022*math.Cos(a), z - .035*math.Sin(a)})
		}
		return append(l, point{x, y - .044, z + .05})
	}
	var rows [][]point
	for i := range 41 {
		rows = append(rows, lip(middle+(float64(i)/20-1)*1.25))
	}
	loft(shield, rows...)
	// the panel below it and its screens
	face := func(x, down float64) point {
		s := x - middle
		return point{x, -.268 - .05*s*s - down, .64 - .12*s*s - .12*down}
	}
	rows = nil
	for i := range 41 {
		x := middle + (float64(i)/20-1)*1.25
		rows = append(rows, []point{face(x, 0), face(x, .1), face(x, .6)})
	}
	loft(panel, rows...)
	for _, x := range []float64{-.62, -.36, 0, .36, .62} {
		c := face(middle+x, .19)
		box(shield, c, point{.118, 0, -.24 * x * .118}, point{0, .118, .014}, point{.24 * x, .1, -1}.unit(), .012)
		box(screen, c.add(point{0, 0, -1}, .012), point{.098, 0, -.24 * x * .098}, point{0, .098, .012}, point{.24 * x, .1, -1}.unit(), .002)
	}
	// the walls below the side panes
	both(func(m func(point) point) {
		wall := func(z float64) []point {
			return []point{m(point{-.86, -.30, z}), m(point{-.80, -.36, z}), m(point{-.78, -1, z})}
		}
		loft(frame, wall(.75), wall(.2), wall(-1.2))
	})
}

func main() {
	build()
	var views []cockpit.View
	for _, place := range []string{"links", "mitte", "rechts"} {
		for _, desk := range []cockpit.Desk{{Left: 16. / 9, Middle: 32. / 9, Right: 16. / 9, Gap: .1}, cockpit.Usual, {Left: 1.25, Middle: 1.25, Right: 1.25}, {Left: 43. / 18, Middle: 43. / 18, Right: 43. / 18, Gap: .03}} {
			for _, near := range []float64{-20, 0, 20} {
				for _, side := range []float64{-30, 0, 30} {
					for _, high := range []float64{-12, 0, 12} {
						for _, turn := range []float64{-25, 0, 25} {
							views = append(views, cockpit.Plain.Look(place, desk, cockpit.Adjust{Near: near, High: high, Side: side, Turn: turn}))
						}
					}
				}
			}
		}
	}
	for _, near := range []float64{-20, 0, 20} { // the other modes of "view"
		for _, high := range []float64{-12, 0, 12} {
			move := cockpit.Adjust{Near: near, High: high}
			for _, turn := range []float64{-85, -40, 0, 40, 85} {
				wide := cockpit.Outside{Height: 62, Right: turn}
				views = append(views, cockpit.Plain.FromSeat("rechts", wide, move), cockpit.Plain.FromPlace(cockpit.Middle, "rechts", wide, move), cockpit.Plain.FromPlace(cockpit.Copilot, "rechts", wide, move))
			}
			v := cockpit.Plain.Own("rechts", cockpit.Usual, move)
			v.Height = 62
			views = append(views, v)
		}
	}
	for _, near := range []float64{-20, 0, 20} { // monitors that stand further out than those beside the middle one
		for _, high := range []float64{-12, 0, 12} {
			move := cockpit.Adjust{Near: near, High: high}
			for _, turn := range []float64{-160, -130, 130, 160} {
				wide := cockpit.Outside{Height: 62, Right: turn}
				views = append(views, cockpit.Plain.FromSeat("rechts", wide, move), cockpit.Plain.FromPlace(cockpit.Middle, "rechts", wide, move), cockpit.Plain.FromPlace(cockpit.Copilot, "rechts", wide, move))
			}
			for _, turn := range []float64{-25, 0, 25} {
				move.Turn = turn
				five := cockpit.Usual
				five.FarLeft, five.FarRight = 16./9, 16./9
				views = append(views, cockpit.Plain.Look("links2", five, move), cockpit.Plain.Look("rechts2", five, move), cockpit.Plain.Own("rechts2", five, move))
			}
		}
	}
	pilot := cockpit.Eye0.Add(cockpit.Vec{-.164, .807, -2.3})
	m := flugzeug.Neutral(faces, cockpit.Eye0, pilot, views)
	var z bytes.Buffer
	w, _ := gzip.NewWriterLevel(&z, 9)
	// the colours are kept in the program
	for i, k := range m.Kind {
		best, far := uint8(0), float32(9)
		for j, c := range cockpit.PlainPaint {
			if d := cockpit.Vec(c).Sub(cockpit.Vec(m.Paint[k])).Len(); d < far {
				best, far = uint8(j), d
			}
		}
		m.Kind[i] = best
	}
	w.Write(m.Pack())
	w.Close()
	fmt.Println(len(faces), "faces, kept", len(m.T), "points", len(m.P), "bytes", z.Len())
	if err := os.WriteFile(os.Args[1], z.Bytes(), 0o644); err != nil {
		panic(err)
	}
}

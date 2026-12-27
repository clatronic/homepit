package cockpit

import (
	"math"
	"sync"
)

// plainWipers belong to the neutral frames: an arm with a blade that turns before the lower edge of each front pane. The
// numbers follow the panes in bake.
var plainWipers = sync.OnceValue(func() (list []*Wiper) {
	const middle, steps = .38, 10
	unit := func(v Vec) Vec { return v.Mul(1 / v.Len()) }
	left, right, top := Vec{-.454, -.238, .567}, Vec{.257, -.240, .888}, Vec{.283, .121, .709}
	u := unit(right.Sub(left))
	n := unit(u.Cross(top.Sub(right)))
	if n[2] < 0 { // away from the pilot
		n = n.Mul(-1)
	}
	v := unit(top.Sub(right).Sub(u.Mul(u.Dot(top.Sub(right)))))
	hub := left.Add(right.Sub(left).Mul(.70)).Sub(v.Mul(.05)).Add(n.Mul(.02))
	for _, own := range []bool{true, false} {
		at := func(p Vec) Vec { // from metres before the front eye to the model
			if !own {
				p[0] = 2*middle - p[0]
			}
			return Vec{Eye0[0] - float32(plainFront.X) - p[0], Eye0[1] + plainHeight + p[1], Eye0[2] + float32(plainFront.Z) + p[2]}
		}
		w := &Wiper{Left: own}
		bar := func(from, to, dir, side Vec, wide, high float32) (p []Vec) {
			for _, end := range []Vec{from, to} {
				for _, c := range [][2]float32{{-1, 0}, {1, 0}, {1, 1}, {-1, 1}} {
					p = append(p, at(end.Add(side.Mul(c[0]*wide)).Add(n.Mul(c[1]*high))))
				}
			}
			return p
		}
		for k := range steps {
			a := (177 - 100*float64(k)/(steps-1)) * math.Pi / 180
			s, c := math.Sincos(a)
			dir, side := u.Mul(float32(c)).Add(v.Mul(float32(s))), v.Mul(float32(c)).Sub(u.Mul(float32(s)))
			from, to := hub.Add(dir.Mul(.09)), hub.Add(dir.Mul(.47))
			w.Keys = append(w.Keys, append(bar(from, to, dir, side, .0055, .012), bar(hub, hub.Add(dir.Mul(.28)).Add(n.Mul(.012)), dir, side, .008, .012)...))
			w.Blade = append(w.Blade, [2]Vec{at(from), at(to)})
		}
		for b := range uint32(2) {
			for _, q := range [][4]uint32{{0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}, {3, 0, 4, 7}, {4, 5, 6, 7}, {0, 3, 2, 1}} {
				i, j, k, l := q[0]+b*8, q[1]+b*8, q[2]+b*8, q[3]+b*8
				w.T = append(w.T, [3]uint32{i, j, k}, [3]uint32{i, k, l}, [3]uint32{k, j, i}, [3]uint32{l, k, i})
			}
		}
		w.Light = make([]uint8, len(w.Keys[0]))
		for i := range w.Light {
			w.Light[i] = 110
		}
		list = append(list, w)
	}
	return list
})

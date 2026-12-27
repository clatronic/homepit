package flugzeug

// From the faces of the aircraft to a model that can be drawn at once: split, lit by the sky through the windows, and
// without what can never be seen. The same as bake does for the A320, only for any aircraft.

import (
	"math"
	"runtime"
	"sort"
	"sync"

	"cockpitfenster/cockpit"
)

func norm(v vec) vec { return v.Mul(1 / max(v.Len(), 1e-12)) }

type cell [3]int32

func cellOf(p vec) cell {
	return cell{int32(math.Round(float64(p[0]) * 5000)), int32(math.Round(float64(p[1]) * 5000)), int32(math.Round(float64(p[2]) * 5000))}
}

// Faces without a colour of their own get these.
var plainInside, plainOutside = [3]float32{.42, .37, .33}, [3]float32{.115, .105, .10}

// palette finds at most n colours for the faces and gives each face its number.
func palette(fs []face, n int) (paint [][3]float32, kind []uint8) {
	kind = make([]uint8, len(fs))
	type bin struct {
		sum  [3]float64
		area float64
	}
	bins := map[[3]int8]*bin{}
	key := func(c [3]float32) (k [3]int8) {
		for i := range 3 {
			k[i] = int8(math.Round(math.Pow(float64(min(c[i], 1)), 1/2.2) * 24))
		}
		return k
	}
	for i := range fs {
		f := &fs[i]
		if !f.hue {
			f.paint = plainInside
			if f.out {
				f.paint = plainOutside
			}
		}
		k := key(f.paint)
		b := bins[k]
		if b == nil {
			b = &bin{}
			bins[k] = b
		}
		a := float64(f.p[1].Sub(f.p[0]).Cross(f.p[2].Sub(f.p[0])).Len()) + 1e-9
		b.area += a
		for c := range 3 {
			b.sum[c] += a * float64(f.paint[c])
		}
	}
	keys := make([][3]int8, 0, len(bins))
	for k := range bins {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool {
		if x, y := bins[keys[a]].area, bins[keys[b]].area; x != y {
			return x > y
		}
		return keys[a][0]*3+keys[a][1]*5+keys[a][2] < keys[b][0]*3+keys[b][1]*5+keys[b][2]
	})
	num := map[[3]int8]uint8{}
	for i, k := range keys {
		if i < n {
			b := bins[k]
			num[k] = uint8(i)
			paint = append(paint, [3]float32{float32(b.sum[0] / b.area), float32(b.sum[1] / b.area), float32(b.sum[2] / b.area)})
			continue
		}
		best, far := 0, math.MaxInt
		for j, q := range keys[:n] {
			d := 0
			for c := range 3 {
				d += int(k[c]-q[c]) * int(k[c]-q[c])
			}
			if d < far {
				best, far = j, d
			}
		}
		num[k] = uint8(best)
	}
	for i := range fs {
		kind[i] = num[key(fs[i].paint)]
	}
	return paint, kind
}

// rough makes a model without light, good enough to look for the best place of the eyes.
func rough(fs []face, eye vec) *cockpit.Mesh {
	m := &cockpit.Mesh{Eye: eye, Paint: [][3]float32{{.5, .5, .5}}}
	seen := map[cell]uint32{}
	for _, f := range fs {
		var t [3]uint32
		for c, p := range f.p {
			k := cellOf(p)
			i, ok := seen[k]
			if !ok {
				i = uint32(len(m.P))
				seen[k] = i
				m.P = append(m.P, p)
			}
			t[c] = i
		}
		if t[0] != t[1] && t[1] != t[2] && t[0] != t[2] {
			m.T = append(m.T, t)
		}
	}
	m.Light, m.Kind = make([]uint8, len(m.P)), make([]uint8, len(m.P))
	return m
}

// only keeps the faces that one of the views shows.
func only(fs []face, eye vec, views []cockpit.View) []face {
	m := &cockpit.Mesh{Eye: eye, Paint: [][3]float32{{}}}
	for _, f := range fs {
		n := uint32(len(m.P))
		m.P = append(m.P, f.p[:]...)
		m.T = append(m.T, [3]uint32{n, n + 1, n + 2})
	}
	m.Light, m.Kind = make([]uint8, len(m.P)), make([]uint8, len(m.P))
	keep := make([]bool, len(fs))
	for _, v := range views {
		for _, id := range m.Seen(v, 1290, 540) {
			if id >= 0 {
				keep[id] = true
			}
		}
	}
	// and the neighbours of what is seen, or fine parts would have holes
	touched := map[cell]bool{}
	for i, f := range fs {
		if keep[i] {
			for _, p := range f.p {
				touched[cellOf(p)] = true
			}
		}
	}
	var out []face
	for i, f := range fs {
		if keep[i] || touched[cellOf(f.p[0])] && touched[cellOf(f.p[1])] && touched[cellOf(f.p[2])] {
			out = append(out, f)
		}
	}
	return out
}

// brighten lifts the colours of the aircraft. In the simulator its light and its exposure do that; the textures alone are
// much darker than what one sees there. What is black stays black.
func brighten(paint [][3]float32, kind []uint8, fs []face, pilot vec) {
	const usual, most = .36, 2.6
	sum, all := float32(0), float32(0)
	for i, f := range fs {
		c := paint[kind[i]]
		l := .07*c[0] + .72*c[1] + .21*c[2]
		if !f.hue || f.out || l < .03 {
			continue
		}
		d := f.p[0].Sub(pilot).Len()
		w := f.p[1].Sub(f.p[0]).Cross(f.p[2].Sub(f.p[0])).Len() / max(d*d, .04)
		sum, all = sum+l*w, all+w
	}
	if all == 0 {
		return
	}
	k := min(max(usual/(sum/all), 1), most)
	for i, c := range paint {
		top := max(c[0], c[1], c[2])
		by := min(k, max(.8/max(top, .001), 1))
		if top < .03 { // seals, screens
			by = 1
		}
		for j := range c {
			paint[i][j] = c[j] * by
		}
	}
}

// Neutral makes the frames of our own from their faces, see bake.
func Neutral(fs []Face, eye, pilot cockpit.Vec, views []cockpit.View) *cockpit.Mesh {
	var all []face
	for _, f := range fs {
		one := face{p: f.P, paint: cockpit.PlainPaint[f.Kind], hue: true, out: true}
		all = append(all, one)
		one.p[1], one.p[2] = one.p[2], one.p[1]
		all = append(all, one)
	}
	return finish(only(all, eye, views), all, eye, pilot)
}

// A Face is one of the neutral frames, its colour one of cockpit.PlainPaint.
type Face struct {
	P    [3]cockpit.Vec
	Kind uint8
}

// finish splits and lights the faces in seen. All faces in fs throw shadows.
func finish(seen, fs []face, eye, pilot vec) *cockpit.Mesh {
	paint, kind := palette(seen, 250)
	brighten(paint, kind, seen, pilot)
	// normals: smooth over edges below 40 degrees
	flat, at := make([]vec, len(seen)), map[cell][]int32{}
	for i, f := range seen {
		flat[i] = f.p[1].Sub(f.p[0]).Cross(f.p[2].Sub(f.p[0])).Mul(-1) // times twice the area
		for _, p := range f.p {
			at[cellOf(p)] = append(at[cellOf(p)], int32(i))
		}
	}
	type part struct {
		p, n [3]vec
		k    uint8
	}
	var parts []part
	var split func(p part)
	split = func(p part) {
		best, long := -1, float32(.05)
		long = max(long, .05*min(p.p[0].Sub(pilot).Len(), p.p[1].Sub(pilot).Len(), p.p[2].Sub(pilot).Len()))
		for e := range 3 {
			if l := p.p[e].Sub(p.p[(e+1)%3]).Len(); l > long {
				best, long = e, l
			}
		}
		if best < 0 {
			parts = append(parts, p)
			return
		}
		a, b := best, (best+1)%3
		m, n := p.p[a].Add(p.p[b]).Mul(.5), norm(p.n[a].Add(p.n[b]))
		x, y := p, p
		x.p[b], x.n[b], y.p[a], y.n[a] = m, n, m, n
		split(x)
		split(y)
	}
	for i, f := range seen {
		if flat[i].Len() < 1e-10 {
			continue
		}
		own := norm(flat[i])
		p := part{p: f.p, k: kind[i]}
		for c := range 3 {
			var s vec
			for _, j := range at[cellOf(f.p[c])] {
				if norm(flat[j]).Dot(own) > .77 {
					s = s.Add(flat[j])
				}
			}
			p.n[c] = norm(s)
		}
		split(p)
	}
	type corner struct {
		p, n cell
		k    uint8
	}
	m := &cockpit.Mesh{Eye: eye, Paint: paint}
	var N []vec
	num := map[corner]uint32{}
	for _, p := range parts {
		var t [3]uint32
		for c := range 3 {
			n := p.n[c]
			q := corner{cellOf(p.p[c]), cell{int32(n[0] * 20), int32(n[1] * 20), int32(n[2] * 20)}, p.k}
			i, ok := num[q]
			if !ok {
				i = uint32(len(m.P))
				num[q] = i
				m.P, m.Kind, N = append(m.P, p.p[c]), append(m.Kind, p.k), append(N, n)
			}
			t[c] = i
		}
		if t[0] != t[1] && t[1] != t[2] && t[0] != t[2] {
			m.T = append(m.T, t)
		}
	}
	const lamps, size, span = 160, 1536, 5.6
	mid := vec{0, pilot[1], pilot[2] + .5}
	var big []face // knobs and screws throw no shadow worth the time
	for _, f := range fs {
		if f.p[1].Sub(f.p[0]).Cross(f.p[2].Sub(f.p[0])).Len() > 1e-4 {
			big = append(big, f)
		}
	}
	sums := make([][]float32, 0, runtime.NumCPU())
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan int, lamps)
	for i := range lamps {
		next <- i
	}
	close(next)
	for range max(runtime.NumCPU()-1, 1) {
		wg.Go(func() {
			sum, depth := make([]float32, len(m.P)), make([]float32, size*size)
			for i := range next {
				u := (float64(i) + .5) / lamps
				el, az := math.Asin(.02+.75*u), float64(i)*2.399963
				d := vec{float32(math.Cos(el) * math.Sin(az)), float32(math.Sin(el)), float32(math.Cos(el) * math.Cos(az))}
				if d[2] < -.35 {
					d[2] = -d[2]
				}
				lamp(m, N, big, mid, d, depth, size, span, sum)
			}
			mu.Lock()
			sums = append(sums, sum)
			mu.Unlock()
		})
	}
	wg.Wait()
	m.Light = make([]uint8, len(m.P))
	for j := range m.Light {
		l := float64(0)
		for _, s := range sums {
			l += float64(s[j])
		}
		amb := .55 / math.Pi * (.72 + .18*float64(N[j][1]))
		m.Light[j] = uint8(255 * min(math.Pow((amb+5.2/math.Pi*l/lamps)/1.7, 1/2.2), 1))
	}
	return m
}

func lamp(m *cockpit.Mesh, N []vec, fs []face, mid, d vec, depth []float32, size int, span float32, sum []float32) {
	r := norm(d.Cross(vec{0, 1, 0}))
	up := r.Cross(d)
	scale := float32(size)
	see := func(p vec) (x, y, z float32) {
		q := p.Sub(mid)
		return (q.Dot(r)/span + .5) * scale, (q.Dot(up)/span + .5) * scale, q.Dot(d)
	}
	for j := range depth {
		depth[j] = -100
	}
	for i := range fs {
		t := &fs[i]
		ax, ay, az := see(t.p[0])
		bx, by, bz := see(t.p[1])
		cx, cy, cz := see(t.p[2])
		area := (bx-ax)*(cy-ay) - (cx-ax)*(by-ay)
		if area == 0 {
			continue
		}
		x0, x1 := max(int(min(ax, bx, cx)), 0), min(int(max(ax, bx, cx))+1, size-1)
		y0, y1 := max(int(min(ay, by, cy)), 0), min(int(max(ay, by, cy))+1, size-1)
		one := 1 / area
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				fx, fy := float32(x)+.5-ax, float32(y)+.5-ay
				kb, kc := (fx*(cy-ay)-fy*(cx-ax))*one, (fy*(bx-ax)-fx*(by-ay))*one
				if kb >= 0 && kc >= 0 && kb+kc <= 1 {
					if z := az + kb*(bz-az) + kc*(cz-az); z > depth[y*size+x] {
						depth[y*size+x] = z
					}
				}
			}
		}
	}
	for j, p := range m.P {
		l := N[j].Dot(d)
		if l <= 0 {
			continue
		}
		x, y, z := see(p.Add(N[j].Mul(.012)))
		lit := float32(0)
		for oy := -1; oy <= 1; oy++ {
			for ox := -1; ox <= 1; ox++ {
				X, Y := int(x)+ox*2, int(y)+oy*2
				if X < 0 || Y < 0 || X >= size || Y >= size || depth[Y*size+X] < z+.008 {
					lit++
				}
			}
		}
		sum[j] += l * lit / 9
	}
}

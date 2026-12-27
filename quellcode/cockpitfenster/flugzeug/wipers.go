package flugzeug

// The wipers. An aircraft that has some moves them with an animation, which is played here in even steps. What does not
// look like a wiper before a front window is left out.

import (
	"math"
	"regexp"

	"cockpitfenster/cockpit"
)

var (
	wiping    = regexp.MustCompile(`(?i)wiper`)
	noWiping  = regexp.MustCompile(`(?i)switch|knob|button|lever|selector|handling_wipers_(sw|kn)|elevator|decal`)
	strokePts = 10
)

// value is what an animation says at a share of its time.
func (g *model) value(in, out int, at float64, size int) []float64 {
	n := g.Accessors[in].Count
	td, ts := g.raw(in)
	vd, vs := g.raw(out)
	time := func(i int) float64 { return g.number(in, td[i*ts:], 0) }
	t := time(0) + at*(time(n-1)-time(0))
	i := 0
	for i < n-2 && time(i+1) < t {
		i++
	}
	j := min(i+1, n-1)
	k := 0.
	if d := time(j) - time(i); d > 0 {
		k = min(max((t-time(i))/d, 0), 1)
	}
	v, dot, long := make([]float64, size), 0., 0.
	a, b := make([]float64, size), make([]float64, size)
	for c := range size {
		a[c], b[c] = g.number(out, vd[i*vs:], c), g.number(out, vd[j*vs:], c)
		dot += a[c] * b[c]
	}
	for c := range size {
		if size == 4 && dot < 0 { // the short way round
			b[c] = -b[c]
		}
		v[c] = a[c]*(1-k) + b[c]*k
		long += v[c] * v[c]
	}
	if size == 4 {
		for c := range size {
			v[c] /= max(math.Sqrt(long), 1e-9)
		}
	}
	return v
}

// wipers finds those before the pilot, and all nodes that belong to them.
func (g *model) wipers(pilot vec) (list []*cockpit.Wiper, nodes map[int]bool) {
	nodes = map[int]bool{}
	defer func() {
		if recover() != nil {
			list, nodes = nil, map[int]bool{}
		}
	}()
	parent := map[int]int{}
	for i, n := range g.Nodes {
		for _, c := range n.Children {
			parent[c] = i
		}
	}
	for _, a := range g.Animations {
		if !wiping.MatchString(a.Name) || noWiping.MatchString(a.Name) {
			continue
		}
		moved := map[int]bool{}
		for _, c := range a.Channels {
			if c.Target.Node != nil {
				moved[*c.Target.Node] = true
			}
		}
		at := func(k float64) map[int]pose {
			out := map[int]pose{}
			for _, c := range a.Channels {
				if c.Target.Node == nil {
					continue
				}
				s, p := a.Samplers[c.Sampler], out[*c.Target.Node]
				switch c.Target.Path {
				case "translation":
					p.t = g.value(s.Input, s.Output, k, 3)
				case "rotation":
					p.r = g.value(s.Input, s.Output, k, 4)
				case "scale":
					p.s = g.value(s.Input, s.Output, k, 3)
				}
				out[*c.Target.Node] = p
			}
			return out
		}
		for i := range g.Nodes {
			if !moved[i] {
				continue
			}
			top := true
			for p, ok := parent[i]; ok; p, ok = parent[p] {
				top = top && !moved[p]
			}
			if !top {
				continue
			}
			all := map[int]bool{}
			var walk func(n int)
			walk = func(n int) {
				all[n] = true
				for _, c := range g.Nodes[n].Children {
					walk(c)
				}
			}
			walk(i)
			if w := g.wiper(pilot, all, at); w != nil {
				list = append(list, w)
				for n := range all {
					nodes[n] = true
				}
			}
		}
	}
	return list, nodes
}

func (g *model) wiper(pilot vec, nodes map[int]bool, at func(float64) map[int]pose) *cockpit.Wiper {
	corners := func(nodes map[int]bool, k float64) (p []vec) {
		fs, err := g.faces(pilot, 0, true, true, nil, posed{move: at(k), pick: nodes})
		if err != nil {
			return nil
		}
		for _, f := range fs {
			p = append(p, f.p[:]...)
		}
		return p
	}
	first := corners(nodes, 0)
	if len(first) < 12 || len(first) > 60000 {
		return nil
	}
	// The rubber is on the longest part.
	var blade map[int]bool
	var ends [2]int
	long := float32(0)
	for n := range nodes {
		if g.Nodes[n].Mesh == nil {
			continue
		}
		one := map[int]bool{n: true}
		p := corners(one, 0)
		if len(p) == 0 {
			continue
		}
		far := func(from vec) (best int) {
			for i := range p {
				if p[i].Sub(from).Len() > p[best].Sub(from).Len() {
					best = i
				}
			}
			return best
		}
		var mid vec
		for _, q := range p {
			mid = mid.Add(q.Mul(1 / float32(len(p))))
		}
		i := far(mid)
		j := far(p[i])
		// The arm can be as long, but the blade lies further from the hub and so moves further.
		reach := p[i].Sub(p[j]).Len()
		if last := corners(one, 1); len(last) == len(p) {
			reach += min(last[i].Sub(p[i]).Len(), last[j].Sub(p[j]).Len()) * 2
		}
		if reach > long {
			long, blade, ends = reach, one, [2]int{i, j}
		}
	}
	if blade == nil {
		return nil
	}
	abs := func(v float32) float32 { return max(v, -v) }
	w := &cockpit.Wiper{}
	// some animations go there and back
	whole := 1.
	if last, mid := corners(blade, 1), corners(blade, .5); len(last) > ends[0] && len(mid) == len(last) {
		start := corners(blade, 0)
		if last[ends[0]].Sub(start[ends[0]]).Len()+last[ends[1]].Sub(start[ends[1]]).Len() < .3*(mid[ends[0]].Sub(start[ends[0]]).Len()+mid[ends[1]].Sub(start[ends[1]]).Len()) {
			whole = .5
		}
	}
	num, use := map[cell]uint32{}, []int{}
	for i := 0; i < len(first); i += 3 {
		var t [3]uint32
		for c := range 3 {
			p := first[i+c]
			k := cell{int32(math.Round(float64(p[0]) * 1e5)), int32(math.Round(float64(p[1]) * 1e5)), int32(math.Round(float64(p[2]) * 1e5))}
			n, ok := num[k]
			if !ok {
				n = uint32(len(use))
				num[k], use = n, append(use, i+c)
			}
			t[c] = n
		}
		if t[0] != t[1] && t[1] != t[2] && t[0] != t[2] {
			w.T = append(w.T, t)
		}
	}
	travel := float32(0)
	for k := range strokePts {
		share := whole * float64(k) / float64(strokePts-1)
		p, b := corners(nodes, share), corners(blade, share)
		if len(p) != len(first) || len(b) <= max(ends[0], ends[1]) {
			return nil
		}
		if k == 0 && abs(b[ends[0]][0]) > abs(b[ends[1]][0]) {
			ends[0], ends[1] = ends[1], ends[0]
		}
		key := make([]vec, len(use))
		for i, j := range use {
			key[i] = p[j]
		}
		w.Keys = append(w.Keys, key)
		w.Blade = append(w.Blade, [2]vec{b[ends[0]], b[ends[1]]})
		travel = max(travel, b[ends[1]].Sub(w.Blade[0][1]).Len(), b[ends[0]].Sub(w.Blade[0][0]).Len())
	}
	size := w.Blade[0][0].Sub(w.Blade[0][1]).Len()
	mid := w.Blade[strokePts/2][0].Add(w.Blade[strokePts/2][1]).Mul(.5)
	if size < .15 || size > 2 || travel < .15 || mid.Sub(pilot).Len() > 3.5 || mid[2] < pilot[2] {
		return nil
	}
	w.Left = mid[0] > 0
	// The sky lights it from above, seen from below it is dark against it.
	n := make([]vec, len(use))
	for _, t := range w.T {
		p := w.Keys[0]
		f := p[t[1]].Sub(p[t[0]]).Cross(p[t[2]].Sub(p[t[0]])).Mul(-1)
		for _, i := range t {
			n[i] = n[i].Add(f)
		}
	}
	w.Light = make([]uint8, len(use))
	for i := range n {
		up := float64(n[i][1] / max(n[i].Len(), 1e-9))
		w.Light[i] = uint8(255 * math.Pow((.35+.3*up)/1.7, 1/2.2))
	}
	return w
}

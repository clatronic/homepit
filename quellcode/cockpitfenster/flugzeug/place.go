package flugzeug

// Where the eyes go. For the A32NX the places were chosen by hand with the pilot: the front window fills the middle monitor,
// the post stands at the gap to the right one, and the side window fills the left one. For any other aircraft the eye moves
// until its windows lie on the monitors as nearly as possible like those.

import (
	"math"
	"runtime"
	"sync"

	"cockpitfenster/cockpit"
)

// A Sight is what one monitor shows: how high and how wide its picture is, and where it looks to.
type Sight struct {
	Height, Wide float64 // degrees, and width through height
	Turn         float64
}

const thumbHigh = 54

func (s Sight) width() int { return int(thumbHigh*s.Wide + .5) }

// open says for each point of a small picture whether the sky shows there, softened, so that near misses count for something.
func open(m *cockpit.Mesh, v cockpit.View, w int) []float32 {
	px := m.Frame(v, w, thumbHigh, false)
	a := make([]float32, w*thumbHigh)
	for i := range a {
		if px[i*4+3] == 0 {
			a[i] = 1
		}
	}
	for range 2 { // two passes of a small box
		a = soft(a, w, thumbHigh)
	}
	return a
}

func soft(a []float32, w, h int) []float32 {
	const r = 2
	b := make([]float32, len(a))
	for y := range h {
		for x := range w {
			s, n := float32(0), float32(0)
			for k := -r; k <= r; k++ {
				if x+k >= 0 && x+k < w {
					s += a[y*w+x+k]
					n++
				}
			}
			b[y*w+x] = s / n
		}
	}
	for x := range w {
		for y := range h {
			s, n := float32(0), float32(0)
			for k := -r; k <= r; k++ {
				if y+k >= 0 && y+k < h {
					s += b[(y+k)*w+x]
					n++
				}
			}
			a[y*w+x] = s / n
		}
	}
	return a
}

// panes are the windows as they should lie on the monitors, as shares of the picture's width and height.
var panes = map[string][][][2]float64{
	"links":  {{{0, 0}, {.70, 0}, {.965, 1}, {0, 1}}},
	"mitte":  {{{0, 0}, {.47, 0}, {.985, .19}, {.87, .87}, {.70, .93}, {.41, 1}, {.21, 1}, {0, .07}}},
	"rechts": {{{.155, .265}, {.855, .265}, {.64, .79}, {.32, .80}, {0, .92}, {0, .77}}, {{1, .34}, {1, .8}, {.86, .85}, {.725, .82}}},
}

// wished is what open should say.
func wished(panes [][][2]float64, w int) []float32 {
	a := make([]float32, w*thumbHigh)
	for y := range thumbHigh {
		for x := range w {
			px, py := (float64(x)+.5)/float64(w), (float64(y)+.5)/thumbHigh
			for _, p := range panes {
				in := false
				for i, q := range p {
					r := p[(i+1)%len(p)]
					if (q[1] <= py) != (r[1] <= py) && px < q[0]+(py-q[1])/(r[1]-q[1])*(r[0]-q[0]) {
						in = !in
					}
				}
				if in {
					a[y*w+x] = 1
				}
			}
		}
	}
	return soft(soft(a, w, thumbHigh), w, thumbHigh)
}

// unlike is 0 for the same picture. A window where a frame should be is better than a frame in the middle of the view.
func unlike(have, want []float32) (d float64) {
	for i := range have {
		if e := float64(want[i] - have[i]); e > 0 {
			d += e * e * 1.6
		} else {
			d += e * e
		}
	}
	return d / float64(len(have))
}

// Some aircraft have windows that are nothing like those of an airliner. Above this miss the eyes stay where the pilot
// sits and only move so far that a rim of the frame shows all around the view.
const strange = .1

// rim is what such a picture should look like: the sill below, a little of the roof, and a post to the front on the side.
func rim(s Sight, side bool) []float32 {
	w := s.width()
	a := make([]float32, w*thumbHigh)
	for y := range thumbHigh {
		for x := range w {
			if y > thumbHigh*6/100 && y < thumbHigh*82/100 && !(side && x > w*86/100) {
				a[y*w+x] = 1
			}
		}
	}
	return soft(soft(a, w, thumbHigh), w, thumbHigh)
}

type span struct{ from, to, step float64 }

var (
	wide   = [3]span{{-.4, .85, .125}, {-.2, .25, .09}, {-.6, 1.2, .15}}
	seated = [3]span{{-.08, .08, .04}, {-.1, .1, .04}, {-.1, .5, .06}}
)

// place looks for the point, relative to the pilot's eye, from which m looks most like want in all sights.
func place(m *cockpit.Mesh, sights []Sight, want [][]float32, pilot cockpit.View, room [3]span) (best cockpit.View, miss float64) {
	type try struct {
		at   [3]float64
		miss float64
	}
	cost := func(d [3]float64) float64 {
		sum := 0.
		for i, s := range sights {
			v := cockpit.View{X: pilot.X + d[0], Y: pilot.Y + d[1], Z: pilot.Z + d[2], Height: s.Height, Turn: s.Turn}
			sum += unlike(open(m, v, s.width()), want[i])
		}
		// for equal pictures stay near the pilot's seat
		return sum/float64(len(sights)) + .01*(d[0]*d[0]+4*d[1]*d[1]+.5*d[2]*d[2])
	}
	run := func(at [][3]float64) []try {
		out := make([]try, len(at))
		next := make(chan int, len(at))
		for i := range at {
			next <- i
		}
		close(next)
		var wg sync.WaitGroup
		for range runtime.NumCPU() {
			wg.Go(func() {
				for i := range next {
					out[i] = try{at[i], cost(at[i])}
				}
			})
		}
		wg.Wait()
		return out
	}
	var grid [][3]float64
	for x := room[0].from; x <= room[0].to+1e-6; x += room[0].step {
		for y := room[1].from; y <= room[1].to+1e-6; y += room[1].step {
			for z := room[2].from; z <= room[2].to+1e-6; z += room[2].step {
				grid = append(grid, [3]float64{x, y, z})
			}
		}
	}
	all := run(grid)
	var top []try
	for range 4 { // the best few, apart from each other
		b := try{miss: math.Inf(1)}
		for _, t := range all {
			far := true
			for _, o := range top {
				far = far && math.Hypot(t.at[0]-o.at[0], t.at[2]-o.at[2]) > .2
			}
			if far && t.miss < b.miss {
				b = t
			}
		}
		if math.IsInf(b.miss, 1) {
			break
		}
		top = append(top, b)
	}
	end := try{miss: math.Inf(1)}
	for _, t := range top {
		for step := .06; step > .004; step /= 2 {
			for range 6 {
				var near [][3]float64
				for a := range 3 {
					for _, s := range []float64{-step, step} {
						n := t.at
						n[a] = min(max(n[a]+s, room[a].from), room[a].to)
						near = append(near, n)
					}
				}
				old := t.miss
				for _, n := range run(near) {
					if n.miss < t.miss {
						t = n
					}
				}
				if t.miss == old {
					break
				}
			}
		}
		if t.miss < end.miss {
			end = t
		}
	}
	return cockpit.View{X: pilot.X + end.at[0], Y: pilot.Y + end.at[1], Z: pilot.Z + end.at[2]}, end.miss
}

// find does it for the windows of one eye.
func find(m *cockpit.Mesh, sights []Sight, want [][]float32, pilot cockpit.View, side bool) (cockpit.View, bool) {
	v, miss := place(m, sights, want, pilot, wide)
	if miss < strange {
		return v, true
	}
	for i, s := range sights {
		want[i] = rim(s, side)
	}
	v, _ = place(m, sights, want, pilot, seated)
	return v, false
}

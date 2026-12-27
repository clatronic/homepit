// seam looks for points of view where the frames run on from one monitor to the next.
package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sync"

	"cockpitfenster/cockpit"
)

const H = 180

type p struct{ x, y, z, t float64 }

var w = [3]int{H * 16 / 9, H * 43 / 18, H * 16 / 9}

func draw(v p, i int) []byte {
	return cockpit.Plain.Model().Frame(cockpit.View{X: v.x, Y: v.y, Z: v.z, Height: 36, Turn: v.t}, w[i], H, false)
}

func at(pix []byte, w, x, y int) (l, a float64) {
	i := (y*w + x) * 4
	return float64(pix[i+1]) / 255, float64(pix[i+3]) / 255
}

// differ compares the two edges that meet, and where the lines will be a little further on.
func differ(l []byte, lw int, r []byte, rw int) (d float64) {
	for y := range H {
		la, aa := at(l, lw, lw-1, y)
		lb, ab := at(r, rw, 0, y)
		d += 2*math.Abs(aa-ab) + 1.5*math.Abs(la-lb)
		d += .7 * (2 - aa - ab) // the edge of the monitor belongs on a post
	}
	// slopes: following the edge of the glass over the seam, it must not bend much
	edge := func(p []byte, w, x int, top bool) float64 {
		n := 0
		for n < H {
			y := n
			if !top {
				y = H - 1 - n
			}
			if _, a := at(p, w, x, y); a < .5 {
				break
			}
			n++
		}
		return float64(n)
	}
	_ = edge
	return d / H
}

func glass(p []byte) float64 {
	n := 0
	for i := 3; i < len(p); i += 4 {
		if p[i] == 0 {
			n++
		}
	}
	return float64(n) / float64(len(p)/4)
}

func score(v [3]p) (float64, [5]float64) {
	a, b, c := draw(v[0], 0), draw(v[1], 1), draw(v[2], 2)
	s := [5]float64{differ(a, w[0], b, w[1]), differ(b, w[1], c, w[2]), glass(a), glass(b), glass(c)}
	bad := s[0] + s[1]
	for _, g := range s[2:] {
		bad += 2.2 * math.Pow(max(.80-g, 0), 1) * 1.5
	}
	bad += 1.5 * (math.Abs(v[0].y-v[1].y) + math.Abs(v[2].y-v[1].y)) * 5
	return bad, s
}

func main() {
	base := [3]p{}
	for i, k := range []string{"links", "mitte", "rechts"} {
		v := cockpit.Plain.Look(k, cockpit.Usual)
		base[i] = p{v.X, v.Y, v.Z, v.Turn}
	}
	q, s := score(base)
	fmt.Printf("%.3f %.3f start\n", q, s)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for run := range 6 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(run), 5))
			best, bq := base, q
			var bs [5]float64
			cur, cq := base, q
			for n := range 2500 {
				k := 1 - float64(n)/2500
				t := cur
				i := r.IntN(3)
				m := .12*k + .01
				t[i].x += r.NormFloat64() * m
				t[i].z += r.NormFloat64() * m
				t[i].y = min(max(t[i].y+r.NormFloat64()*m*.3, .74), .86)
				t[i].t += r.NormFloat64() * 100 * m
				lo, hi := [3]float64{-85, -34, 5}[i], [3]float64{-38, -5, 45}[i]
				t[i].t = min(max(t[i].t, lo), hi)
				tq, ts := score(t)
				if tq < cq || r.Float64() < math.Exp((cq-tq)/(.05*k+.001)) {
					cur, cq = t, tq
					if tq < bq {
						best, bq, bs = t, tq, ts
					}
				}
			}
			mu.Lock()
			fmt.Printf("%.3f %.2f\n\"", bq, bs)
			for i, v := range best {
				if i > 0 {
					fmt.Print(";")
				}
				fmt.Printf("%.3f,%.3f,%.3f,36,%.1f", v.x, v.y, v.z, v.t)
			}
			fmt.Println("\"")
			mu.Unlock()
		})
	}
	wg.Wait()
}

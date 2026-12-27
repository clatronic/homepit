// Package kopf finds the pilot's head in the pictures of a webcam and tells how far it has moved. Everything stays in the
// memory of this program: no picture is stored or sent anywhere.
package kopf

// The network is YuNet by Shiqi Yu (MIT licence, see LICENSE-YuNet.txt), which finds faces and five points in each, also from the side.

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"io"
	"math"
	"runtime"
	"sync"
)

//go:embed gesicht.bin.gz
var packedNet []byte

// A sheet holds c values for each of its w × h places.
type sheet struct {
	w, h, c int
	v       []float32
}

func (s *sheet) shape(w, h, c int) {
	s.w, s.h, s.c = w, h, c
	if n := w * h * c; cap(s.v) < n {
		s.v = make([]float32, n)
	} else {
		s.v = s.v[:n]
	}
}

// mix is a convolution of 1 × 1: weights for all inputs per output.
type mix struct {
	in, out int
	w, b    []float32
}

// blur is a convolution of 3 × 3 within each channel: nine weights per channel.
type blur struct {
	c    int
	w, b []float32
}

type pair struct {
	mix  mix
	blur blur
	relu bool
}

type network struct {
	first       struct{ w, b []float32 } // 3 × 3 over all of 3 colours to 16, at every second place
	steps       [14]pair                 // backbone and neck
	heads       [4][3]pair               // class, box, object, points, each at three sizes
	tmp         sheet
	s           [14]sheet
	out         [4][3]sheet
	start       sheet
	pool        [4]sheet
	added       [2]sheet
	parallelism int
}

func newNetwork() *network {
	r, err := gzip.NewReader(bytes.NewReader(packedNet))
	if err != nil {
		panic(err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		panic(err)
	}
	take := func(n int) []float32 {
		out := make([]float32, n)
		for i := range out {
			out[i] = half(binary.LittleEndian.Uint16(data[i*2:]))
		}
		data = data[n*2:]
		return out
	}
	n := &network{parallelism: min(max(runtime.NumCPU()/2, 1), 4)}
	n.first.w, n.first.b = take(16*3*9), take(16)
	next := func(in, out int, relu bool) (p pair) {
		p.mix = mix{in, out, take(in * out), take(out)}
		p.blur = blur{out, take(out * 9), take(out)}
		p.relu = relu
		return p
	}
	sizes := [][2]int{{16, 16}, {16, 16}, {16, 32}, {32, 32}, {32, 64}, {64, 64}, {64, 64}, {64, 64}, {64, 64}, {64, 64}, {64, 64}, {64, 64}, {64, 64}, {64, 64}}
	for i, s := range sizes {
		n.steps[i] = next(s[0], s[1], true)
	}
	for k, c := range []int{1, 4, 1, 10} {
		for i := range 3 {
			n.heads[k][i] = next(64, c, false)
		}
	}
	if len(data) != 0 {
		panic("kopf: Netz passt nicht")
	}
	return n
}

func half(v uint16) float32 {
	sign, exp, frac := float32(1), int(v>>10&31), float64(v&1023)
	if v>>15 == 1 {
		sign = -1
	}
	if exp == 0 {
		return sign * float32(math.Ldexp(frac, -24))
	}
	return sign * float32(math.Ldexp(1024+frac, exp-25))
}

func (n *network) rows(h int, f func(y0, y1 int)) {
	if h < 8 || n.parallelism == 1 {
		f(0, h)
		return
	}
	var wg sync.WaitGroup
	for i := range n.parallelism {
		wg.Go(func() { f(h*i/n.parallelism, h*(i+1)/n.parallelism) })
	}
	wg.Wait()
}

// run takes blue, green, red from 0 to 255. Width and height have to be multiples of 32.
func (n *network) run(in *sheet) *[4][3]sheet {
	n.enter(in, &n.start)
	pool := 0
	x := &n.start
	for i := range 11 {
		n.pass(&n.steps[i], x, &n.s[i])
		x = &n.s[i]
		if i == 0 || i == 4 || i == 6 || i == 8 {
			shrink(x, &n.pool[pool])
			x = &n.pool[pool]
			pool++
		}
	}
	large := &n.s[10+1] // the neck: from the coarsest sheet to the finest
	n.pass(&n.steps[11], x, large)
	grow(large, &n.s[8], &n.added[0])
	n.pass(&n.steps[12], &n.added[0], &n.s[12])
	grow(&n.s[12], &n.s[6], &n.added[1])
	n.pass(&n.steps[13], &n.added[1], &n.s[13])
	for k := range 4 {
		for i, from := range []*sheet{&n.s[13], &n.s[12], large} {
			n.pass(&n.heads[k][i], from, &n.out[k][i])
		}
	}
	return &n.out
}

func (n *network) enter(in, out *sheet) {
	out.shape(in.w/2, in.h/2, 16)
	n.rows(out.h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			for x := range out.w {
				to := out.v[(y*out.w+x)*16:][:16]
				copy(to, n.first.b)
				for ky := range 3 {
					sy := y*2 + ky - 1
					if sy < 0 || sy >= in.h {
						continue
					}
					for kx := range 3 {
						sx := x*2 + kx - 1
						if sx < 0 || sx >= in.w {
							continue
						}
						p := in.v[(sy*in.w+sx)*3:][:3]
						for o := range to {
							w := n.first.w[o*27+ky*3+kx:]
							to[o] += p[0]*w[0] + p[1]*w[9] + p[2]*w[18]
						}
					}
				}
				for o := range to {
					to[o] = max(to[o], 0)
				}
			}
		}
	})
}

func (n *network) pass(p *pair, in, out *sheet) {
	mid := &n.tmp
	mid.shape(in.w, in.h, p.mix.out)
	n.rows(in.h, func(y0, y1 int) {
		for i := y0 * in.w; i < y1*in.w; i++ {
			from, to := in.v[i*in.c:][:in.c], mid.v[i*mid.c:][:mid.c]
			for o := range to {
				w := p.mix.w[o*in.c:][:in.c]
				var a, b, c, d float32
				for k := 0; k+3 < len(from) && k+3 < len(w); k += 4 {
					a += from[k] * w[k]
					b += from[k+1] * w[k+1]
					c += from[k+2] * w[k+2]
					d += from[k+3] * w[k+3]
				}
				to[o] = p.mix.b[o] + a + b + c + d
			}
		}
	})
	out.shape(in.w, in.h, p.blur.c)
	n.rows(in.h, func(y0, y1 int) {
		c := out.c
		for y := y0; y < y1; y++ {
			for x := range out.w {
				to := out.v[(y*out.w+x)*c:][:c]
				copy(to, p.blur.b)
				if x > 0 && y > 0 && x < out.w-1 && y < out.h-1 {
					var r [3][]float32
					for k := range r {
						r[k] = mid.v[((y+k-1)*out.w+x-1)*c:][:3*c]
					}
					for o := range to {
						w := p.blur.w[o*9:][:9]
						to[o] += r[0][o]*w[0] + r[0][o+c]*w[1] + r[0][o+2*c]*w[2] +
							r[1][o]*w[3] + r[1][o+c]*w[4] + r[1][o+2*c]*w[5] +
							r[2][o]*w[6] + r[2][o+c]*w[7] + r[2][o+2*c]*w[8]
					}
				} else {
					for ky := -1; ky <= 1; ky++ {
						for kx := -1; kx <= 1; kx++ {
							if y+ky < 0 || y+ky >= out.h || x+kx < 0 || x+kx >= out.w {
								continue
							}
							from := mid.v[((y+ky)*out.w+x+kx)*c:][:c]
							for o := range to {
								to[o] += from[o] * p.blur.w[o*9+(ky+1)*3+kx+1]
							}
						}
					}
				}
				if p.relu {
					for o := range to {
						to[o] = max(to[o], 0)
					}
				}
			}
		}
	})
}

func shrink(in, out *sheet) {
	out.shape(in.w/2, in.h/2, in.c)
	c := in.c
	for y := range out.h {
		for x := range out.w {
			a, b := in.v[(y*2*in.w+x*2)*c:][:2*c], in.v[((y*2+1)*in.w+x*2)*c:][:2*c]
			to := out.v[(y*out.w+x)*c:][:c]
			for o := range to {
				to[o] = max(a[o], a[o+c], b[o], b[o+c])
			}
		}
	}
}

// grow makes a sheet twice as large and adds another one.
func grow(in, add, out *sheet) {
	out.shape(add.w, add.h, add.c)
	c := out.c
	for y := range out.h {
		for x := range out.w {
			from, more := in.v[(y/2*in.w+x/2)*c:][:c], add.v[(y*add.w+x)*c:][:c]
			to := out.v[(y*out.w+x)*c:][:c]
			for o := range to {
				to[o] = from[o] + more[o]
			}
		}
	}
}

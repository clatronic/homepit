// Package cockpit draws the inside of an aircraft around the windows, from any point of view. The model already carries its light.
package cockpit

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"image"
	"io"
	"math"
	"runtime"
	"sync"
)

type Vec [3]float32

func (a Vec) Sub(b Vec) Vec     { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a Vec) Dot(b Vec) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a Vec) Mul(k float32) Vec { return Vec{a[0] * k, a[1] * k, a[2] * k} }
func (a Vec) Add(b Vec) Vec     { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a Vec) Cross(b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (a Vec) Len() float32 { return float32(math.Sqrt(float64(a.Dot(a)))) }

// A Mesh has three corners per triangle in T. Kind picks the paint, Light how bright a corner is, 255 is white.
type Mesh struct {
	Eye   Vec // the eyepoint of the aircraft, in the model's own metres: to the left, up, ahead
	P     []Vec
	Light []uint8
	Kind  []uint8 // per corner point
	T     [][3]uint32
	Paint [][3]float32 // blue, green, red for each kind
	tone  [][256][3]byte
	once  sync.Once
}

// A View is a point of view: metres right of, above and ahead of the eyepoint of the aircraft, as in cameras.cfg. Turn is to
// the right and Height the height of the picture, both in degrees.
type View struct{ X, Y, Z, Height, Turn float64 }

// Made by bake.
//
//go:embed neutral.bin.gz
var packed []byte

// PlainPaint is blue, green and red for the frame, the seal of the panes, the glareshield, the panel and its screens.
var PlainPaint = [][3]float32{{.50, .445, .40}, {.035, .032, .03}, {.115, .105, .10}, {.30, .265, .235}, {.02, .018, .017}}

var plain = sync.OnceValue(func() *Mesh {
	r, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return &Mesh{}
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return &Mesh{}
	}
	m := Unpack(data)
	m.Eye, m.Paint = Eye0, PlainPaint
	return m
})

// Pack keeps the bytes of one kind together, which makes the packed file smaller.
func (m *Mesh) Pack() []byte {
	lo, hi := m.P[0], m.P[0]
	for _, p := range m.P {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
		}
	}
	var out []byte
	le := binary.LittleEndian
	out = le.AppendUint32(out, uint32(len(m.P)))
	out = le.AppendUint32(out, uint32(len(m.T)))
	for a := range 3 {
		out = le.AppendUint32(out, math.Float32bits(lo[a]))
		out = le.AppendUint32(out, math.Float32bits(hi[a]))
	}
	for a := range 3 {
		for _, p := range m.P {
			out = le.AppendUint16(out, uint16(math.Round(float64((p[a]-lo[a])/(hi[a]-lo[a])*65535))))
		}
	}
	out = append(append(out, m.Light...), m.Kind...)
	last := int64(0)
	for _, t := range m.T {
		for _, i := range t {
			out = binary.AppendVarint(out, int64(i)-last)
			last = int64(i)
		}
	}
	return out
}

// Unpack undoes Pack. Eye and Paint are not in there.
func Unpack(d []byte) *Mesh {
	le := binary.LittleEndian
	n, k := int(le.Uint32(d)), int(le.Uint32(d[4:]))
	m := &Mesh{P: make([]Vec, n), T: make([][3]uint32, k)}
	d = d[8:]
	var lo, hi Vec
	for a := range 3 {
		lo[a], hi[a] = math.Float32frombits(le.Uint32(d)), math.Float32frombits(le.Uint32(d[4:]))
		d = d[8:]
	}
	for a := range 3 {
		for i := range m.P {
			m.P[i][a] = lo[a] + float32(le.Uint16(d))/65535*(hi[a]-lo[a])
			d = d[2:]
		}
	}
	m.Light, m.Kind, d = d[:n], d[n:2*n], d[2*n:]
	last := int64(0)
	for i := range m.T {
		for c := range 3 {
			v, used := binary.Varint(d)
			d = d[used:]
			last += v
			m.T[i][c] = uint32(last)
		}
	}
	return m
}

type corner struct{ x, y, w, l float32 } // on the screen; w is one through the distance, l the light times w

type shape struct {
	c    [3]corner
	kind uint8
	id   int32
}

const near = .12

type cam struct{ x, y, z float32 }

func room[T any](old *[]T, n int) []T {
	if cap(*old) < n {
		*old = make([]T, n)
	}
	return (*old)[:n]
}

// Frame draws w × h pixels, blue green red alpha, the colour multiplied by alpha. smooth takes four samples for each pixel.
func (m *Mesh) Frame(v View, w, h int, smooth bool) []byte {
	pix, _ := m.Deep(v, w, h, image.Rectangle{}, smooth)
	return pix
}

// Deep also returns one through the distance of the nearest thing in each pixel of a part, 0 where nothing is.
func (m *Mesh) Deep(v View, w, h int, part image.Rectangle, smooth bool) (pix []byte, near []float32) {
	return m.DeepOn(nil, v, w, h, part, smooth)
}

// A Canvas is memory for a picture that is drawn again and again.
type Canvas struct {
	pix   []byte
	depth []float32
	at    []cam
	list  []shape
	seams [][]seam
}

// DeepOn is Deep on the memory of c. The picture is only valid until the next one is drawn on it. Without smooth the edges
// against the glass are evened out afterwards, which is nearly as good and much faster.
func (m *Mesh) DeepOn(c *Canvas, v View, w, h int, part image.Rectangle, smooth bool) (pix []byte, near []float32) {
	k := 1
	if smooth {
		k = 2
	}
	if k == 2 {
		c = nil // four times as large, that is too much to keep
	}
	big, _, deep := m.draw(c, v, w*k, h*k, image.Rect(0, 0, w*k, h*k), false)
	near = make([]float32, part.Dx()*part.Dy())
	for y := range part.Dy() {
		for x := range part.Dx() {
			i := ((y+part.Min.Y)*w*k + x + part.Min.X) * k
			d := deep[i]
			if k == 2 {
				d = max(d, deep[i+1], deep[i+w*k], deep[i+w*k+1])
			}
			near[y*part.Dx()+x] = d
		}
	}
	if k == 1 {
		if c != nil {
			c.soften(big, w, h)
		}
		return big, near
	}
	out := half4(big, w, h)
	return out, near
}

// half4 makes one pixel of four.
func half4(big []byte, w, h int) []byte {
	out := make([]byte, w*h*4)
	Bands(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			a, b := big[y*2*w*8:], big[(y*2+1)*w*8:]
			for i := range w {
				for c := range 4 {
					p := i*8 + c
					out[(y*w+i)*4+c] = byte((uint(a[p]) + uint(a[p+4]) + uint(b[p]) + uint(b[p+4]) + 2) / 4)
				}
			}
		}
	})
	return out
}

// Bands shares the rows of a picture among the processors.
func Bands(h int, f func(y0, y1 int)) {
	n := runtime.NumCPU()
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { f(h*i/n, h*(i+1)/n) })
	}
	wg.Wait()
}

// Seen returns which triangle each pixel shows, -1 for none.
func (m *Mesh) Seen(v View, w, h int) []int32 {
	_, ids, _ := m.draw(nil, v, w, h, image.Rect(0, 0, w, h), true)
	return ids
}

func tonesOf(paint [][3]float32) [][256][3]byte {
	t := make([][256][3]byte, len(paint))
	for k, p := range paint {
		for l := range 256 {
			for c := range 3 {
				lin := math.Pow(float64(l)/255, 2.2) * 1.7 * float64(p[c])
				t[k][l][c] = byte(255*min(math.Pow(lin, 1/2.2), 1) + .5)
			}
		}
	}
	return t
}

// draw fills one part of a picture of w × h points. depth is one through the distance, 0 where nothing is.
func (m *Mesh) draw(on *Canvas, v View, w, h int, part image.Rectangle, wantIDs bool) (pix []byte, ids []int32, depth []float32) {
	m.once.Do(func() { m.tone = tonesOf(m.Paint) })
	tones := m.tone
	eye := Vec{m.Eye[0] - float32(v.X), m.Eye[1] + float32(v.Y), m.Eye[2] + float32(v.Z)}
	s, c := math.Sincos(v.Turn * math.Pi / 180)
	ahead, right := Vec{float32(-s), 0, float32(c)}, Vec{float32(-c), 0, float32(-s)}
	f := float32(float64(h) / 2 / math.Tan(v.Height*math.Pi/360))
	midX, midY := float32(w)/2-float32(part.Min.X), float32(h)/2-float32(part.Min.Y)
	w, h = part.Dx(), part.Dy()
	if on == nil {
		on = &Canvas{}
	}
	at := room(&on.at, len(m.P))
	for i, p := range m.P {
		d := p.Sub(eye)
		at[i] = cam{d.Dot(right), d[1], d.Dot(ahead)}
	}
	project := func(p cam, l float32) corner {
		q := 1 / p.z
		return corner{midX + p.x*q*f, midY - p.y*q*f, q, l * q}
	}
	shapes := on.list[:0]
	for i, t := range m.T {
		a, b, d := at[t[0]], at[t[1]], at[t[2]]
		if a.z < near && b.z < near && d.z < near {
			continue
		}
		poly := [4]corner{}
		n := 0
		if a.z >= near && b.z >= near && d.z >= near {
			poly[0], poly[1], poly[2], n = project(a, float32(m.Light[t[0]])), project(b, float32(m.Light[t[1]])), project(d, float32(m.Light[t[2]])), 3
		} else {
			for e := range 3 {
				p, q := at[t[e]], at[t[(e+1)%3]]
				lp, lq := float32(m.Light[t[e]]), float32(m.Light[t[(e+1)%3]])
				if p.z >= near {
					poly[n] = project(p, lp)
					n++
				}
				if (p.z >= near) != (q.z >= near) {
					k := (near - p.z) / (q.z - p.z)
					poly[n] = project(cam{p.x + (q.x-p.x)*k, p.y + (q.y-p.y)*k, near}, lp+(lq-lp)*k)
					n++
				}
			}
		}
		for e := 2; e < n; e++ {
			p, q, r := poly[0], poly[e-1], poly[e]
			// The faces of this model show their back, see tools of the monitor module.
			if (q.x-p.x)*(r.y-p.y)-(r.x-p.x)*(q.y-p.y) <= 0 {
				continue
			}
			if max(p.x, q.x, r.x) < 0 || min(p.x, q.x, r.x) > float32(w) || max(p.y, q.y, r.y) < 0 || min(p.y, q.y, r.y) > float32(h) {
				continue
			}
			shapes = append(shapes, shape{[3]corner{p, q, r}, m.Kind[t[0]], int32(i)})
		}
	}
	on.list = shapes
	depth = room(&on.depth, w*h)
	if wantIDs {
		ids = make([]int32, w*h)
		for i := range ids {
			ids[i] = -1
		}
	} else {
		pix = room(&on.pix, w*h*4)
	}
	Bands(h, func(y0, y1 int) {
		clear(depth[y0*w : y1*w])
		if pix != nil {
			clear(pix[y0*w*4 : y1*w*4])
		}
		for i := range shapes {
			g := &shapes[i]
			p, q, r := g.c[0], g.c[1], g.c[2]
			top, end := max(int(math.Ceil(float64(min(p.y, q.y, r.y)-.5))), y0), min(int(math.Floor(float64(max(p.y, q.y, r.y)-.5))), y1-1)
			if top > end {
				continue
			}
			area := float64(q.x-p.x)*float64(r.y-p.y) - float64(r.x-p.x)*float64(q.y-p.y)
			if area < 1e-9 {
				continue
			}
			// weights grow evenly along a line
			bx, cx := -float64(r.y-p.y)/area, float64(q.y-p.y)/area
			bx = -bx
			cx = -cx
			tone := &tones[g.kind]
			for y := top; y <= end; y++ {
				fy := float64(y) + .5
				lo, hi := math.Inf(1), math.Inf(-1)
				for e := range 3 {
					a, b := g.c[e], g.c[(e+1)%3]
					if (float64(a.y) <= fy) == (float64(b.y) <= fy) {
						continue
					}
					if a.y > b.y { // the same sum for both neighbours, or there would be gaps
						a, b = b, a
					}
					x := float64(a.x) + (fy-float64(a.y))*(float64(b.x)-float64(a.x))/(float64(b.y)-float64(a.y))
					lo, hi = min(lo, x), max(hi, x)
				}
				if hi < 0 || lo > float64(w) || lo > hi {
					continue
				}
				x0, x1 := max(int(math.Ceil(lo-.5)), 0), min(int(math.Ceil(hi-.5)), w)
				dx, dy := float64(x0)+.5-float64(p.x), fy-float64(p.y)
				kb := (dx*float64(r.y-p.y) - dy*float64(r.x-p.x)) / area
				kc := (dy*float64(q.x-p.x) - dx*float64(q.y-p.y)) / area
				wv := float64(p.w) + kb*float64(q.w-p.w) + kc*float64(r.w-p.w)
				lv := float64(p.l) + kb*float64(q.l-p.l) + kc*float64(r.l-p.l)
				ws := bx*float64(q.w-p.w) + cx*float64(r.w-p.w)
				ls := bx*float64(q.l-p.l) + cx*float64(r.l-p.l)
				for x := x0; x < x1; x++ {
					j := y*w + x
					if float32(wv) > depth[j] {
						depth[j] = float32(wv)
						if wantIDs {
							ids[j] = g.id
						} else {
							l := min(max(int(lv/wv+.5), 0), 255)
							n := &tone[l]
							pix[j*4], pix[j*4+1], pix[j*4+2], pix[j*4+3] = n[0], n[1], n[2], 255
						}
					}
					wv += ws
					lv += ls
				}
			}
		}
	})
	return pix, ids, depth
}

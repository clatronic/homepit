package cockpit

import (
	"image"
	"math"
)

// A Wiper moves over a front window. Keys are its corners at even steps, from its place of rest to the end of a stroke, and
// Blade the two ends of the rubber at the same steps.
type Wiper struct {
	Left  bool // the captain's
	Keys  [][]Vec
	Blade [][2]Vec
	T     [][3]uint32
	Light []uint8
}

var wiperPaint = [][3]float32{{.055, .05, .05}}

func (w *Wiper) between(at float64) (i int, k float32) {
	at = min(max(at, 0), 1) * float64(len(w.Keys)-1)
	i = min(int(at), len(w.Keys)-2)
	return i, float32(at - float64(i))
}

// Draw returns the wiper alone at a point of its stroke, 0 to 1: a part of a picture of width × height, its pixels as in
// Frame, and one through its distance.
func (w *Wiper) Draw(eye Vec, v View, at float64, width, height int) (part image.Rectangle, pix []byte, near float32) {
	m := w.mesh(eye, at)
	part, near = m.box(v, width, height)
	if part.Empty() {
		return part, nil, 0
	}
	big, _, _ := m.draw(nil, v, width*2, height*2, image.Rect(part.Min.X*2, part.Min.Y*2, part.Max.X*2, part.Max.Y*2), false)
	return part, half4(big, part.Dx(), part.Dy()), near
}

// box is the part of the picture that a small mesh covers, empty if some of it is beside or behind the eye.
func (m *Mesh) box(v View, w, h int) (part image.Rectangle, near float32) {
	x0, y0, x1, y1, sum := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1), 0.
	for _, p := range m.P {
		x, y, q, ok := m.Eye.spot(p, v, w, h)
		if !ok {
			return image.Rectangle{}, 0
		}
		x0, y0, x1, y1, sum = min(x0, x), min(y0, y), max(x1, x), max(y1, y), sum+q
	}
	if x1 < -1 || y1 < -1 || x0 > float64(w+1) || y0 > float64(h+1) { // also keeps the numbers small
		return image.Rectangle{}, 0
	}
	return image.Rect(int(max(x0, 0))-1, int(max(y0, 0))-1, int(min(x1, float64(w)))+2, int(min(y1, float64(h)))+2).Intersect(image.Rect(0, 0, w, h)), float32(sum / float64(len(m.P)))
}

// spot is where a point of the model lies in the picture, and one through its distance.
func (eye Vec) spot(p Vec, v View, w, h int) (x, y, q float64, ok bool) {
	d := p.Sub(Vec{eye[0] - float32(v.X), eye[1] + float32(v.Y), eye[2] + float32(v.Z)})
	s, c := math.Sincos(v.Turn * math.Pi / 180)
	ahead := float64(d[2])*c - float64(d[0])*s
	if ahead < near {
		return 0, 0, 0, false
	}
	f := float64(h) / 2 / math.Tan(v.Height*math.Pi/360) / ahead
	return float64(w)/2 + (-float64(d[0])*c-float64(d[2])*s)*f, float64(h)/2 - float64(d[1])*f, 1 / ahead, true
}

// Rubber is the line of the blade in the picture.
func (w *Wiper) Rubber(eye Vec, v View, at float64, width, height int) (line [2][2]float64, ok bool) {
	i, k := w.between(at)
	for e := range 2 {
		x, y, _, in := eye.spot(w.Blade[i][e].Mul(1-k).Add(w.Blade[i+1][e].Mul(k)), v, width, height)
		if !in {
			return line, false
		}
		line[e] = [2]float64{x, y}
	}
	return line, true
}

// Box is the part of the picture that Draw would fill.
func (w *Wiper) Box(eye Vec, v View, at float64, width, height int) (image.Rectangle, float32) {
	return w.mesh(eye, at).box(v, width, height)
}

func (w *Wiper) mesh(eye Vec, at float64) *Mesh {
	i, k := w.between(at)
	m := &Mesh{Eye: eye, P: make([]Vec, len(w.Keys[i])), T: w.T, Light: w.Light, Kind: make([]byte, len(w.Light)), Paint: wiperPaint}
	for j, p := range w.Keys[i] {
		m.P[j] = p.Mul(1 - k).Add(w.Keys[i+1][j].Mul(k))
	}
	return m
}

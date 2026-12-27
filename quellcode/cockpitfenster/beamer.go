package main

// Projectors: canvases are larger and further away than monitors, a projector needs a picture to be aligned with, and it
// may light up more than the canvas.

import (
	"errors"
	"image"
	"math"
)

// Kinds of a desk. Without one it is made of monitors.
const (
	kindOne    = "eine"    // one projector, one flat canvas
	kindAngled = "winkel"  // each projector has a flat canvas of its own, the outer ones turned towards the pilot
	kindWall   = "wand"    // several projectors side by side on one flat wall, a single monitor for Windows
	kindSlant  = "schraeg" // the canvas is not square to the pilot's view, the projector's corners make up for that
)

var kinds = []string{"", kindOne, kindAngled, kindWall, kindSlant}

// A cover is how much of the picture stays black at each edge, in percent.
type cover struct{ Left, Top, Right, Bottom float64 }

const mostCover = 15

func (c cover) check() bool {
	for _, v := range []float64{c.Left, c.Top, c.Right, c.Bottom} {
		if !(v >= 0 && v <= mostCover) {
			return false
		}
	}
	return true
}

// strips are the black parts of a picture of this size.
func (c cover) strips(w, h int) (out []image.Rectangle) {
	px := func(v float64, of int) int { return int(math.Round(v * float64(of) / 100)) }
	l, t, r, b := px(c.Left, w), px(c.Top, h), px(c.Right, w), px(c.Bottom, h)
	for _, s := range []image.Rectangle{image.Rect(0, 0, w, t), image.Rect(0, h-b, w, h), image.Rect(0, t, l, h-b), image.Rect(w-r, t, w, h-b)} {
		if !s.Empty() {
			out = append(out, s)
		}
	}
	return out
}

// Limits of flyPad Remote, which knows monitors only.
const flyInchLeast, flyInchMost, flyFarLeast, flyFarMost = 10, 100, 30, 300

// smaller is the same desk as a model that flyPad Remote accepts. All angles stay as they are.
func (d desk) smaller() (desk, error) {
	k := min(1, flyFarMost/d.Distance)
	for _, s := range d.screens() {
		if s.Name != "" {
			k = min(k, flyInchMost/s.Inch)
		}
	}
	d.Distance *= k
	d.Gap *= k
	least := math.Inf(1)
	for _, s := range []*screen{&d.FarLeft, &d.Left, &d.Middle, &d.Right, &d.FarRight} {
		if s.Name != "" {
			s.Inch *= k
			least = min(least, s.Inch)
		}
	}
	if d.Distance < flyFarLeast || least < flyInchLeast {
		return d, errors.New("Bildbreite und Abstand passen nicht zusammen. Prüfe, ob beides in Zentimetern eingetragen ist.")
	}
	return d, nil
}

// drawTest fills a picture with what a projector is aligned with: squares, a frame at the very edge, a circle that must be
// round, and a line at half height that runs on over all canvases.
func drawTest(px []byte, w, h int, c cover) {
	fill := func(r image.Rectangle, col [3]byte) { // red, green, blue
		r = r.Intersect(image.Rect(0, 0, w, h))
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				i := (y*w + x) * 4
				px[i], px[i+1], px[i+2], px[i+3] = col[2], col[1], col[0], 255
			}
		}
	}
	ground, line, pick, white := [3]byte{0x17, 0x1e, 0x2b}, [3]byte{0x5b, 0x70, 0x99}, [3]byte{0x7f, 0xd5, 0xff}, [3]byte{255, 255, 255}
	fill(image.Rect(0, 0, w, h), ground)
	thin, bold, cell := max(h/540, 1), max(h/180, 2), float64(h)/10
	for n := -int(float64(w) / 2 / cell); float64(n)*cell <= float64(w)/2; n++ { // squares, counted from the middle
		x := w/2 + int(math.Round(float64(n)*cell))
		fill(image.Rect(x-thin, 0, x+thin, h), line)
	}
	for n := -5; n <= 5; n++ {
		y := h/2 + int(math.Round(float64(n)*cell))
		fill(image.Rect(0, y-thin, w, y+thin), line)
	}
	radius := 3 * cell
	for y := max(h/2-int(radius)-bold, 0); y < min(h/2+int(radius)+bold, h); y++ {
		for x := max(w/2-int(radius)-bold, 0); x < min(w/2+int(radius)+bold, w); x++ {
			if math.Abs(math.Hypot(float64(x-w/2), float64(y-h/2))-radius) < float64(bold)/2 {
				fill(image.Rect(x, y, x+1, y+1), white)
			}
		}
	}
	fill(image.Rect(0, h/2-bold/2, w, h/2-bold/2+bold), pick)
	fill(image.Rect(w/2-bold/2, 0, w/2-bold/2+bold, h), pick)
	// The frame lies within what stays visible.
	in := image.Rect(0, 0, w, h)
	for _, s := range c.strips(w, h) {
		fill(s, [3]byte{})
		switch {
		case s.Dx() == w && s.Min.Y == 0:
			in.Min.Y = s.Max.Y
		case s.Dx() == w:
			in.Max.Y = s.Min.Y
		case s.Min.X == 0:
			in.Min.X = s.Max.X
		default:
			in.Max.X = s.Min.X
		}
	}
	for _, r := range []image.Rectangle{{in.Min, image.Pt(in.Max.X, in.Min.Y+bold)}, {image.Pt(in.Min.X, in.Max.Y-bold), in.Max}, {in.Min, image.Pt(in.Min.X+bold, in.Max.Y)}, {image.Pt(in.Max.X-bold, in.Min.Y), in.Max}} {
		fill(r, white)
	}
}

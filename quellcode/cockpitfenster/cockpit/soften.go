package cockpit

import "math"

// A seam is a pixel at the edge of the glass, and how much of it the frame covers.
type seam struct {
	at, from int32 // the pixel, and the one beside it that has the frame's colour
	cover    float32
}

const longest = 48 // steps longer than that need no more care

// soften evens out the steps along the edges between the frame and the glass. A straight edge makes steps of a certain length,
// so the length on both sides tells where it really runs. Every pixel is either covered or free before that.
func (c *Canvas) soften(pix []byte, w, h int) {
	full := func(x, y int) bool { return pix[(y*w+x)*4+3] != 0 }
	c.fill(pix, w, h)
	const rows = 32
	n := (h + rows - 1) / rows
	if len(c.seams) < n {
		c.seams = make([][]seam, n)
	}
	// Edge between a pixel and its neighbour across. u runs along the edge.
	walk := func(list []seam, u, limit int, inside, beyond func(u int) bool, spot func(u int, out bool) int32) []seam {
		same := func(u int) bool { return u >= 0 && u < limit && inside(u) && !beyond(u) }
		// only the parts of the step that lie near to this pixel matter
		a, b := 1, 1
		for a <= longest && same(u-a) {
			a++
		}
		for b <= longest && same(u+b) {
			b++
		}
		// what the edge does at the two ends: +1 it goes out, -1 it goes in, 0 it ends elsewhere
		way := func(u, d int) float64 {
			switch {
			case d > longest || u < 0 || u >= limit:
				return 0
			case beyond(u):
				return 1
			default:
				return -1
			}
		}
		l, r := way(u-a, a), way(u+b, b)
		long := float64(a + b - 1)
		// The edge runs from l/2 at one end to r/2 at the other. If both go the same way it bends in the middle.
		pos := (float64(a) - .5) / long
		var e float64
		if l*r < 0 {
			e = (l + (r-l)*pos) / 2
		} else if pos < .5 {
			e = l * (.5 - pos)
		} else {
			e = r * (pos - .5)
		}
		if e > .02 { // covers some of the free pixel
			list = append(list, seam{spot(u, true), spot(u, false), float32(e)})
		} else if e < -.02 { // leaves some of its own free
			list = append(list, seam{spot(u, false), spot(u, false), float32(1 + e)})
		}
		return list
	}
	Bands(n, func(b0, b1 int) {
		for b := b0; b < b1; b++ {
			list := c.seams[b][:0]
			for y := b * rows; y < min((b+1)*rows, h); y++ {
				line := pix[y*w*4:][:w*4]
				below := line
				if y+1 < h {
					below = pix[(y+1)*w*4:][:w*4]
				}
				for x := range w {
					i := x*4 + 3
					if line[i] == below[i] && (x+1 == w || line[i] == line[i+4]) {
						continue
					}
					f := full(x, y)
					if x+1 < w && f != full(x+1, y) && steep(full, x, y, w, h) {
						in, out := x, x+1
						if !f {
							in, out = out, in
						}
						list = walk(list, y, h, func(u int) bool { return full(in, u) }, func(u int) bool { return full(out, u) }, func(u int, o bool) int32 {
							if o {
								return int32(u*w + out)
							}
							return int32(u*w + in)
						})
					}
					if y+1 < h && f != full(x, y+1) && !steep(full, x, y, w, h) {
						in, out := y, y+1
						if !f {
							in, out = out, in
						}
						list = walk(list, x, w, func(u int) bool { return full(u, in) }, func(u int) bool { return full(u, out) }, func(u int, o bool) int32 {
							if o {
								return int32(out*w + u)
							}
							return int32(in*w + u)
						})
					}
				}
			}
			c.seams[b] = list
		}
	})
	for _, list := range c.seams[:n] {
		for _, s := range list {
			to, from := pix[s.at*4:][:4], pix[s.from*4:][:4]
			if s.at != s.from && to[3] != 0 { // two edges meet here
				continue
			}
			col := [3]byte{from[0], from[1], from[2]}
			if from[3] != 255 && from[3] != 0 { // it was already thinned out itself
				for i := range col {
					col[i] = byte(min(int(col[i])*255/int(from[3]), 255))
				}
			}
			k := float64(s.cover)
			for i := range 3 {
				to[i] = byte(math.Round(float64(col[i]) * k))
			}
			to[3] = byte(math.Round(255 * k))
		}
	}
}

// fill closes gaps of one pixel, where the glass shines through between two thin parts of the frame.
func (c *Canvas) fill(pix []byte, w, h int) {
	Bands(h, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			line := pix[y*w*4:][:w*4]
			for i := 7; i+4 < len(line); i += 4 {
				if line[i] == 0 && line[i-4] != 0 && line[i+4] != 0 {
					copy(line[i-3:i+1], line[i-7:i-3])
				}
			}
			if y == y0 || y+1 >= y1 { // the next rows belong to somebody else
				continue
			}
			above, below := pix[(y-1)*w*4:][:w*4], pix[(y+1)*w*4:][:w*4]
			for i := 3; i < len(line); i += 4 {
				if line[i] == 0 && above[i] != 0 && below[i] != 0 {
					copy(line[i-3:i+1], above[i-3:i+1])
				}
			}
		}
	})
}

// steep tells whether the edge at this pixel runs up rather than across.
func steep(full func(x, y int) bool, x, y, w, h int) bool {
	gx, gy := 0, 0
	for d := -2; d <= 2; d++ {
		for e := range 3 {
			at := func(px, py int) int {
				if full(min(max(px, 0), w-1), min(max(py, 0), h-1)) {
					return 1
				}
				return 0
			}
			gx += at(x+1+e, y+d) - at(x-e, y+d)
			gy += at(x+d, y+1+e) - at(x+d, y-e)
		}
	}
	return max(gx, -gx) >= max(gy, -gy)
}

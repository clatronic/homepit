package flugzeug

// The colours of an aircraft's textures. Only the mean colour of each block of 4 × 4 points matters here: the frames are
// painted face by face, and this way the pattern inside a block need not be known.

import (
	"encoding/binary"
	"errors"
	"math"
)

type texture struct {
	w, h int // in blocks
	px   [][3]float32
}

var linear = func() (t [256]float32) {
	for i := range t {
		v := float64(i) / 255
		if v <= .04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+.055)/1.055, 2.4)
		}
		t[i] = float32(v)
	}
	return t
}()

func (t *texture) at(u, v float32) [3]float32 {
	wrap := func(f float32, n int) int {
		f -= float32(math.Floor(float64(f)))
		return min(max(int(f*float32(n)), 0), n-1)
	}
	return t.px[wrap(v, t.h)*t.w+wrap(u, t.w)]
}

// readDDS takes the first level that is no larger than 1024 points.
func readDDS(d []byte) (*texture, error) {
	le := binary.LittleEndian
	if len(d) < 128 || string(d[:4]) != "DDS " {
		return nil, errors.New("no DDS file")
	}
	h, w, levels := int(le.Uint32(d[12:])), int(le.Uint32(d[16:])), max(int(le.Uint32(d[28:])), 1)
	if w < 1 || h < 1 || w > 16384 || h > 16384 || levels > 15 {
		return nil, errors.New("odd size")
	}
	var block func([]byte) [4]float32
	size, at := 16, 128
	switch four := string(d[84:88]); four {
	case "DXT1":
		block, size = bc1, 8
	case "DXT3", "DXT5":
		block = func(b []byte) [4]float32 { return bc1(b[8:]) }
	case "DX10":
		if len(d) < 148 {
			return nil, errors.New("cut off")
		}
		at = 148
		switch f := le.Uint32(d[128:]); f {
		case 70, 71, 72:
			block, size = bc1, 8
		case 73, 74, 75, 76, 77, 78:
			block = func(b []byte) [4]float32 { return bc1(b[8:]) }
		case 97, 98, 99:
			block = bc7
		case 27, 28, 29, 87, 90, 91:
			return plain(d[at:], w, h, f >= 87)
		default:
			return nil, errors.New("unknown format")
		}
	default:
		if le.Uint32(d[88:]) == 32 {
			return plain(d[at:], w, h, le.Uint32(d[92:]) == 0xff0000)
		}
		return nil, errors.New("unknown format")
	}
	for ; levels > 1 && max(w, h) > 1024; levels-- {
		at += (w + 3) / 4 * ((h + 3) / 4) * size
		w, h = max(w/2, 1), max(h/2, 1)
	}
	t := &texture{w: (w + 3) / 4, h: (h + 3) / 4}
	if len(d) < at+t.w*t.h*size {
		return nil, errors.New("cut off")
	}
	t.px = make([][3]float32, t.w*t.h)
	for i := range t.px {
		c := block(d[at+i*size : at+(i+1)*size])
		for k := range 3 {
			t.px[i][k] = linear[uint8(min(max(c[k], 0), 255))]
		}
	}
	return t, nil
}

func plain(d []byte, w, h int, blueFirst bool) (*texture, error) {
	if len(d) < w*h*4 {
		return nil, errors.New("cut off")
	}
	t := &texture{w: (w + 3) / 4, h: (h + 3) / 4}
	t.px = make([][3]float32, t.w*t.h)
	for i := range t.px {
		p := d[(min(i/t.w*4+1, h-1)*w+min(i%t.w*4+1, w-1))*4:]
		for k := range 3 {
			from := k
			if blueFirst {
				from = 2 - k
			}
			t.px[i][k] = linear[p[from]]
		}
	}
	return t, nil
}

func bc1(b []byte) (c [4]float32) {
	x, y, idx := binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint16(b[2:]), binary.LittleEndian.Uint32(b[4:])
	open := func(v uint16) [3]float32 {
		return [3]float32{float32(v>>11) * 255 / 31, float32(v>>5&63) * 255 / 63, float32(v&31) * 255 / 31}
	}
	share := [4]float32{0, 1, 1. / 3, 2. / 3}
	if x <= y {
		share = [4]float32{0, 1, .5, .5}
	}
	k := float32(0)
	for i := range 16 {
		k += share[idx>>(2*i)&3] / 16
	}
	p, q := open(x), open(y)
	for i := range 3 {
		c[i] = p[i] + (q[i]-p[i])*k
	}
	return c
}

type bits struct {
	b  []byte
	at int
}

func (r *bits) take(n int) (v int) {
	for i := range n {
		v |= int(r.b[r.at>>3]>>(r.at&7)&1) << i
		r.at++
	}
	return v
}

// subsets, partition bits, rotation, selector, colour, alpha, one p bit per end, one per subset, index bits, second index bits
var bc7modes = [8][10]int{{3, 4, 0, 0, 4, 0, 1, 0, 3, 0}, {2, 6, 0, 0, 6, 0, 0, 1, 3, 0}, {3, 6, 0, 0, 5, 0, 0, 0, 2, 0}, {2, 6, 0, 0, 7, 0, 1, 0, 2, 0},
	{1, 0, 2, 1, 5, 6, 0, 0, 2, 3}, {1, 0, 2, 0, 7, 8, 0, 0, 2, 2}, {1, 0, 0, 0, 7, 7, 1, 0, 4, 0}, {2, 6, 0, 0, 5, 5, 1, 0, 2, 0}}

func bc7(b []byte) (c [4]float32) {
	r := &bits{b: b}
	mode := 0
	for mode < 8 && r.take(1) == 0 {
		mode++
	}
	if mode == 8 {
		return c
	}
	m := bc7modes[mode]
	r.take(m[1])
	turn, sel := r.take(m[2]), r.take(m[3])
	var e [6][4]int
	for ch := range 4 {
		n := m[4]
		if ch == 3 {
			n = m[5]
		}
		for i := range m[0] * 2 {
			e[i][ch] = r.take(n)
		}
	}
	p := [6]int{}
	for i := range m[0] * 2 {
		if m[6] == 1 {
			p[i] = r.take(1)
		} else if m[7] == 1 && i%2 == 0 {
			p[i] = r.take(1)
			p[i+1] = p[i]
		}
	}
	extra := m[6] | m[7]
	var f [6][4]float32
	for i := range m[0] * 2 {
		for ch := range 4 {
			n := m[4]
			if ch == 3 {
				n = m[5]
			}
			if n == 0 {
				f[i][ch] = 255
				continue
			}
			v := e[i][ch]
			if extra == 1 {
				v, n = v<<1|p[i], n+1
			}
			f[i][ch] = float32(v) * 255 / float32(int(1)<<n-1)
		}
	}
	mean := func(n int) (k float32) {
		if n == 0 {
			return 0
		}
		for i := range 16 {
			w := n
			if i == 0 {
				w--
			}
			k += float32(r.take(w)) / float32(int(1)<<n-1) / 16
		}
		return k
	}
	if m[0] == 1 {
		k := mean(m[8])
		a := k
		if m[9] > 0 {
			a = mean(m[9])
			if sel == 1 {
				k, a = a, k
			}
		}
		for ch := range 4 {
			s := k
			if ch == 3 {
				s = a
			}
			c[ch] = f[0][ch] + (f[1][ch]-f[0][ch])*s
		}
		if turn > 0 {
			c[3], c[turn-1] = c[turn-1], c[3]
		}
		return c
	}
	for i := range m[0] * 2 {
		for ch := range 4 {
			c[ch] += f[i][ch] / float32(m[0]*2)
		}
	}
	return c
}

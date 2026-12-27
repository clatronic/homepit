package main

import (
	"math"
	"testing"
)

func beamDesk() desk {
	d := suggest(threeWide, nil, nil)
	d.Kind, d.Distance, d.Gap, d.Closer = kindAngled, 250, 0, 9
	for _, s := range []*screen{&d.Left, &d.Middle, &d.Right} {
		s.W, s.H, s.Inch = 1920, 1080, math.Hypot(300, 300*9./16)/2.54
	}
	return d
}

func TestCanvases(t *testing.T) {
	d := beamDesk()
	if err := d.check(); err != nil {
		t.Fatal(err)
	}
	p := d.plan()
	// Life-size: what the simulator shows is as high as the canvas is from the seat, and the canvases join at the edges.
	if math.Abs(p.Height-p.Life) > .1 || math.Abs(p.Right-4*math.Atan(150./250)*90/math.Pi) > .15 {
		t.Errorf("%+v", p)
	}
	// flyPad Remote gets a model of it with the same angles.
	s, err := d.smaller()
	if err != nil || s.Distance > 300 || s.Middle.Inch > 100.001 || s.Left.Inch < 10 {
		t.Fatal(s, err)
	}
	if q := s.plan(); math.Abs(q.Height-p.Height) > 1e-6 || math.Abs(q.Right-p.Right) > 1e-6 || q.SetLeft != p.SetLeft {
		t.Errorf("%+v is not %+v", q, p)
	}
	if d.Middle.Inch < 100 {
		t.Error("the model has changed the desk itself")
	}
	if d.Kind = ""; d.check() == nil {
		t.Error("a monitor of 135 inches")
	}
	d.Kind = kindWall
	d.Left, d.Right, d.Middle.W = screen{}, screen{}, 5760
	if err := d.check(); err != nil {
		t.Error(err)
	}
	d.Distance = 1500
	d.Middle.Inch = 25
	if d.check() == nil {
		t.Error("inches for centimetres")
	}
	d = beamDesk()
	d.Middle.Cover.Top = 16
	if d.check() == nil {
		t.Error("too much is black")
	}
	d.Middle.Cover.Top = math.NaN()
	if d.check() == nil {
		t.Error("not a number")
	}
}

func TestCoverStrips(t *testing.T) {
	c := cover{Left: 10, Top: 5, Bottom: 5}
	n := 0
	for i, a := range c.strips(1000, 500) {
		n += a.Dx() * a.Dy()
		for _, b := range c.strips(1000, 500)[:i] {
			if a.Overlaps(b) {
				t.Error(a, b)
			}
		}
	}
	if n != 2*25*1000+100*450 || len(cover{}.strips(1000, 500)) != 0 {
		t.Error(n)
	}
}

func TestTestPicture(t *testing.T) {
	const w, h = 1920, 1080
	px := make([]byte, w*h*4)
	drawTest(px, w, h, cover{Left: 10})
	at := func(x, y int) [3]byte { i := (y*w + x) * 4; return [3]byte{px[i+2], px[i+1], px[i]} }
	if at(100, 300) != [3]byte{} || at(193, 300) != [3]byte{255, 255, 255} || at(1919, 1079) != [3]byte{255, 255, 255} || at(700, 540) != [3]byte{0x7f, 0xd5, 0xff} {
		t.Error(at(100, 300), at(193, 300), at(1919, 1079), at(700, 540))
	}
	for i := 3; i < len(px); i += 4 {
		if px[i] != 255 {
			t.Fatal("the simulator shines through")
		}
	}
}

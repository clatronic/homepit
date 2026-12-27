package main

import (
	"math"
	"testing"
)

var threeWide = []display{{Name: `\\.\DISPLAY1`, W: 3440, H: 1440, Inch: 34, Main: true, Model: "A"}, {Name: `\\.\DISPLAY2`, X: -1920, W: 1920, H: 1080, Inch: 32, Model: "B"}, {Name: `\\.\DISPLAY3`, X: 3440, W: 1920, H: 1080, Inch: 28, Model: "C"}}

func TestPlan(t *testing.T) {
	d := suggest(threeWide, nil, nil)
	if d.Left.Name != `\\.\DISPLAY2` || d.Right.Inch != 28 || d.check() != nil || !d.fits(threeWide) {
		t.Fatalf("%+v", d)
	}
	p := d.plan()
	// Measured in the simulator with this desk.
	if math.Abs(p.Height-29.4) > .4 || math.Abs(p.Zoom-.173) > .003 || math.Abs(p.Right-57.5) > 1 || math.Abs(p.Right/p.SetRight-.7085) > .01 {
		t.Fatalf("%+v", p)
	}
	// Another monitor at the same socket has to be set up again, and only its size is asked for anew.
	d.Left.Inch, d.Right.Inch, d.Distance = 27, 27.5, 82
	other := append([]display{}, threeWide...)
	other[1].Model, other[1].Inch = "D", 25
	if d.fits(other) {
		t.Fatal("not noticed")
	}
	if n := suggest(other, nil, &d); n.Left.Inch != 25 || n.Right.Inch != 27.5 || n.Distance != 82 {
		t.Fatalf("%+v", n)
	}
	d.Right.Name = d.Left.Name
	if d.check() == nil {
		t.Fatal("twice the same")
	}
	for _, far := range []float64{30, 70, 300} {
		for _, inch := range []float64{10, 27, 49, 100} {
			for _, closer := range []float64{-50, 0, 50} {
				d := suggest(threeWide, nil, nil)
				d.Middle.Inch, d.Distance, d.Closer = inch, far, closer
				if p := d.plan(); !(p.Height >= 17.9 && p.Height <= 62.1) || p.Zoom < .08 || p.Zoom > .5 || p.SetRight > 180 || !(p.Right > 20) {
					t.Errorf("%v %v %v: %+v", far, inch, closer, p)
				}
			}
		}
	}
}

func TestSuggest(t *testing.T) {
	mid := display{Name: "A", W: 3440, H: 1440, Main: true}
	l, r := display{Name: "C", X: -1920, W: 1920, H: 1080}, display{Name: "B", X: 3440, W: 1920, H: 1080}
	d := suggest([]display{mid, r, l}, map[string]string{"links": "B", "mitte": "A", "rechts": "C"}, nil) // names of other monitors
	if d.Left.Name != "C" || d.Right.Name != "B" {
		t.Fatal(d)
	}
}

func TestDropBlack(t *testing.T) {
	day, black := scene{tone{.8, .8, .8}, tone{.3, .3, .3}}, scene{}
	s := map[string]scene{"links": black, "mitte": day, "rechts": black}
	if dropBlack(s); len(s) != 1 {
		t.Fatal(s)
	}
	s = map[string]scene{"links": black, "mitte": {tone{.05, .05, .05}, black.ground}}
	if dropBlack(s); len(s) != 2 {
		t.Fatal(s)
	}
}

func TestUpright(t *testing.T) {
	d := desk{Distance: 80, Middle: screen{Name: "A", W: 2560, H: 1440, Inch: 27}, Right: screen{Name: "B", W: 1440, H: 3440, Inch: 34}}
	if err := d.check(); err != nil { // a very wide monitor may stand upright
		t.Error(err)
	}
	d.Right.W = 700
	if d.check() == nil {
		t.Error("too narrow")
	}
}

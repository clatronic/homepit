package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"cockpitfenster/cockpit"
)

var fiveWide = append([]display{{Name: "L2", X: -3840, W: 1920, H: 1080, Inch: 24}, {Name: "R2", X: 5360, W: 1920, H: 1080, Inch: 24}}, threeWide...)

func fiveDesk(t *testing.T) desk {
	d := suggest(fiveWide, nil, nil)
	if d.FarLeft.Name != "" || d.FarRight.Name != "" || d.Left.Name != threeWide[1].Name {
		t.Fatalf("a fourth monitor is taken without asking: %+v", d)
	}
	d.FarLeft, d.FarRight = screenOf(fiveWide[0]), screenOf(fiveWide[1])
	return d
}

func TestFive(t *testing.T) {
	three, five := suggest(threeWide, nil, nil), fiveDesk(t)
	if data, _ := json.Marshal(three); strings.Contains(string(data), "Far") {
		t.Fatalf("three monitors are kept differently than before: %s", data)
	}
	if err := five.check(); err != nil {
		t.Fatal(err)
	}
	a, b := three.plan(), five.plan()
	if a.Left != b.Left || a.SetRight != b.SetRight || a.Zoom != b.Zoom {
		t.Fatalf("the inner ones have changed: %+v %+v", a, b)
	}
	if b.Short || b.FarRight < b.Right+30 || b.SetFarRight > 180 || math.Abs(b.FarRight-b.FarLeft) > .01 {
		t.Fatalf("%+v", b)
	}
	// The pictures join: the edge of one is as far to the side as the edge of the next one, but for the gap.
	shown := spots(fiveWide, five.names(), false)
	if len(shown) != 5 || !five.fits(fiveWide) {
		t.Fatal(shown)
	}
	form, o := shape(shown, &five), options{Desk: &five}
	out := o.outside(form, b.Zoom*140)
	if math.Abs(out.FarLeft-b.FarLeft) > .05 || math.Abs(out.FarRight-b.FarRight) > .05 {
		t.Fatalf("%+v is not what the simulator shows: %+v", out, b)
	}
	half := func(aspect float64) float64 {
		return math.Atan(math.Tan(out.Height*math.Pi/360)*aspect) * 180 / math.Pi
	}
	if gap := out.FarRight - half(form.FarRight) - out.Right - half(form.Right); gap < 0 || gap > 3 {
		t.Fatal("gap", gap)
	}
	// left and right the other way round, all of them
	if s := spots(fiveWide, five.names(), true); s["links2"].Name != "R2" || s["rechts2"].Name != "L2" || s["links"].Name != threeWide[2].Name || s["mitte"].Name != threeWide[0].Name {
		t.Fatal(s)
	}
	// one of the outermost is gone: the others keep their places
	if n := suggest(fiveWide[1:], nil, &five); n.FarLeft.Name != "" || n.FarRight.Name != "R2" || n.Left.Name != five.Left.Name {
		t.Fatalf("%+v", n)
	}
	// nothing beyond an empty place
	d := five
	if d.Left = (screen{}); d.check() == nil {
		t.Fatal("a gap in the row")
	}
	// four monitors
	four := five
	four.FarLeft = screen{}
	if p := four.plan(); four.check() != nil || p.FarLeft != 0 || p.FarRight != b.FarRight {
		t.Fatalf("%+v", p)
	}
	f := four.fly()
	if f.Count != 3 || f.FarLeft != nil || f.FarRight == nil || f.FarRight.On != "R2" {
		t.Fatalf("%+v", f)
	}
	// the simulator turns a window half around at most, then the frames stay there, too
	wide := five
	wide.Left.W, wide.Right.W, wide.FarLeft.W, wide.FarRight.W = 5120, 5120, 5120, 5120
	wide.Left.H, wide.Right.H, wide.FarLeft.H, wide.FarRight.H = 1440, 1440, 1440, 1440
	p := wide.plan()
	sh := map[string]display{}
	for _, place := range allPlaces {
		sh[place] = display{W: wide.at(place).W, H: wide.at(place).H}
	}
	out = options{Desk: &wide}.outside(shape(sh, &wide), p.Zoom*140)
	if !p.Short || p.SetFarLeft > 180 || math.Abs(out.FarLeft-p.FarLeft) > .05 {
		t.Fatalf("%+v %+v", p, out)
	}
	// every view has frames and glass there or at least something
	for mode := range featureOf("view").Modes {
		var o options
		o.set("view", mode+1)
		for _, place := range []string{"links2", "rechts2"} {
			v := o.look(cockpit.Plain, place, form, b.Zoom*140)
			if v.Height < 10 || (v.Turn < 0) != (place == "links2") || math.Abs(v.Turn) < 40 {
				t.Errorf("mode %d %s: %+v", mode+1, place, v)
			}
		}
	}
}

package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"cockpitfenster/cockpit"
)

func TestSpots(t *testing.T) {
	mid := display{Name: "A", W: 3440, H: 1440, Main: true}
	l, r := display{Name: "B", X: -1920, W: 1920, H: 1080}, display{Name: "C", X: 3440, W: 1920, H: 1080}
	names := func(m map[string]display) string { return m["links"].Name + m["mitte"].Name + m["rechts"].Name }
	for _, c := range []struct {
		all    []display
		chosen map[string]string
		swap   bool
		want   string
	}{
		{[]display{mid, l, r}, nil, false, "BAC"},
		{[]display{mid, l, r}, nil, true, "CAB"},
		{[]display{mid, l, r}, map[string]string{"links": "C", "mitte": "A", "rechts": "B"}, false, "CAB"},
		{[]display{mid, l, r}, map[string]string{"links": "X", "mitte": "A", "rechts": "B"}, false, "BAC"},
		{[]display{mid, l, r}, map[string]string{"links": "A", "mitte": "A", "rechts": "B"}, false, "BAC"},
		{[]display{mid, l, r}, map[string]string{"links": "", "mitte": "", "rechts": ""}, false, "BAC"},
		{[]display{mid}, nil, false, "A"},
		{[]display{mid, r}, nil, false, "AC"},
		{[]display{mid, l}, nil, true, "AB"},
		{nil, nil, false, ""},
		{[]display{mid, l, r, {Name: "D", X: 320, Y: 1440, W: 1920, H: 1080}}, nil, false, "BAC"}, // one below, for the instruments
		{[]display{mid, {Name: "D", X: 300, Y: -1080, W: 1920, H: 1080}}, nil, false, "A"},
		{[]display{{Name: "1", W: 1920, H: 1080, Main: true}, {Name: "2", X: 1920, W: 1920, H: 1080}, {Name: "3", X: 3840, W: 1920, H: 1080}}, nil, false, "123"},
		{[]display{{Name: "3", W: 1920, H: 1080, Main: true}, {Name: "2", X: -1920, W: 1920, H: 1080}, {Name: "1", X: -3840, W: 1920, H: 1080}}, nil, false, "123"},
	} {
		for range 20 { // maps have no order
			if got := names(spots(c.all, c.chosen, c.swap)); got != c.want {
				t.Fatalf("%v %v: %s, not %s", c.chosen, c.swap, got, c.want)
			}
		}
	}
}

func TestPicture(t *testing.T) {
	for _, size := range [][2]int{{1920, 1080}, {2560, 1440}, {3440, 1440}, {1280, 1024}} {
		for _, place := range []string{"links", "mitte", "rechts"} {
			out := make([]byte, size[0]*size[1]*4)
			p := newPicture(place, size[0], size[1], out)
			p.look(cockpit.Plain, options{}.look(cockpit.Plain, place, cockpit.Usual, usualHeight), true)
			looks := []light{lights[0].light, lights[1].light, lights[2].light, lightOf(scene{tone{.9, .7, .3}, tone{.4, .3, .1}}, scene{tone{.9, .7, .3}, tone{.4, .3, .1}}).brighter(80)}
			for i, l := range looks {
				p.setLight(l)
				p.setRain(float64(i) / 2)
				p.flow = float64(i%2) * .8
				p.paint(p.all())
				for i := 0; i < len(out); i += 4 {
					if out[i] > out[i+3] || out[i+1] > out[i+3] || out[i+2] > out[i+3] {
						t.Fatalf("%s %v: colour above alpha", place, size)
					}
				}
			}
			whole := string(out)
			for range 100 { // painting only what has changed must give the same as painting all
				for _, r := range p.move(.066) {
					p.paint(r)
				}
			}
			parts := string(out)
			p.paint(p.all())
			if parts != string(out) || parts == whole {
				t.Fatalf("%s %v: rest of old drops", place, size)
			}
		}
	}
}

// Each window must fill its monitor, whatever its shape: glass in the middle of the picture, frame at its edges, no holes.
func TestLook(t *testing.T) {
	shapes := []float64{1.25, 16. / 9, 1.6, 43. / 18, 32. / 9}
	for _, middle := range shapes {
		for _, side := range shapes[:4] {
			d := cockpit.Desk{Left: side, Middle: middle, Right: side, Gap: .04}
			for place, shape := range map[string]float64{"links": side, "mitte": middle, "rechts": side} {
				const h = 270
				w := int(h * shape)
				pix := cockpit.Plain.Model().Frame(cockpit.Plain.Look(place, d), w, h, false)
				glass := 0
				for i := 3; i < len(pix); i += 4 {
					if pix[i] == 0 {
						glass++
					}
				}
				share := float64(glass) / float64(w*h)
				least := .33
				if place == "rechts" { // an ordinary monitor in the middle needs a wide picture, then the side window and the wall come in
					least = .17
				}
				if share < least || share > .97 || place != "rechts" && pix[(h/2*w+w/2)*4+3] != 0 {
					t.Errorf("Mitte %.2f, Seite %.2f, %s: %.0f %% Glas", middle, side, place, share*100)
				}
			}
		}
	}
}

func TestChosen(t *testing.T) {
	dir := t.TempDir()
	if on, h := chosen(dir); on != nil || h != usualHeight {
		t.Fatal(on, h)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"Monitors":{"Setups":[{"Count":3,"Left":{"On":"B"},"Middle":{"On":"A"},"Right":{"On":"C"}}],"Zoom":"0.329","Done":{"Count":3}}}`), 0o600)
	on, h := chosen(dir)
	if on["links"] != "B" || on["mitte"] != "A" || on["rechts"] != "C" || math.Abs(h-46.06) > .01 {
		t.Fatal(on, h)
	}
}

// The gap between two monitors must lie on a post, on both of them.
func TestSeams(t *testing.T) {
	const h = 540
	column := func(place string, w int, right bool) (n int) {
		pix := cockpit.Plain.Model().Frame(cockpit.Plain.Look(place, cockpit.Usual), w, h, false)
		x := 0
		if right {
			x = w - 1
		}
		for y := range h {
			if pix[(y*w+x)*4+3] != 0 {
				n++
			}
		}
		return n * 100 / h
	}
	for name, n := range map[string]int{"links": column("links", 960, true), "mitte links": column("mitte", 1290, false), "mitte rechts": column("mitte", 1290, true), "rechts": column("rechts", 960, false)} {
		if n < 90 { // at the foot of the post a little of the runway runs over the gap
			t.Errorf("%s: only %d %% post", name, n)
		}
	}
}

// The light must follow the world outside, and only what lies behind the glass may count.
func TestLight(t *testing.T) {
	const w, h = 1920, 1080
	p := newPicture("mitte", w, h, make([]byte, w*h*4))
	p.look(cockpit.Plain, options{}.look(cockpit.Plain, "mitte", cockpit.Usual, usualHeight), true)
	p.paint(p.all())
	px := make([]byte, eyeW*eyeH*4)
	for y := range eyeH {
		for x := range eyeW {
			i := (y*eyeW + x) * 4
			covered := p.out[((2*y+1)*h/(2*eyeH)*w+(2*x+1)*w/(2*eyeW))*4+3] != 0
			switch {
			case covered:
				copy(px[i:], []byte{0, 0, 255})
			case 2*y < eyeH:
				copy(px[i:], []byte{204, 153, 102})
			default:
				copy(px[i:], []byte{51, 51, 51})
			}
		}
	}
	s, ok := p.outside(px, eyeW, eyeH)
	if !ok || math.Abs(s.sky[0]-.8) > .01 || math.Abs(s.sky[2]-.4) > .01 || math.Abs(s.ground[1]-.2) > .06 {
		t.Fatal(s, ok)
	}
	grey := func(v float64) float64 { return frameLight(tone{v, v, v}).value() }
	if !(grey(.02) < .1 && grey(.02) < grey(.3) && grey(.3) < grey(.5) && grey(.5) < grey(.75) && grey(.75) <= 1) {
		t.Fatal(grey(.02), grey(.3), grey(.5), grey(.75))
	}
	if l := frameLight(tone{.2, .4, .6}); !(l[0] < l[1] && l[1] < l[2]) {
		t.Fatal("no colour of the sky", l)
	}
	if a := lightOf(s, s); a.far(a) || !a.far(lights[2].light) {
		t.Fatal("far")
	}
}

func TestFlight(t *testing.T) {
	var got flight
	s := &simulator{vals: map[string]float64{}, first: -1, news: func(f flight) { got = f }}
	say := func(m string) { s.take([]byte(m)) }
	say(`{"t":"gd","e":"FLYPAD_CAMERA","d":{"first":11,"ids":["glass-wide","free-multi"],"lens":0.257}}`)
	say(`{"t":"sim","on":true}`)
	say(`{"t":"v","v":[["S|CAMERA STATE|Enum",2],["S|CAMERA VIEW TYPE AND INDEX:0|Enum",2],["S|CAMERA VIEW TYPE AND INDEX:1|Number",11],["S|AIRSPEED INDICATED|knots",120]]}`)
	if got.Outside || got.Rain != 0 || got.Speed != 120 || !got.Sim {
		t.Fatal(got)
	}
	say(`{"t":"v","v":[["S|CAMERA VIEW TYPE AND INDEX:1|Number",12],["S|AMBIENT PRECIP STATE|mask",4],["S|AMBIENT PRECIP RATE|millimeters of water",4]]}`)
	if !got.Outside || got.Rain != 1 {
		t.Fatal(got)
	}
	say(`{"t":"v","v":[["S|CAMERA STATE|Enum",12],["S|AMBIENT PRECIP STATE|mask",8]]}`)
	if got.Outside || got.Rain != 0 {
		t.Fatal(got)
	}
	say(`{"t":"gd","e":"FLYPAD_CAMERA","d":{"first":11,"ids":["cockpitmid","seat-free","glass-multi"],"lens":0.257}}`)
	say(`{"t":"v","v":[["S|CAMERA STATE|Enum",2]]}`)
	if !got.Outside || got.Camera != "seat-free" || !got.Seat || got.Original != "" {
		t.Fatal(got)
	}
	say(`{"t":"v","v":[["S|CAMERA VIEW TYPE AND INDEX:1|Number",13]]}`)
	if !got.Outside || got.Original != "glass-multi" {
		t.Fatal(got)
	}
	say(`{"t":"sim","on":false}`)
	if got != (flight{Linked: true}) {
		t.Fatal(got)
	}
}

func TestZooms(t *testing.T) {
	var o options
	if o.zooms() {
		t.Fatal("frames only fit at the usual zoom")
	}
	if o.set("view", viewBare); !o.zooms() {
		t.Fatal("nothing has to fit")
	}
	if o.set("wheel", 0); o.zooms() {
		t.Fatal("switched off")
	}
}

// A monitor that is gone leaves the others where they are, and one that was not chosen never gets a window.
func TestThere(t *testing.T) {
	l, m, r, i := display{Name: "L", X: 0, W: 1920, H: 1080}, display{Name: "M", X: 1920, W: 1920, H: 1080}, display{Name: "R", X: 3840, W: 1920, H: 1080}, display{Name: "I", X: 5760, W: 1920, H: 1080}
	for _, c := range []struct {
		all  []display
		want map[string]string
	}{{[]display{l, m, r, i}, map[string]string{"links": "L", "mitte": "M", "rechts": "R"}}, {[]display{m, r, i}, map[string]string{"mitte": "M", "rechts": "R"}},
		{[]display{l, r, i}, map[string]string{"links": "L", "rechts": "R"}}, {[]display{i}, map[string]string{}}, {nil, map[string]string{}}} {
		chosen := map[string]string{"links": "L", "mitte": "M", "rechts": "R"}
		now := map[string]display{}
		if there(chosen, c.all) {
			now = spots(c.all, chosen, false)
		}
		if len(now) != len(c.want) {
			t.Fatal(c.all, now)
		}
		for place, name := range c.want {
			if now[place].Name != name {
				t.Fatal(c.all, now)
			}
		}
	}
}

func TestBroken(t *testing.T) {
	dir := t.TempDir()
	o := options{Choice: map[string]int{"view": 3}, Swap: true}
	if err := o.save(dir); err != nil {
		t.Fatal(err)
	}
	if got := loadOptions(dir); got.Choice["view"] != 3 || !got.Swap {
		t.Fatal(got)
	}
	name := filepath.Join(dir, "cockpitfenster.json")
	data, _ := os.ReadFile(name)
	os.WriteFile(name, data[:len(data)-3], 0o600)
	loadOptions(dir)
	if kept, _ := os.ReadFile(name + ".defekt"); string(kept) != string(data[:len(data)-3]) {
		t.Fatal("no copy of the broken file")
	}
	if exists(name + ".neu") {
		t.Fatal("left over")
	}
}

func TestSwapped(t *testing.T) {
	d := desk{Left: screen{Name: "L"}, Right: screen{Name: "R"}, FarLeft: screen{Name: "LL"}, Middle: screen{Name: "M"}, FineLeft: 3}.swapped()
	if d.Left.Name != "R" || d.Right.Name != "L" || d.FarRight.Name != "LL" || d.FarLeft.Name != "" || d.Middle.Name != "M" || d.FineLeft != 3 {
		t.Fatal(d)
	}
}

package effekte

import (
	"math"
	"testing"
	"time"

	"cockpitfenster/cockpit"
)

func run(i *Ice, s Sim, how int, seconds float64) {
	for t := 0.; t < seconds; t += .5 {
		i.Step(s, how, .5)
	}
}

func TestIce(t *testing.T) {
	var i Ice
	parked := Sim{On: true, Ground: true, Air: -6}
	if run(&i, parked, Auto, 1); i.Frost < .5 {
		t.Errorf("a cold aircraft that stood all night is not frozen: %v", i)
	}
	parked.Heat = true
	if run(&i, parked, Auto, 30); i.Frost < .2 || i.Frost > .6 {
		t.Errorf("after 30 s of heat: %v", i)
	}
	if run(&i, parked, Auto, 60); i.Frost != 0 || i.Mist != 0 {
		t.Errorf("the heat did not clear the glass: %v", i)
	}
	cloud := Sim{On: true, Cloud: true, Air: -8, Heat: true}
	if run(&i, cloud, Auto, 600); i.Frost != 0 {
		t.Errorf("ice on heated glass: %v", i)
	}
	cloud.Heat = false
	if run(&i, cloud, Auto, 120); i.Frost < .4 || i.Frost > .6 {
		t.Errorf("two minutes of icing: %v", i)
	}
	i = Ice{}
	if run(&i, Sim{On: true, Ground: true, Air: 18}, Auto, 600); i.Frost != 0 || i.Mist != 0 {
		t.Errorf("ice in summer: %v", i)
	}
	if run(&i, Sim{}, On, 8); i.Frost < .6 {
		t.Errorf("switched on by hand: %v", i)
	}
	if i.Step(cloud, Off, .1); i.Frost != 0 || i.Mist != 0 {
		t.Errorf("switched off: %v", i)
	}
}

func TestShake(t *testing.T) {
	const dt = .05
	fly := Sim{On: true, G: 1}
	var k Shake
	for range 200 {
		if k.Step(fly, true, dt) != 0 {
			t.Fatal("it shakes in calm air")
		}
	}
	// a steady turn is no turbulence, once it is flown
	turn, most := fly, 0.
	turn.G = 1.15
	for n := range 200 {
		if x := k.Step(turn, true, dt); n > 100 {
			most = max(most, math.Abs(x))
		}
	}
	if most != 0 {
		t.Errorf("it shakes in a turn: %v", most)
	}
	peak := func(g func(n int) float64) (m float64) {
		k = Shake{}
		k.Step(fly, true, dt)
		for n := range 100 {
			s := fly
			s.G = g(n)
			m = max(m, math.Abs(k.Step(s, true, dt)))
		}
		return m
	}
	bump := func(size float64) func(int) float64 {
		return func(n int) float64 { return 1 + size*math.Sin(float64(n)*1.9) }
	}
	weak, strong := peak(bump(.12)), peak(bump(.5))
	if weak < MostShake*.03 || strong < 2*weak || strong > MostShake {
		t.Errorf("turbulence: %v %v of %v", weak, strong, MostShake)
	}
	// touching down, then it comes to rest
	k = Shake{}
	k.Step(fly, true, dt)
	down, first, last := fly, 0., 0.
	down.Ground, down.Touch = true, 5
	for n := range 60 {
		if last = k.Step(down, true, dt); n < 6 {
			first = min(first, last)
		}
	}
	if first > -MostShake*.15 || last != 0 {
		t.Errorf("touchdown: %v, then %v", first, last)
	}
	if t.Logf("weak %.2f strong %.2f touchdown %.2f of the most", weak/MostShake, strong/MostShake, -first/MostShake); k.Step(down, false, dt) != 0 {
		t.Error("it is off")
	}
}

func TestStrobe(t *testing.T) {
	s := Sim{On: true, Strobe: true, Cloud: true}
	flashes, was := 0, 0.
	for at := time.Duration(0); at < 10*time.Second; {
		l, next := Strobe(s, 0, at)
		if next <= 0 {
			t.Fatal("no time passes")
		}
		if l > 0 && was == 0 {
			flashes++
		}
		was = l
		at += next
	}
	if flashes != 20 {
		t.Errorf("%d flashes in 10 s", flashes)
	}
	if l, _ := Strobe(s, 1, 0); l != 0 {
		t.Error("strobes at noon")
	}
	if l, _ := Strobe(Sim{On: true, Strobe: true, See: 30000}, 0, 0); l != 0 {
		t.Error("nothing throws the light back in clear air")
	}
}

func TestLightning(t *testing.T) {
	var l Lightning
	for n := range 100 { // clouds that pass, and the noise of the picture
		if v := l.See(.08+.015*math.Sin(float64(n)/9), .1); v != 0 {
			t.Fatalf("lightning without a flash: %v", v)
		}
	}
	if v := l.See(.35, .1); v < .5 {
		t.Errorf("not seen: %v", v)
	}
	l.See(.09, .1)
	for range 5 {
		l.See(.09, .1)
	}
	if v := l.See(.09, .1); v != 0 {
		t.Errorf("still bright: %v", v)
	}
	// flying out of the cloud is no lightning for long
	var v float64
	for range 100 {
		v = l.See(.4, .1)
	}
	if v != 0 {
		t.Errorf("the day is taken for lightning: %v", v)
	}
}

func TestRead(t *testing.T) {
	v := map[string]float64{"TOTAL AIR TEMPERATURE": 3, "L:LIGHTING_STROBE_0": 1, "SIM ON GROUND": 1, "LIGHT POTENTIOMETER:83": 1}
	if s := Read(true, v, 0); s.Strobe || s.Panel != 0 || !s.On {
		t.Errorf("on the ground, without power: %+v", s)
	}
	v["SIM ON GROUND"], v["L:A32NX_ELEC_DC_ESS_BUS_IS_POWERED"] = 0, 1
	if s := Read(true, v, 0); !s.Strobe || s.Panel != .75 {
		t.Errorf("in flight: %+v", s)
	}
	if Read(true, map[string]float64{}, 0).On {
		t.Error("nothing is known yet")
	}
}

func TestGlass(t *testing.T) {
	const w, h = 480, 270
	v := cockpit.Plain.Look("mitte", cockpit.Usual)
	raw := cockpit.Plain.Model().Frame(v, w, h, true)
	g := NewGlass("mitte", w, h)
	g.View(v, raw)
	for g.Pending() {
		time.Sleep(time.Millisecond)
	}
	bright := Look{Sky: Color{.9, .9, .9}, Ground: Color{.3, .3, .3}}
	if g.Set(bright); g.Move(0) != nil {
		t.Error("clean glass has to be painted")
	}
	cover := func(l Look) (n int) {
		l.Sky, l.Ground = bright.Sky, bright.Ground
		if g.Set(l); len(g.Move(0)) != 1 {
			t.Fatalf("nothing to paint for %+v", l)
		}
		if g.Move(0) != nil {
			t.Error("it paints the same again")
		}
		out := make([]byte, w*h*4)
		g.Paint(out, g.all())
		for i := 3; i < len(out); i += 4 {
			if out[i] > 60 {
				if raw[i] == 0 { // under the frame it does not matter
					n++
				}
			}
		}
		return n
	}
	a, b, c := cover(Look{Ice: Ice{Frost: .2}}), cover(Look{Ice: Ice{Frost: .5}}), cover(Look{Ice: Ice{Frost: 1}})
	if a == 0 || b <= a || c <= b {
		t.Errorf("the ice does not grow: %d %d %d", a, b, c)
	}
	// a head that moves leaves no gap at the frame
	for _, d := range [][2]int{{25, 0}, {-25, 10}, {0, -25}, {0, 0}} {
		g.Shift(d[0], d[1])
		if len(g.Move(0)) != 1 {
			t.Fatal("the glass does not move")
		}
		out := make([]byte, w*h*4)
		g.Paint(out, g.all())
		for i := 3; i < len(out); i += 4 {
			if raw[i] == 0 && out[i] == 0 {
				t.Fatalf("a gap after %v", d)
			}
			if at := g.At(i / 4); at[3] != out[i] {
				t.Fatal("At differs from Paint")
			}
		}
	}
	g.Set(Look{Dirt: 1})
	g.Move(0)
	if g.Set(Look{}); len(g.Move(0)) != 1 {
		t.Error("the dirt stays")
	}
	if g.mix != nil {
		t.Error("clean glass needs no memory")
	}
}

package blick

import (
	"encoding/binary"
	"math"
	"math/rand"
	"net"
	"net/netip"
	"testing"
	"time"
)

const dt = 1. / 160

func run(s *Steer, p func(t float64) Pose, seconds float64, burst int, each func(View)) (v View) {
	var due float64
	var held []Pose
	for t := 0.; t < seconds; t += dt {
		if due += dt * 60; due >= 1 {
			due--
			if held = append(held, p(t)); len(held) >= burst { // as Wi-Fi may deliver them
				for _, q := range held {
					s.Take(q)
				}
				held = nil
			}
		}
		if v = s.Step(dt); each != nil {
			each(v)
		}
	}
	return v
}

func still(p Pose) func(float64) Pose { return func(float64) Pose { return p } }

// Which way: seen by the pilot. The camera stands 40 degrees to the side and is not level with the eyes.
func TestDirections(t *testing.T) {
	u := Pose{x: 4, y: -6, z: 60, pitch: .1, yaw: .7, roll: .05}
	for _, c := range []struct {
		name string
		q    Pose
		get  func(View) float64
		want float64
	}{
		{"rechts drehen", Pose{yaw: .4}, func(v View) float64 { return v.YawRight }, 1},
		{"links drehen", Pose{yaw: -.4}, func(v View) float64 { return v.YawRight }, -1},
		{"nach unten", Pose{pitch: .3}, func(v View) float64 { return v.PitchUp }, -1},
		{"hoch", Pose{y: -10}, func(v View) float64 { return v.Up }, 1},
		// what the camera sees when the pilot goes along his own axes
		{"rechts", Pose{x: -10 * math.Cos(.7), z: 10 * math.Sin(.7)}, func(v View) float64 { return v.Right }, 1},
		{"vor", Pose{x: -10 * math.Sin(.7), z: -10 * math.Cos(.7)}, func(v View) float64 { return v.Ahead }, 1},
	} {
		s := &Steer{Set: Usual}
		if v := run(s, still(u), 2, 1, nil); math.Abs(v.YawRight)+math.Abs(v.PitchUp)+math.Abs(v.Right)+math.Abs(v.Up)+math.Abs(v.Ahead) > 1e-9 {
			t.Fatal(c.name, v)
		}
		p := u
		p.x, p.y, p.z, p.pitch, p.yaw = p.x+c.q.x, p.y+c.q.y, p.z+c.q.z, p.pitch+c.q.pitch, p.yaw+c.q.yaw
		v := run(s, still(p), 4, 1, nil)
		if got := c.get(v) * c.want; got < 8 {
			t.Errorf("%s: %+v", c.name, v)
		}
		if n := math.Abs(v.Right) + math.Abs(v.Up) + math.Abs(v.Ahead); c.q.yaw == 0 && c.q.pitch == 0 && (n < 9 || n > 10.5) {
			t.Errorf("%s: %+v", c.name, v)
		}
	}
	yaw, pitch, _, x, y, z := View{Right: 1, Up: 2, Ahead: 3, YawRight: 90, PitchUp: 45}.Freetrack()
	if yaw > -1.57 || pitch > -.78 || x != -10 || y != 20 || z != -30 {
		t.Fatal(yaw, pitch, x, y, z)
	}
}

// A head at rest gives a view at rest, a quick turn arrives soon, and nobody there brings the view home.
func TestCalm(t *testing.T) {
	for _, c := range []struct {
		mm, deg, tau, most float64
		burst              int
	}{{.6, .2, 0, .08, 1}, {1, .3, .1, .3, 1}, {1, .3, .1, .3, 6}, {2, .6, .1, .9, 1}} {
		r, a, e := rand.New(rand.NewSource(1)), 0., [6]float64{}
		if c.tau > 0 {
			a = math.Exp(-1. / 60 / c.tau)
		}
		noisy := func(p Pose) func(float64) Pose {
			return func(float64) Pose {
				for i := range e {
					e[i] = a*e[i] + math.Sqrt(1-a*a)*r.NormFloat64()
				}
				q, m, d := p, c.mm/10, c.deg*math.Pi/180
				q.x, q.y, q.z, q.pitch, q.yaw = q.x+e[0]*m, q.y+e[1]*m, q.z+e[2]*m, q.pitch+e[3]*d, q.yaw+e[4]*d
				return q
			}
		}
		for _, at := range []float64{0, 20} {
			s := &Steer{Set: Usual}
			run(s, noisy(Pose{z: 60}), 2, c.burst, nil)
			p := Pose{z: 60, yaw: at * math.Pi / 180}
			run(s, noisy(p), 5, c.burst, nil)
			var sum, sq, n, jump, last float64
			run(s, noisy(p), 20, c.burst, func(v View) {
				if n > 0 {
					jump = max(jump, math.Abs(v.YawRight-last))
				}
				last = v.YawRight
				sum, sq, n = sum+v.YawRight, sq+v.YawRight*v.YawRight, n+1
			})
			dev := math.Sqrt(max(sq/n-sum/n*sum/n, 0))
			t.Logf("Kopf %2.0f°, Messung zittert %.1f mm %.1f° (Schwall %d): Blick schwankt %.3f°, größter Schritt je Bild %.3f°", at, c.mm, c.deg, c.burst, dev, jump)
			if dev > c.most {
				t.Error("zu unruhig")
			}
		}
	}
	s := &Steer{Set: Usual}
	run(s, still(Pose{z: 60}), 2, 1, nil)
	end, reached, now := bend(25, Usual.Turn), 0., 0.
	run(s, still(Pose{z: 60, yaw: 25 * math.Pi / 180}), 3, 1, func(v View) {
		if now += dt; reached == 0 && v.YawRight > end*.9 {
			reached = now
		}
		if v.YawRight > end+.01 {
			t.Fatal("schießt über", v)
		}
	})
	t.Logf("schnelle Drehung um 25°: Blick dreht %.0f°, 90 %% davon nach %.0f ms", end, reached*1000)
	if reached == 0 || reached > .3 {
		t.Error("zu träge")
	}
	for range int(8 / dt) {
		s.Step(dt)
	}
	if v := s.Step(dt); math.Abs(v.YawRight) > .1 {
		t.Fatal(v)
	}
}

func TestEverybody(t *testing.T) {
	if n := len(everybody([]netip.Prefix{netip.MustParsePrefix("192.168.1.20/24")})); n != 254 {
		t.Fatal(n)
	}
}

func TestSettings(t *testing.T) {
	if s := (Settings{Turn: math.NaN(), Calm: -1, Move: 99}).Sound(); s != (Settings{Move: 5, Calm: .2}) {
		t.Fatal(s)
	}
}

// A phone that answers as kopf/funk.go and the app do.
func TestFind(t *testing.T) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Skip(err)
	}
	defer c.Close()
	got, mids := make(chan Pose, 10), make(chan int, 10)
	f, err := Find(func(p Pose, face bool) {
		if face {
			got <- p
		}
	}, func() { mids <- 1 })
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 64)
	n, from, _ := c.ReadFromUDPAddrPort(b)
	if string(b[:n]) != question {
		t.Fatal(string(b[:n]))
	}
	send := func(n uint32, x float64) {
		b := append([]byte(answer), 1)
		b = binary.LittleEndian.AppendUint32(b, n)
		for _, v := range []float64{x, 2, 60, .1, .2, .3} {
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
		}
		c.WriteToUDPAddrPort(b, from)
	}
	send(7, 1)
	send(6, 9) // late
	send(8, 3)
	if a, b := <-got, <-got; a != (Pose{1, 2, 60, .1, .2, .3}) || b.x != 3 {
		t.Fatal(a, b)
	}
	for _, w := range []uint32{5, 5, 5, 6, 6} {
		c.WriteToUDPAddrPort(binary.LittleEndian.AppendUint32([]byte(middle), w), from)
	}
	send(9, 4)
	if <-got; len(mids) != 2 {
		t.Fatal("Mitte", len(mids))
	}
	if found, face := f.Sees(time.Now()); !found || !face {
		t.Fatal(found, face)
	}
	f.Close()
}

// The seat may be moved by hand, the head then moves around the new place.
func TestSeat(t *testing.T) {
	set := Usual
	set.High, set.Forward, set.Side = 6, -4, 2
	s := &Steer{Set: set}
	near := func(v View, r, u, a float64) {
		t.Helper()
		if math.Abs(v.Right-r)+math.Abs(v.Up-u)+math.Abs(v.Ahead-a) > .3 || math.Abs(v.YawRight)+math.Abs(v.PitchUp) > .1 {
			t.Fatal(v)
		}
	}
	near(run(s, still(Pose{z: 60}), 3, 1, nil), 2, 6, -4)
	near(run(s, still(Pose{y: -10, z: 60}), 8, 1, nil), 2, 16, -4)
	s.Center()
	near(run(s, still(Pose{y: -10, z: 60}), 12, 1, nil), 2, 6, -4)
	s.Paused = true
	near(run(s, still(Pose{y: -10, z: 60}), 12, 1, nil), 0, 0, 0)
	s.Paused, s.Set.High = false, 30
	near(run(s, still(Pose{y: -40, z: 60}), 12, 1, nil), 2, 48, -4)
}

// The usual place is taken only when phone and head are still, and again after the pilot was away.
func TestPlace(t *testing.T) {
	s := &Steer{Set: Usual}
	run(s, func(t float64) Pose {
		return Pose{x: 20 * math.Sin(3*t), z: 40 + 20*math.Sin(2*t), pitch: .4 * math.Sin(4*t)}
	}, 3, 1, nil)
	if s.on {
		t.Fatal("Mitte gesetzt, während das Handy bewegt wird")
	}
	run(s, still(Pose{z: 70}), 1.5, 1, nil)
	if !s.on || math.Abs(s.usual.z-70) > .5 {
		t.Fatal(s.on, s.usual)
	}
	for range int(2 / dt) { // a short look away changes nothing
		s.Step(dt)
	}
	run(s, still(Pose{z: 60}), 1, 1, nil)
	if math.Abs(s.usual.z-70) > .5 {
		t.Fatal(s.usual)
	}
	for range int(6 / dt) {
		s.Step(dt)
	}
	if v := run(s, still(Pose{x: 9, z: 40, yaw: .5}), 3, 1, nil); math.Abs(s.usual.z-40) > .5 || math.Abs(v.YawRight) > .5 {
		t.Fatal(s.usual, v)
	}
	s.Center() // one who keeps moving a little
	run(s, func(t float64) Pose { return Pose{x: 1.5 * math.Sin(3*t), z: 60} }, 20, 1, nil)
	if !s.on {
		t.Fatal("keine Mitte")
	}
}

// While the simulator shows only the landscape nothing moves, not even the seat. Afterwards it comes back from the middle.
func TestRests(t *testing.T) {
	set := Usual
	set.High = 6
	s := &Steer{Set: set}
	run(s, still(Pose{z: 60}), 2, 1, nil)
	turned := still(Pose{z: 60, yaw: .4})
	if v := run(s, turned, 3, 1, nil); v.YawRight < 20 || math.Abs(s.Head()-.4*180/math.Pi) > .1 {
		t.Fatal(v, s.Head())
	}
	s.Rests = true
	if v := s.Step(dt); v != (View{}) {
		t.Fatal(v)
	}
	run(s, turned, 3, 1, nil)
	s.Rests = false
	if v := s.Step(dt); v.YawRight > 15 || v.Up > 1 {
		t.Fatal("springt", v)
	}
	if v := run(s, turned, 3, 1, nil); v.YawRight < 20 || v.Up < 5.9 {
		t.Fatal(v)
	}
}

// It takes a second, whether a phone sends 60 poses in it or a webcam 15.
func TestPlaceInASecond(t *testing.T) {
	for _, rate := range []float64{60, 30, 15} {
		s, took, due := &Steer{Set: Usual}, 0., 0.
		for ; !s.on && took < 5; took += dt {
			if due += dt * rate; due >= 1 {
				due--
				s.Take(Pose{z: 60})
			}
			s.Step(dt)
		}
		if took < .9 || took > 1.2 {
			t.Errorf("%.0f je Sekunde: %.2f s", rate, took)
		}
	}
}

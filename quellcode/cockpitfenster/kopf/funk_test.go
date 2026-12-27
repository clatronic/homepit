package kopf

import (
	"math"
	"testing"
	"time"
)

func TestPack(t *testing.T) {
	o := Pose{true, place{vec{1, -2, 70}, .1, .2, .3}}
	if got, n, ok := unpack(pack(o, 7)); !ok || n != 7 || got != o {
		t.Fatal(got, n, ok)
	}
	o.at[1] = math.NaN()
	if _, _, ok := unpack(pack(o, 7)); ok {
		t.Fatal("keine Zahl angenommen")
	}
	for n := range size {
		if _, _, ok := unpack(pack(o, 7)[:n]); ok {
			t.Fatal("zu kurz angenommen")
		}
	}
}

func TestFunk(t *testing.T) {
	s, err := Send()
	if err != nil {
		t.Fatal(err)
	}
	k, stop, got := &Tracker{}, make(chan struct{}), make(chan Pose, 100)
	go k.Listen(stop, func(o Pose) {
		if o.OK {
			got <- o
		}
	})
	want := Pose{true, place{at: vec{1, 2, 60}}}
	for i := 0; i < 100 && len(got) < 5; i++ {
		s.Give(want)
		time.Sleep(20 * time.Millisecond)
	}
	if len(got) < 5 || <-got != want || s.To() == "" || k.State().Camera == "" {
		t.Fatal("nichts angekommen", len(got), s.To(), k.State())
	}
	s.Close()
	time.Sleep(4600 * time.Millisecond)
	if k.State().Camera != "" {
		t.Fatal("Ende nicht bemerkt")
	}
	close(stop)
}

// The frames follow the head to the same side, and go home when nobody is there.
func TestTake(t *testing.T) {
	k, now := &Tracker{}, time.Now()
	run := func(o Pose, seconds float64) (s Shift) {
		for range int(seconds * 30) {
			now = now.Add(time.Second / 30)
			s = k.Take(o, now)
		}
		return s
	}
	// the camera stands 40 degrees to the side
	usual := place{at: vec{5, 3, 70}, yaw: .7}
	if s := run(Pose{true, usual}, 2); s != (Shift{}) {
		t.Fatal(s)
	}
	// 10 cm to the right for the pilot, whose axes are turned against those of the camera
	m := usual.turn()
	there := usual
	there.at = usual.at.add(m.mul(vec{-10, 0, 0}))
	s := run(Pose{true, there}, 2)
	if math.Abs(s.Right-.10) > .005 || math.Abs(s.Ahead) > .008 || math.Abs(s.Up) > .005 {
		t.Fatal(s)
	}
	there.at = usual.at.add(m.mul(vec{0, -200, 0}))
	if s = run(Pose{true, there}, 2); s.Up > most[1]/100 || s.Up < .1 {
		t.Fatal(s)
	}
	if s = run(Pose{}, 6); math.Abs(s.Up) > .001 {
		t.Fatal(s)
	}
}

package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cockpitfenster/cockpit"
	"cockpitfenster/flugzeug"
)

// A mock of the simulator that knows only what the addon asks for.
type mock struct {
	net.Conn
	index chan [2]float64
}

func (m mock) say(kind uint32, parts ...any) {
	var b bytes.Buffer
	for _, p := range parts {
		if s, ok := p.(string); ok {
			p = append([]byte(s), make([]byte, 260-len(s))...)
		}
		binary.Write(&b, binary.LittleEndian, p)
	}
	h := binary.LittleEndian.AppendUint32(nil, uint32(12+b.Len()))
	h = binary.LittleEndian.AppendUint32(h, 5)
	m.Write(append(binary.LittleEndian.AppendUint32(h, kind), b.Bytes()...))
}

func (m mock) load(folder, title string) {
	m.say(6, []uint32{0, 1, 0}, `C:\X\SimObjects\Airplanes\`+folder+`\aircraft.CFG`)
	m.say(8, []uint32{2, 1, 2, 0, 1, 1, 1}, title)
}

func (m mock) camera(view, index float64) {
	m.say(8, []uint32{1, 1, 1, 0, 1, 1, 1}, []float64{2, view, index, 140, 4, 2})
}

// listen reads what the addon sends and passes on the views that it sets.
func (m mock) listen() {
	for {
		head := make([]byte, 16)
		if _, err := io.ReadFull(m, head); err != nil {
			return
		}
		d := make([]byte, binary.LittleEndian.Uint32(head)-16)
		io.ReadFull(m, d)
		if binary.LittleEndian.Uint32(head[8:])&0xffff == 0x10 {
			var v [3]float64
			binary.Read(bytes.NewReader(d[len(d)-24:]), binary.LittleEndian, &v)
			m.index <- [2]float64{v[1], v[2]}
		}
	}
}

func TestSwitch(t *testing.T) {
	sim := os.Getenv("SIM")
	if sim == "" {
		t.Skip("SIM is not set")
	}
	com := filepath.Join(t.TempDir(), "Community") // what the test writes stays out of SIM
	os.MkdirAll(com, 0o755)
	roots := []string{com, filepath.Join(sim, "Community"), filepath.Join(sim, "Official", "OneStore")}
	cache := os.Getenv("RAHMEN")
	if cache == "" {
		cache = t.TempDir()
	}
	dials := make(chan mock, 1)
	type said struct {
		c craft
		f flight
	}
	got := make(chan said, 100)
	baked := 0
	s := newSpotter(&spotter{roots: roots, cache: cache, calm: 50 * time.Millisecond,
		dial: func() (io.ReadWriteCloser, error) {
			a, b := net.Pipe()
			m := mock{b, make(chan [2]float64, 9)}
			go m.listen()
			dials <- m
			return a, nil
		},
		bake: func(folder, title string, d cockpit.Desk) error {
			baked++
			a, err := flugzeug.Open(roots).Find(folder, title)
			if err == nil {
				_, _, err = a.Load(cache, d)
			}
			return err
		},
		news: func(c craft, f flight) { got <- said{c, f} }})
	go s.run()
	wait := func(what string, ok func(craft, flight) bool) said {
		t.Helper()
		end := time.After(45 * time.Second)
		for {
			select {
			case v := <-got:
				if ok(v.c, v.f) {
					t.Logf("%s: %s", what, v.c.says())
					return v
				}
			case <-end:
				t.Fatal("never: " + what)
			}
		}
	}
	m := <-dials

	m.load("FlyByWire_A320_NEO", "Airbus A320neo FlyByWire")
	if v := wait("A320", func(c craft, _ flight) bool { return c.A320 && c.Folder != "" && !c.Busy }); v.c.Err != nil || !v.c.Like || v.c.Plane == cockpit.Plain || v.c.Plane.Wipers == nil || v.c.seat != firstSeat || v.c.other() || v.c.button() != "" {
		t.Error(v)
	}

	h := flugzeug.Open(roots)
	jumbo := ""
	for _, f := range h.Folders() {
		if a, err := h.Find(f, ""); err == nil && strings.Contains(a.Name, "747") && !a.Livery {
			jumbo = f
		}
	}
	m.load(jumbo, "Salty Boeing 747-8i Boeing House")
	v := wait("747", func(c craft, _ flight) bool { return c.other() && !c.Busy })
	if v.c.Err != nil || !v.c.Like || v.c.seat == firstSeat || v.c.Plane == cockpit.Plain || len(v.c.Plane.Model().T) < 1000 || v.c.Place >= 0 || v.c.button() == "" {
		t.Error(v.c.Err, v.c.Like, v.c.Place)
	}
	m.camera(1, 0)
	m.say(8, []uint32{4, 1, 4, 0, 1, 1, 9}, []float64{0, -8, .2, 1, 900, 0, 1.3, 0, 1})
	if v := wait("ice and strobe", func(_ craft, f flight) bool { return f.Fx.On }); v.f.Fx.Air != -8 || !v.f.Fx.Strobe || v.f.Fx.G != 0 || s.latest().G != 1.3 {
		t.Error(v.f.Fx)
	}
	m.camera(2, 9)
	if v := wait("its camera is unknown", func(_ craft, f flight) bool { return f.Speed == 140 }); v.f.Outside || v.f.Rain != .5 {
		t.Error(v.f)
	}
	if s.view(true); len(m.index) != 0 {
		t.Error("shows a camera that is not there")
	}
	if left, _ := os.ReadDir(com); len(left) != 0 {
		t.Error("wrote into Community unasked")
	}

	if err := s.setUp(36); err != nil {
		t.Fatal(err)
	}
	place := wait("set up", func(c craft, _ flight) bool { return c.Place >= 0 }).c.Place
	if s.view(true); s.now.Restart != true || len(m.index) != 0 {
		t.Error("the simulator has not read the camera yet")
	}
	m.Close() // the simulator starts anew
	m = <-dials
	m.load(jumbo, "Salty Boeing 747-8i Boeing House")
	wait("after the restart", func(c craft, _ flight) bool { return c.outside() })
	s.view(true)
	if to := <-m.index; to != [2]float64{2, float64(place)} {
		t.Error(to)
	}
	m.camera(2, float64(place))
	wait("outside", func(_ craft, f flight) bool { return f.Outside })
	s.view(false)
	if to := <-m.index; to != [2]float64{1, 0} {
		t.Error(to)
	}

	var locked string
	for _, f := range h.Folders() {
		if _, err := h.Find(f, ""); err == flugzeug.ErrLocked {
			locked = f
		}
	}
	m.load(locked, "Geheim")
	if v := wait("locked", func(c craft, _ flight) bool { return c.Folder == locked }); v.c.Plane != cockpit.Plain || v.c.button() != "" {
		t.Error(v)
	}
	m.load(jumbo, "Salty Boeing 747-8i Boeing House")
	was := baked
	if v := wait("back again", func(c craft, _ flight) bool { return c.Folder == jumbo }); v.c.Busy || baked != was {
		t.Error("made twice")
	}
}

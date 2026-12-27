package flugzeug

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"cockpitfenster/cockpit"
)

const reach = 7 // metres around the pilot

// Make reads the model and works out everything. It takes some ten seconds.
func (a *Aircraft) Make(d cockpit.Desk) (*cockpit.Plane, bool, error) {
	pilot := vec{a.eye[0] - float32(a.pilot[0]), a.eye[1] + float32(a.pilot[1]), a.eye[2] + float32(a.pilot[2])}
	var fs []face
	var wipers []*cockpit.Wiper
	for i, file := range []string{a.interior, a.exterior} {
		if file == "" {
			continue
		}
		m, err := openModel(file)
		if i == 1 && errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, false, err
		}
		w, nodes := m.wipers(pilot)
		wipers = append(wipers, w...)
		more, err := m.faces(pilot, reach, i == 1, false, a.textures, posed{drop: nodes}) // the wipers move, they are drawn apart
		if err != nil {
			return nil, false, err
		}
		fs = append(fs, more...)
	}
	if len(fs) < 200 {
		return nil, false, ErrNoView
	}
	p, fits := cockpit.A32NX(a.Name, a.eye), true // its eyes were chosen by hand
	if !IsA32NX(a.Base) {
		p, fits = a.eyes(fs)
	}
	if len(wipers) > 0 {
		p.Wipers = func() []*cockpit.Wiper { return wipers }
	}
	// what the pilot can reach with the sliders
	var views []cockpit.View
	places, turns := []string{"links", "mitte", "rechts"}, []float64{-85, -40, 0, 40, 85}
	if d.FarLeft > 0 {
		places, turns = append(places, "links2"), append(turns, -130, -160)
	}
	if d.FarRight > 0 {
		places, turns = append(places, "rechts2"), append(turns, 130, 160)
	}
	for _, where := range places {
		for _, near := range []float64{-40, 0, 40} {
			for _, side := range []float64{-30, 0, 30} {
				for _, high := range []float64{-12, 0, 12} {
					for _, turn := range []float64{-25, 0, 25} {
						v := p.Look(where, d, cockpit.Adjust{Near: near, High: high, Side: side, Turn: turn})
						v.Height = min(v.Height*1.25, 70)
						views = append(views, v)
					}
				}
			}
		}
	}
	// the other points of view, see the modes of "view"
	p.Model = func() *cockpit.Mesh { return &cockpit.Mesh{Eye: a.eye} }
	for _, near := range []float64{-20, 0, 20} {
		for _, high := range []float64{-12, 0, 12} {
			move := cockpit.Adjust{Near: near, High: high}
			for _, turn := range turns {
				wide := cockpit.Outside{Height: 62, Right: turn}
				views = append(views, p.FromSeat("rechts", wide, move), p.FromPlace(cockpit.Middle, "rechts", wide, move), p.FromPlace(cockpit.Copilot, "rechts", wide, move))
			}
			for _, turn := range []float64{-20, 0, 20} {
				move.Turn = turn
				v := p.Own("rechts", d, move)
				v.Height = 62
				views = append(views, v)
				if d.FarRight > 0 {
					v = p.Own("rechts2", d, move)
					v.Height = min(v.Height*1.25, 70)
					views = append(views, v)
				}
			}
		}
	}
	mesh := finish(only(fs, a.eye, views), fs, a.eye, pilot)
	p.Model = func() *cockpit.Mesh { return mesh }
	return p, fits, nil
}

// IsA32NX tells whether a folder holds FlyByWire's A32NX.
func IsA32NX(folder string) bool {
	return strings.HasPrefix(strings.ToLower(folder), "flybywire_a320")
}

// eyes looks for the points from which the windows lie on the monitors as they should.
func (a *Aircraft) eyes(fs []face) (*cockpit.Plane, bool) {
	seat := cockpit.View{X: a.pilot[0], Y: a.pilot[1], Z: a.pilot[2]}
	var around []cockpit.View
	for t := -120.; t <= 120; t += 60 {
		for _, x := range []float64{-.3, .1, .6} {
			for _, z := range []float64{-.5, .1, .7} {
				around = append(around, cockpit.View{X: seat.X + x, Y: seat.Y, Z: seat.Z + z, Height: 75, Turn: t})
			}
		}
	}
	m := rough(only(fs, a.eye, around), a.eye)
	sights := func(places ...string) (s []Sight, want [][]float32) {
		for _, p := range places {
			v := cockpit.Plain.Look(p, cockpit.Usual)
			wide := map[string]float64{"links": cockpit.Usual.Left, "mitte": cockpit.Usual.Middle, "rechts": cockpit.Usual.Right}[p]
			k := Sight{v.Height, wide, v.Turn}
			s, want = append(s, k), append(want, wished(panes[p], k.width()))
		}
		return s, want
	}
	o := cockpit.Plain
	p := &cockpit.Plane{Name: a.Name, Half: o.Half, Edge: o.Edge}
	s, want := sights("mitte", "rechts")
	front, fits := find(m, s, want, seat, false)
	// both eyes are equally high
	level := func(room [3]span) [3]span {
		y := front.Y - seat.Y
		room[1] = span{y, y, 1}
		return room
	}
	s, want = sights("links")
	room := wide
	if !fits {
		want, room = [][]float32{rim(s[0], true)}, seated
	}
	side, _ := place(m, s, want, seat, level(room))
	p.EyeHeight, p.SeatHeight = front.Y, seat.Y
	p.Seat = cockpit.Eye{X: seat.X, Z: seat.Z, Away: o.Seat.Away}
	p.Front = cockpit.Eye{X: front.X, Z: front.Z, Away: o.Front.Away, Turn: o.Front.Turn}
	p.Side = cockpit.Eye{X: side.X, Z: side.Z, Away: o.Side.Away}
	return p, fits
}

const version = 5 // of the kept frames

type kept struct {
	Name        string
	Front, Side cockpit.Eye
	High        float64
	Seat        cockpit.Eye
	SeatHigh    float64
	Fits        bool
	Eye         vec
	Paint       [][3]float32
	Mesh        []byte
	Wipers      []*cockpit.Wiper
}

func (a *Aircraft) file(dir string, d cockpit.Desk) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%d %v %v %.2f", version, a.eye, a.pilot, struct{ l, m, r, gap float64 }{d.Left, d.Middle, d.Right, d.Gap}) // so what is kept from before there were five stays valid
	if d.FarLeft+d.FarRight > 0 {
		fmt.Fprintf(h, " %.2f %.2f", d.FarLeft, d.FarRight)
	}
	for _, f := range []string{a.interior, a.exterior} {
		if i, err := os.Stat(f); err == nil {
			fmt.Fprint(h, f, i.Size(), i.ModTime().Unix())
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%016x.rahmen", h.Sum64()))
}

// Kept takes the frames from dir if they were made before from the same files for such monitors. fits says whether the
// windows lie like those of the A320.
func (a *Aircraft) Kept(dir string, d cockpit.Desk) (p *cockpit.Plane, fits bool, err error) {
	if p, fits, err = readFrames(a.file(dir, d)); err == nil {
		p.Name = a.Name
	}
	return p, fits, err
}

// Load makes and keeps them if there are none yet.
func (a *Aircraft) Load(dir string, d cockpit.Desk) (p *cockpit.Plane, fits bool, err error) {
	if p, fits, err = a.Kept(dir, d); err == nil {
		return p, fits, nil
	}
	p, fits, err = a.Make(d)
	if err != nil {
		return nil, false, err
	}
	if err := keep(a.file(dir, d), p, fits); err != nil {
		log.Printf("Rahmen nicht gemerkt: %v", err)
	}
	return p, fits, nil
}

func keep(file string, p *cockpit.Plane, fits bool) error {
	m := p.Model()
	if len(m.P) == 0 {
		return nil
	}
	var wipers []*cockpit.Wiper
	if p.Wipers != nil {
		wipers = p.Wipers()
	}
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, 6)
	if err := gob.NewEncoder(z).Encode(kept{p.Name, p.Front, p.Side, p.EyeHeight, p.Seat, p.SeatHeight, fits, m.Eye, m.Paint, m.Pack(), wipers}); err != nil {
		return err
	}
	z.Close()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	sum := fnv.New64a()
	sum.Write(b.Bytes())
	if err := os.WriteFile(file+".neu", binary.LittleEndian.AppendUint64(b.Bytes(), sum.Sum64()), 0o644); err != nil {
		return err
	}
	return os.Rename(file+".neu", file)
}

func readFrames(file string) (*cockpit.Plane, bool, error) {
	d, err := os.ReadFile(file)
	if err != nil {
		return nil, false, err
	}
	if len(d) < 9 {
		return nil, false, io.ErrUnexpectedEOF
	}
	sum := fnv.New64a()
	sum.Write(d[:len(d)-8])
	if sum.Sum64() != binary.LittleEndian.Uint64(d[len(d)-8:]) {
		return nil, false, errors.New("damaged")
	}
	z, err := gzip.NewReader(bytes.NewReader(d[:len(d)-8]))
	if err != nil {
		return nil, false, err
	}
	var k kept
	if err := gob.NewDecoder(z).Decode(&k); err != nil {
		return nil, false, err
	}
	m := cockpit.Unpack(k.Mesh)
	m.Eye, m.Paint = k.Eye, k.Paint
	p := &cockpit.Plane{Name: k.Name, Model: func() *cockpit.Mesh { return m }, EyeHeight: k.High, Front: k.Front, Side: k.Side, Seat: k.Seat, SeatHeight: k.SeatHigh,
		Half: cockpit.Plain.Half, Edge: cockpit.Plain.Edge}
	if len(k.Wipers) > 0 {
		p.Wipers = func() []*cockpit.Wiper { return k.Wipers }
	}
	return p, k.Fits, nil
}

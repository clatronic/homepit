package main

// How the pilot's monitors stand, and what follows from that for the simulator.

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"cockpitfenster/cockpit"
)

// A screen is one of the pilot's monitors. The model tells it from another one at the same socket.
type screen struct {
	Name, Model string
	W, H        int
	Inch        float64
	Cover       cover `json:",omitzero"` // see beamer.go
}

type desk struct {
	Left, Middle, Right screen // without a name there is none
	// Further out than those two. They look to the side, and somewhat behind the pilot. The simulator turns no window
	// further than half around, so there cannot be more.
	FarLeft, FarRight   screen  `json:",omitzero"`
	Distance            float64 // from the eyes to the middle monitor in cm
	Gap                 float64 // between two pictures in cm, both edges together
	Closer              float64 // in percent, 0 shows the world about as large as it is
	FineLeft, FineRight float64 // degrees further outwards
	FineFarLeft         float64 `json:",omitempty"`
	FineFarRight        float64 `json:",omitempty"`
	// For projectors, see beamer.go. The last three only help the pilot to place everything.
	Kind  string  `json:",omitempty"`
	Lean  bool    `json:",omitempty"` // the slanted canvas leans back or forth instead of being turned to the side
	Throw float64 `json:",omitempty"` // the projector's distance as a multiple of the picture's width
	Apart float64 `json:",omitempty"` // cm between the heads of two people, 0 for one
}

// swapped has the monitors on the left on the right. What was put right by hand belongs to the side and stays.
func (d desk) swapped() desk {
	d.Left, d.Right, d.FarLeft, d.FarRight = d.Right, d.Left, d.FarRight, d.FarLeft
	return d
}

// at is the screen at a place, see allPlaces.
func (d *desk) at(place string) *screen {
	return map[string]*screen{"links2": &d.FarLeft, "links": &d.Left, "mitte": &d.Middle, "rechts": &d.Right, "rechts2": &d.FarRight}[place]
}

// screens are all from left to right, also those without a name.
func (d desk) screens() (out []screen) {
	for _, place := range allPlaces {
		out = append(out, *d.at(place))
	}
	return out
}

func (s screen) aspect() float64 { return float64(s.W) / float64(max(s.H, 1)) }
func (s screen) high() float64   { return s.Inch * 2.54 / math.Hypot(1, s.aspect()) } // in cm

func (d desk) check() error {
	inchLeast, inchMost, farMost, gapMost, what := 10., 100., 300., 30., errors.New("Die Größe muss zwischen 10 und 100 Zoll liegen.")
	if d.Kind != "" {
		inchLeast, inchMost, farMost, gapMost, what = 20, 600, 1500, 100, errors.New("Das Bild muss zwischen einem halben Meter und 15 Metern groß sein, von Ecke zu Ecke.")
	}
	if !slices.Contains(kinds, d.Kind) || !(d.Throw >= 0 && d.Throw <= 10) || !(d.Apart >= 0 && d.Apart <= 300) {
		return errors.New("Diesen Aufbau kennt das Programm nicht.")
	}
	if d.Middle.Name == "" {
		return errors.New("Wähle aus, welcher Monitor in der Mitte steht.")
	}
	if d.FarLeft.Name != "" && d.Left.Name == "" || d.FarRight.Name != "" && d.Right.Name == "" {
		return errors.New("Ganz außen geht erst ein Monitor, wenn daneben schon einer steht.")
	}
	seen := map[string]bool{}
	for _, s := range d.screens() {
		switch {
		case s.Name == "":
			continue
		case seen[s.Name]:
			return errors.New("Ein Monitor ist doppelt ausgewählt.")
		case !(s.Inch >= inchLeast && s.Inch <= inchMost):
			return what
		case s.W < 300 || s.H < 300 || s.aspect() < .25 || s.aspect() > 6 || len(s.Name)+len(s.Model) > 200:
			return errors.New("Diesen Monitor kennt das Programm nicht.")
		}
		if !s.Cover.check() {
			return errors.New("Ein Regler steht außerhalb seines Bereichs.")
		}
		seen[s.Name] = true
	}
	switch {
	case !(d.Distance >= 30 && d.Distance <= farMost):
		return fmt.Errorf("Der Abstand muss zwischen 30 und %.0f cm liegen.", farMost)
	case !(d.Gap >= 0 && d.Gap <= gapMost):
		return fmt.Errorf("Die Lücke muss zwischen 0 und %.0f cm liegen.", gapMost)
	case !(d.Closer >= -60 && d.Closer <= 50), !(math.Abs(d.FineLeft) <= 15), !(math.Abs(d.FineRight) <= 15), !(math.Abs(d.FineFarLeft) <= 15), !(math.Abs(d.FineFarRight) <= 15):
		return errors.New("Ein Regler steht außerhalb seines Bereichs.")
	}
	_, err := d.smaller()
	return err
}

// names says which monitor has which window.
func (d desk) names() map[string]string {
	out := map[string]string{}
	for _, place := range allPlaces {
		if s := d.at(place); s.Name != "" {
			out[place] = s.Name
		}
	}
	return out
}

func (s screen) is(d display) bool {
	return s.Name == d.Name && s.W == d.W && s.H == d.H && (s.Model == d.Model || s.Model == "" || d.Model == "")
}

// fits tells whether the monitors are still those that were set up.
func (d desk) fits(all []display) bool {
	for _, s := range d.screens() {
		if s.Name != "" && !slices.ContainsFunc(all, s.is) {
			return false
		}
	}
	return true
}

func screenOf(d display) screen {
	s := screen{Name: d.Name, Model: d.Model, W: d.W, H: d.H, Inch: d.Inch}
	if s.Inch == 0 {
		s.Inch = 24
		if s.aspect() > 2 {
			s.Inch = 34
		}
	}
	return s
}

// suggest is what the page starts with. What the pilot has measured stays, as long as it is the same monitor.
func suggest(all []display, names map[string]string, old *desk) desk {
	d := desk{Distance: 70, Gap: 2}
	if old != nil {
		if old.fits(all) {
			return *old
		}
		d.Distance, d.Gap, d.Closer = old.Distance, old.Gap, old.Closer
		d.Kind, d.Lean, d.Throw, d.Apart = old.Kind, old.Lean, old.Throw, old.Apart
		names = old.names()
		for _, place := range []string{"links2", "rechts2"} { // without it the others can stay
			if !slices.ContainsFunc(all, func(d display) bool { return d.Name == names[place] }) {
				delete(names, place)
			}
		}
	}
	if crossed(all, names) { // Windows gives the names anew when monitors are changed, so this may well be the old order
		names = nil
	}
	for place, one := range spots(all, names, false) {
		s := screenOf(one)
		if old != nil {
			for _, was := range old.screens() {
				if was.is(one) {
					s.Inch = was.Inch
				}
			}
		}
		*d.at(place) = s
	}
	return d
}

// crossed tells whether both outer monitors lie on the other side than Windows says.
func crossed(all []display, names map[string]string) bool {
	x := func(place string) (int, bool) {
		i := slices.IndexFunc(all, func(d display) bool { return d.Name == names[place] })
		if i < 0 {
			return 0, false
		}
		return all[i].X, true
	}
	l, okL := x("links")
	m, okM := x("mitte")
	r, okR := x("rechts")
	return okL && okM && okR && l > m && r < m
}

// shape is what the frames need to know of the monitors.
func shape(shown map[string]display, d *desk) cockpit.Desk {
	out := cockpit.Usual
	for place, to := range map[string]*float64{"links2": &out.FarLeft, "links": &out.Left, "mitte": &out.Middle, "rechts": &out.Right, "rechts2": &out.FarRight} {
		if s, ok := shown[place]; ok && s.H > 0 {
			*to = float64(s.W) / float64(s.H)
		}
	}
	if d != nil {
		if h := d.Middle.high(); h > 0 {
			out.Gap = d.Gap / h
		}
	}
	return out
}

// A plan is what the simulator has to be set to.
type plan struct {
	Height      float64 // of its picture in degrees, as it really is
	Life        float64 // the same with everything as large as in life
	Left, Right float64 // how far outwards the pictures really look
	Zoom        float64 // InitialZoom of the camera
	SetLeft     float64 // what the simulator must be told for that
	SetRight    float64
	// The same for the outermost ones, and whether one of them had to stay behind what it should.
	FarLeft, FarRight       float64
	SetFarLeft, SetFarRight float64
	Short                   bool
}

// The simulator's picture is not as high as documented, and it turns the extra windows less far than it is told, both
// depending on the zoom. Measured in MSFS 2020 at .257 (40.3 degrees, .91 of the angle) and at .173 (29.3 and .7085); in
// between and somewhat beyond, a power fits, also the 68 degrees at full zoom out.
const knownZoom, knownHeight, knownTurn, heightPower, turnPower = .257, 40.3, .91, .803, .632

// turned is how far a window really turns for each degree that the simulator is told.
func turned(zoom float64) float64 { return knownTurn * math.Pow(zoom/knownZoom, turnPower) }

// mostTurn is the most that the simulator can be told.
const mostTurn = 180

func (d desk) plan() plan {
	tan := func(v float64) float64 { return math.Tan(v * math.Pi / 360) }
	size := func(t float64) float64 { return 360 / math.Pi * math.Atan(t) }
	var p plan
	p.Life = size(d.Middle.high() / 2 / d.Distance)
	p.Height = min(max(size(tan(p.Life)*1.1*(1-d.Closer/100)), 18), 62) // a little more than life-size shows more of the world
	p.Zoom = knownZoom * math.Pow(p.Height/knownHeight, 1/heightPower)
	turn := turned(p.Zoom)
	s := cockpit.Desk{Middle: d.Middle.aspect(), Gap: d.Gap / d.Middle.high()}
	far := func(inner, outer screen, at, fine float64) (float64, float64) {
		real := at + s.Beyond(p.Height, inner.aspect(), outer.aspect()) + fine
		if real > mostTurn*turn {
			real, p.Short = mostTurn*turn, true
		}
		return real, math.Round(real/turn*10) / 10
	}
	if d.Left.Name != "" {
		p.Left = s.Between(p.Height, d.Left.aspect()) + d.FineLeft
		p.SetLeft = math.Round(p.Left/turn*10) / 10
		if d.FarLeft.Name != "" {
			p.FarLeft, p.SetFarLeft = far(d.Left, d.FarLeft, p.Left, d.FineFarLeft)
		}
	}
	if d.Right.Name != "" {
		p.Right = s.Between(p.Height, d.Right.aspect()) + d.FineRight
		p.SetRight = math.Round(p.Right/turn*10) / 10
		if d.FarRight.Name != "" {
			p.FarRight, p.SetFarRight = far(d.Right, d.FarRight, p.Right, d.FineFarRight)
		}
	}
	return p
}

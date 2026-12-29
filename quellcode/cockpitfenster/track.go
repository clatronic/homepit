package main

// What the pilot has set for Headtracking: the head turns the view in the simulator's own cockpit, see track_windows.go.

import (
	"encoding/json"

	"cockpitfenster/blick"
)

type track struct {
	On                 bool
	Eye                int     // what sees the head: 1 the phone, 2 a webcam here
	Far, Calm          float64 // percent of what is usual
	Lean               bool    // the view also moves with the head
	High, Ahead, Right float64 // where the pilot sits, centimetres from the simulator's own place
}

var usualTrack = track{Eye: 1, Far: 100, Calm: 100, Lean: true}

func (t track) sound() track {
	if t.Eye != 2 {
		t.Eye = 1
	}
	t.Far, t.Calm = min(max(t.Far, 50), 150), min(max(t.Calm, 50), 200)
	for _, v := range []*float64{&t.High, &t.Ahead, &t.Right} {
		*v = min(max(*v, -30), 30)
	}
	return t
}

func (t track) settings() blick.Settings {
	s := blick.Usual
	s.Turn, s.Nod, s.Calm = s.Turn*t.Far/100, s.Nod*t.Far/100, s.Calm*t.Calm/100
	if !t.Lean {
		s.Move = 0
	}
	s.High, s.Forward, s.Side = t.High, t.Ahead, t.Right
	return s.Sound()
}

func (o options) track() track {
	if o.Track == nil {
		return usualTrack
	}
	return o.Track.sound()
}

// with changes what the page names.
func (t track) with(part json.RawMessage) track {
	n := t
	if json.Unmarshal(part, &n) != nil {
		return t
	}
	return n.sound()
}

// steers says whether the simulator shows its cockpit, as far as is known. Everywhere else the landscape would turn with the head.
func steers(sim flight, simCockpit, cabin bool) bool {
	switch {
	case !sim.Sim:
		return true
	case sim.Outside:
		return simCockpit
	}
	return !cabin
}

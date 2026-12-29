package main

import (
	"encoding/json"
	"testing"

	"cockpitfenster/blick"
)

// The page names only what changes, and nothing leaves its limits.
func TestTrack(t *testing.T) {
	var o options
	if o.track() != usualTrack || o.track().settings() != blick.Usual {
		t.Fatal(o.track())
	}
	n := usualTrack.with(json.RawMessage(`{"On":true,"Far":130}`))
	if want := (track{On: true, Eye: 1, Far: 130, Calm: 100, Lean: true}); n != want {
		t.Fatal(n)
	}
	n = n.with(json.RawMessage(`{"Eye":2,"Far":9999,"Calm":-1,"Lean":false,"High":-99,"Ahead":3}`))
	if want := (track{On: true, Eye: 2, Far: 150, Calm: 50, High: -30, Ahead: 3}); n != want {
		t.Fatal(n)
	}
	if s := n.settings(); s.Move != 0 || s.High != -30 || s.Forward != 3 {
		t.Fatal(s)
	}
	if m := n.with(json.RawMessage(`{"Far":"x"}`)); m != n {
		t.Fatal(m)
	}
	dir := t.TempDir()
	o.Track = &n
	if err := o.save(dir); err != nil || loadOptions(dir).track() != n {
		t.Fatal(err, loadOptions(dir).track())
	}
}

// Headtracking rests wherever the landscape would turn with the head.
func TestSteers(t *testing.T) {
	for _, c := range []struct {
		name              string
		sim               flight
		simCockpit, cabin bool
		want              bool
	}{
		{"kein Simulator", flight{}, false, false, true},
		{"normales Cockpit", flight{Sim: true, Usual: true}, false, false, true},
		{"Nur die Landschaft", flight{Sim: true, Outside: true}, false, false, false},
		{"Cockpit auf allen Monitoren", flight{Sim: true, Outside: true}, true, false, true},
		{"Kabinenfenster", flight{Sim: true}, true, true, false},
	} {
		if steers(c.sim, c.simCockpit, c.cabin) != c.want {
			t.Error(c.name)
		}
	}
}

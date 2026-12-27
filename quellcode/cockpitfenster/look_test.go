package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"cockpitfenster/cockpit"
)

func TestAppearance(t *testing.T) {
	var o options
	o.set("view", viewBare)
	o.set("chair", cockpit.Copilot)
	o.set("drops", 2)
	o.setLevel("shake", 60)
	o.setAt("links", own{Choice: map[string]int{"dirt": 0}, Level: map[string]float64{"mirror": 40}})
	o.All.Near = 5
	o.Of = "other"
	sim := flight{Sim: true, Outside: true, Camera: "seatfo-free"}
	a := o.appearance(sim, "de")
	if a.Text != "Nur die Landschaft, Platz: Copilot, Alle Effekte" {
		t.Error(a.Text)
	}
	data, _ := json.Marshal(a)
	var back appearance
	if err := json.Unmarshal(append(data[:len(data)-1], `,"Name":"Zu zweit"}`...), &back); err != nil {
		t.Fatal(err)
	}
	n := options{Of: "other", Desk: &desk{Distance: 80}}
	n.set("ice", 0)
	n.set("drops", 0)
	n.setAt("rechts", own{Choice: map[string]int{"dirt": 0}})
	n.take(back)
	if got := n.appearance(sim, "de"); !reflect.DeepEqual(got, a) || n.Desk == nil || n.Desk.Distance != 80 {
		t.Errorf("%+v\n%+v", got, a)
	}
	n.Of, n.All = "third", cockpit.Adjust{Near: 1}
	n.take(back)
	if n.All.Near != 1 || n.Seats["other"].All.Near != 5 {
		t.Errorf("another aircraft: %+v %+v", n.All, n.Seats)
	}
	var empty options
	empty.take(appearance{Choice: map[string]int{"nonsense": 3, "view": 99, "drops": -4}, Own: map[string]own{"unten": {}}})
	if len(empty.Choice) != 0 || len(empty.Own) != 0 {
		t.Errorf("nonsense: %+v", empty)
	}
	for _, k := range []string{"glow", "mirror", "dirt", "wipers", "ice", "flash"} {
		o.set(k, 0)
	}
	if s := o.appearance(sim, "de").Text; s != "Nur die Landschaft, Platz: Copilot, Regentropfen, Wackeln" {
		t.Error(s)
	}
	sim.Outside = false
	if s := o.appearance(sim, "de").Text; s != "Normales Cockpit" {
		t.Error(s)
	}
	sim.Camera = "wing-left"
	if a := o.appearance(sim, "de"); a.Text != "Kabinenfenster" || a.Cabin != "wing-left" {
		t.Error(a)
	}
}

func TestReady(t *testing.T) {
	for _, c := range []struct {
		set, missing bool
		f            flyState
		err          error
		want         string
	}{{want: "none"}, {set: true, missing: true, want: "missing"}, {set: true, err: errors.New("x"), want: "undone"}, {set: true, f: flyState{Pending: true}, want: "pending"}, {set: true, want: "none"}, {set: true, f: flyState{Failed: "x"}, want: "undone"},
		{set: true, f: flyState{Setups: []flySetup{{Name: setupName}}, Same: true, Done: true}, want: "ok"}} {
		if got, say := ready(c.set, c.missing, c.f, c.err, desk{Distance: 70}); got != c.want || say == "" {
			t.Errorf("%+v: %s %s", c, got, say)
		}
	}
}

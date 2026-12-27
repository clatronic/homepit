package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestMatchRunway(t *testing.T) {
	near := airportsNear(50.0275, 8.5342)
	if len(near) == 0 || near[0].ident != "EDDF" {
		t.Fatalf("Frankfurt nicht gefunden: %v", near)
	}
	var c *runwayEnd
	for i, r := range near[0].ends {
		if r.Name == "07C" {
			c = &near[0].ends[i]
		}
	}
	if c == nil || math.Abs(c.Course-69.6) > 1 || math.Abs(c.Length-4000) > 60 {
		t.Fatalf("07C: %+v", c)
	}
	// 400 m down the runway, 5 m right of the centre line
	sin, cos := math.Sincos(c.Course * math.Pi / 180)
	e, n := 400*sin+5*cos, 400*cos-5*sin
	ke, kn := offset(c.Lat, c.Lon, c.Lat+0.01, c.Lon+0.01)
	lat, lon := c.Lat+n/kn*0.01, c.Lon+e/ke*0.01
	r := matchRunway(near[0].ends, lat, lon, 66)
	if r == nil || r.Name != "07C" {
		t.Fatalf("falsche Bahn: %+v", r)
	}
	along, side := r.place(lat, lon)
	if math.Abs(along-400) > 1 || math.Abs(side-5) > 0.2 {
		t.Errorf("Lage %.1f %.1f", along, side)
	}
	if r := matchRunway(near[0].ends, lat, lon, 246); r == nil || r.Name != "25C" {
		t.Errorf("Gegenrichtung: %+v", r)
	}
	if r := matchRunway(near[0].ends, lat, lon, 160); r != nil {
		t.Errorf("quer: %+v", r)
	}
}

func TestSinkRate(t *testing.T) {
	sim := func(f float64) *float64 { return &f }
	for _, c := range []struct {
		in   contact
		want float64
	}{{contact{VS: -200, Sim: sim(210)}, 210}, {contact{VS: -200, Sim: sim(900)}, 200}, {contact{VS: -200, Sim: sim(0)}, 200}, {contact{VS: -200}, 200}, {contact{VS: 20}, 0}} {
		if got := sinkRate(c.in); got != c.want {
			t.Errorf("%+v: %v", c.in, got)
		}
	}
	if _, _, ok := touchdown(json.RawMessage(`{"cols":["t"],"s":[[1]],"contacts":[]}`)); ok {
		t.Error("leere Aufzeichnung angenommen")
	}
}

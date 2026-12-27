package main

import (
	"encoding/json"
	"testing"

	"cockpitfenster/cockpit"
)

func TestSeats(t *testing.T) {
	var o options // as saved before there were several aircraft
	json.Unmarshal([]byte(`{"All":{"Near":5},"Each":{"links":{"Turn":2}}}`), &o)
	if o.sit("") || o.sit(firstSeat) || o.All.Near != 5 {
		t.Error("the first aircraft lost its settings", o)
	}
	if !o.sit("747") || o.All != (cockpit.Adjust{}) || len(o.Each) != 0 {
		t.Error("the next one does not start with the suggestion", o)
	}
	o.All.High = 3
	d, _ := json.Marshal(o)
	o = options{}
	json.Unmarshal(d, &o)
	if o.sit(firstSeat); o.All.Near != 5 || o.Each["links"].Turn != 2 {
		t.Error(o)
	}
	if o.sit("747"); o.All != (cockpit.Adjust{High: 3}) || len(o.Seats) != 1 {
		t.Error(o)
	}
	o.All = cockpit.Adjust{}
	if o.sit(firstSeat); len(o.Seats) != 0 {
		t.Error("keeps what was reset", o)
	}
}

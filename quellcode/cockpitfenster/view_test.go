package main

import (
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"cockpitfenster/cockpit"
)

func TestFromSeat(t *testing.T) {
	var o options
	o.set("view", viewSeat)
	d := screenDesk()
	o.Desk = &d
	p := d.plan()
	s := cockpit.Desk{Left: d.Left.aspect(), Middle: d.Middle.aspect(), Right: d.Right.aspect(), Gap: d.Gap / d.Middle.high()}
	for place, turn := range map[string]float64{"links": -p.Left, "mitte": 0, "rechts": p.Right} {
		v := o.look(cockpit.Plain, place, s, p.Zoom*140)
		if math.Abs(v.Turn-turn) > .05 || math.Abs(v.Height-p.Height) > .05 {
			t.Errorf("%s: the frames are not where the landscape is: %+v, %+v", place, v, p)
		}
		if v.X != cockpit.Plain.Seat.X || v.Z != cockpit.Plain.Seat.Z || v.Y != cockpit.Plain.SeatHeight {
			t.Errorf("%s: not from the seat: %+v", place, v)
		}
	}
	if o.ahead(cockpit.Plain) != 0 {
		t.Error("the head moves askew")
	}
}

func TestSeatHasItsOwnSliders(t *testing.T) {
	var o options
	o.All.Near = 5 // from before there was a choice
	o.set("view", viewFill)
	o.sit(o.seatOf(""))
	o.set("view", viewSeat)
	if o.sit(o.seatOf("")); o.All.Near != 0 {
		t.Error("the seat takes the sliders of the other view", o)
	}
	o.All.High = -3
	if o.sit(o.seatOf(firstSeat)) {
		t.Error("the same aircraft twice", o)
	}
	o.set("view", viewFill)
	if o.sit(o.seatOf("")); o.All.Near != 5 || o.All.High != 0 {
		t.Error(o)
	}
}

func screenDesk() desk {
	return desk{Left: screen{Name: "a", W: 1920, H: 1080, Inch: 27}, Middle: screen{Name: "b", W: 3440, H: 1440, Inch: 34},
		Right: screen{Name: "c", W: 1920, H: 1080, Inch: 24}, Distance: 70, Gap: 2, FineRight: 1}
}

func TestModes(t *testing.T) {
	d := cockpit.Usual
	d.FarLeft, d.FarRight = 16./9, 16./9
	for mode := range featureOf("view").Modes {
		if mode+1 == viewBare {
			continue
		}
		var o options
		o.set("view", mode+1)
		// each window shows some glass and some frame
		for _, place := range allPlaces {
			w := 160
			if place == "mitte" {
				w = 215
			}
			px, open := cockpit.Plain.Model().Frame(o.look(cockpit.Plain, place, d, 24.2), w, 90, false), 0
			for i := 3; i < len(px); i += 4 {
				if px[i] == 0 {
					open++
				}
			}
			least := .25
			if place == "links2" || place == "rechts2" { // the wall behind the window comes in
				least = .15
			}
			if share := float64(open) / float64(w*90); share < least || share > .97 {
				t.Errorf("mode %d %s: %.2f of the picture is glass", mode+1, place, share)
			}
		}
	}
	shown := map[string]display{"links": {}, "mitte": {}, "rechts": {}}
	if p := previews(options{}, cockpit.Plain, d, shown, 24.2); len(p) != len(featureOf("view").Modes)+1 {
		t.Error(len(p), "pictures")
	} else if dir := os.Getenv("VORSCHAU"); dir != "" {
		for i, one := range p {
			b, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(one, "data:image/jpeg;base64,"))
			os.WriteFile(fmt.Sprintf("%s/modus-%d.jpg", dir, i+1), b, 0o644)
		}
	}
}

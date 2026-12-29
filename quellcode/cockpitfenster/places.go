package main

// Which monitor shows which window of the cockpit, and what the pilot has set.

import (
	"cmp"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"cockpitfenster/cockpit"
	"cockpitfenster/kopf"
)

type options struct {
	Choice map[string]int     // of the features, see mode
	Level  map[string]float64 // their sliders
	Own    map[string]own     `json:",omitempty"` // what is different on one monitor, by its place
	Swap   bool               // left and right the other way round
	// Where the eyes are: for all windows together, and for each one on top of that.
	All  cockpit.Adjust
	Each map[string]cockpit.Adjust
	Desk *desk `json:",omitempty"` // as the pilot has set it up, nil before that
	// All and Each belong to the aircraft Of, Seats keeps those of the others. Before there were several it was the A32NX.
	Of    string          `json:",omitempty"`
	Seats map[string]seat `json:",omitempty"`
	Head  int             `json:",omitempty"` // the way of following the head that was on last

	Track *track `json:",omitempty"` // Headtracking, nil before the pilot has set anything

	unread bool // the file is there but could not be read
}

// A seat is how the pilot has set the view in one aircraft.
type seat struct {
	All  cockpit.Adjust
	Each map[string]cockpit.Adjust
}

const firstSeat = "flybywire_a320_neo"

// sit takes the settings of another aircraft, and says whether there was anything to do.
func (o *options) sit(of string) bool {
	if o.Of == "" {
		o.Of = firstSeat
	}
	if of == "" || of == o.Of {
		return false
	}
	if o.Seats == nil {
		o.Seats = map[string]seat{}
	}
	if o.Seats[o.Of] = (seat{o.All, o.Each}); o.All == (cockpit.Adjust{}) && len(o.Each) == 0 {
		delete(o.Seats, o.Of)
	}
	n := o.Seats[of]
	delete(o.Seats, of)
	o.Of, o.All, o.Each = of, n.All, maps.Clone(n.Each)
	return true
}

func (o options) copy() options {
	o.Seats, o.Own = maps.Clone(o.Seats), maps.Clone(o.Own) // setAt never changes an entry of Own
	o.Each, o.Choice, o.Level = maps.Clone(o.Each), maps.Clone(o.Choice), maps.Clone(o.Level)
	return o
}

func (o options) look(p *cockpit.Plane, place string, d cockpit.Desk, height float64) cockpit.View {
	switch o.mode("view") {
	case viewSeat, viewOriginal, viewCockpit, viewBare:
		return p.FromPlace(o.chair(), place, o.outside(d, height), o.All, o.Each[place])
	case viewOwn:
		return p.Own(place, d, o.All, o.Each[place])
	}
	return p.Look(place, d, o.All, o.Each[place])
}

// outside is what the simulator shows. height is what flyPad Remote has written for it, see chosen.
func (o options) outside(d cockpit.Desk, height float64) cockpit.Outside {
	h := knownHeight * math.Pow(height/140/knownZoom, heightPower)
	out := cockpit.Outside{Height: h, Left: d.Between(h, d.Left), Right: d.Between(h, d.Right)}
	if o.Desk != nil {
		out.Left, out.Right = out.Left+o.Desk.FineLeft, out.Right+o.Desk.FineRight
	}
	most := mostTurn * turned(height/140)
	if d.FarLeft > 0 {
		out.FarLeft = out.Left + d.Beyond(h, d.Left, d.FarLeft)
	}
	if d.FarRight > 0 {
		out.FarRight = out.Right + d.Beyond(h, d.Right, d.FarRight)
	}
	if o.Desk != nil {
		out.FarLeft, out.FarRight = out.FarLeft+o.Desk.FineFarLeft, out.FarRight+o.Desk.FineFarRight
	}
	out.FarLeft, out.FarRight = min(out.FarLeft, most), min(out.FarRight, most)
	return out
}

// The sliders of the view are kept for each mode. This marks them; the mode that was there first has no mark.
var marks = map[int]string{viewSeat: " vom Sitz", viewOwn: " drei Fenster", viewOriginal: " vom Sitz", viewCockpit: " vom Sitz", viewBare: " vom Sitz"}

// The same for the views from a seat that is not the captain's.
var chairMarks = map[int]string{cockpit.Middle: " zwischen den Sitzen", cockpit.Copilot: " vom Copiloten"}

// chair is the place that all monitors look from. The two views that move each window by itself are made for the captain.
func (o options) chair() int {
	if m := o.mode("view"); m == viewFill || m == viewOwn {
		return cockpit.Captain
	}
	return o.mode("chair")
}

// seatOf is the name under which the settings of the view are kept. Without an aircraft it stays the last one.
func (o options) seatOf(craft string) string {
	if craft == "" {
		craft = cmp.Or(o.Of, firstSeat)
		for _, all := range []map[int]string{marks, chairMarks} {
			for _, m := range all {
				craft = strings.TrimSuffix(craft, m)
			}
		}
	}
	return craft + cmp.Or(chairMarks[o.chair()], marks[o.mode("view")])
}

// ahead is where the pilot looks on the middle monitor.
func (o options) ahead(p *cockpit.Plane) float64 {
	if m := o.mode("view"); m == viewFill || m == viewOwn {
		return p.Front.Turn
	}
	return 0
}

// moved adds how far the head has moved. Its ahead is towards the middle monitor.
func moved(v cockpit.View, ahead float64, by kopf.Shift) cockpit.View {
	s, c := math.Sincos(ahead * math.Pi / 180)
	v.X += by.Right*c + by.Ahead*s
	v.Z += by.Ahead*c - by.Right*s
	v.Y += by.Up
	return v
}

// light is the pilot's correction of the brightness in percent.
func (o options) light(place string) float64 {
	return min(max(o.All.Light+o.Each[place].Light, -80), 80)
}

func loadOptions(dir string) (o options) {
	data, err := readFile(filepath.Join(dir, "cockpitfenster.json"))
	switch {
	case err != nil && !errors.Is(err, os.ErrNotExist): // it is there, so it must not be overwritten with nothing
		log.Printf("cockpitfenster.json: %v", err)
		o.unread = true
	case err == nil:
		if err := json.Unmarshal(data, &o); err != nil { // a copy, the next change overwrites it
			log.Printf("cockpitfenster.json: %v", err)
			o = options{}
			if broken := filepath.Join(dir, "cockpitfenster.json.defekt"); !exists(broken) {
				os.WriteFile(broken, data, 0o600)
			}
		}
	}
	if v, ok := o.Choice["plane"]; ok && v == 0 { // it could be turned off once, then the frames were the neutral ones
		o.Choice["plane"] = framesPlain
	}
	if o.Choice["view"] == viewBetween { // it was a view of its own once
		o.set("view", viewBetween)
	}
	if o.Desk != nil && o.Desk.check() != nil {
		o.Desk = nil
	}
	return o
}

// readFile waits a little for a file that another program holds, a virus scanner for example.
func readFile(name string) (data []byte, err error) {
	for i := 0; i < 20; i++ {
		if data, err = os.ReadFile(name); err == nil || errors.Is(err, os.ErrNotExist) {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	return data, err
}

func (o options) save(dir string) error {
	if o.unread {
		return errors.New("the old settings could not be read, so they are kept")
	}
	data, err := json.Marshal(o)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The old file stays until the new one is whole.
	name := filepath.Join(dir, "cockpitfenster.json")
	f, err := os.OpenFile(name+".neu", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err == nil {
		for i := 0; i < 10; i++ {
			if err = os.Rename(name+".neu", name); err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if err != nil {
		os.Remove(name + ".neu")
	}
	return err
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

const usualHeight = 44.8 // of the picture outside, .32 * 140, see usualZoom in camera.go of the service

// chosen reads from flyPad Remote which monitors the pilot has named, and how high the simulator's picture is in degrees.
func chosen(dir string) (on map[string]string, height float64) {
	height = usualHeight
	var s struct {
		Monitors struct {
			Setups []struct {
				Count               int
				Side                string
				Left, Middle, Right struct{ On string }
				FarLeft, FarRight   struct{ On string }
			}
			Active int
			Done   *struct{}
			Zoom   string
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil || json.Unmarshal(data, &s) != nil {
		return nil, height
	}
	// The zoom of the cameras for several monitors, see camera.go there.
	if z, err := strconv.ParseFloat(s.Monitors.Zoom, 64); err == nil && s.Monitors.Done != nil && z > .08 && z < .55 {
		height = z * 140
	}
	if s.Monitors.Active < 0 || s.Monitors.Active >= len(s.Monitors.Setups) {
		return nil, height
	}
	c := s.Monitors.Setups[s.Monitors.Active]
	on = map[string]string{"mitte": c.Middle.On}
	if c.Count == 3 || c.Count == 2 && c.Side == "left" {
		on["links"] = c.Left.On
	}
	if c.Count == 3 || c.Count == 2 && c.Side == "right" {
		on["rechts"] = c.Right.On
	}
	if on["links"] != "" && c.FarLeft.On != "" {
		on["links2"] = c.FarLeft.On
	}
	if on["rechts"] != "" && c.FarRight.On != "" {
		on["rechts2"] = c.FarRight.On
	}
	return on, height
}

// spots gives each monitor its window. What was chosen in flyPad Remote counts if those monitors are plugged in. Otherwise
// the widest monitor is the middle one, and the next ones to its left and right are the sides. More than three are never
// taken without asking: a further one may well show the instruments.
func spots(all []display, chosen map[string]string, swap bool) map[string]display {
	out := map[string]display{}
	for place, name := range chosen {
		i := slices.IndexFunc(all, func(d display) bool { return d.Name == name })
		if i < 0 || slices.ContainsFunc(mapValues(out), func(d display) bool { return d.Name == name }) {
			out = map[string]display{}
			break
		}
		out[place] = all[i]
	}
	if len(out) == 0 && len(all) > 0 {
		wide := func(d display) float64 { return float64(d.W) / float64(max(d.H, 1)) }
		order := slices.Clone(all)
		slices.SortStableFunc(order, func(a, b display) int { return a.X - b.X })
		mid := 0
		for i, d := range order {
			// Of several equal ones the main monitor, if there is one among them.
			if w, best := wide(d), wide(order[mid]); w > best+.05 || w > best-.05 && d.Main && !order[mid].Main {
				mid = i
			}
		}
		// Three equal ones in a row: the middle one is in the middle, whichever Windows calls the main one.
		if len(order) == 3 && order[0].W == order[1].W && order[1].W == order[2].W && order[0].H == order[1].H && order[1].H == order[2].H &&
			beside(order[0], order[1]) && beside(order[1], order[2]) {
			mid = 1
		}
		m := order[mid]
		order = slices.DeleteFunc(order, func(d display) bool { return d.Name != m.Name && !beside(d, m) }) // above or below, for the instruments
		mid = slices.IndexFunc(order, func(d display) bool { return d.Name == m.Name })
		out["mitte"] = m
		rest := slices.Delete(slices.Clone(order), mid, mid+1)
		switch {
		case mid > 0 && mid < len(order)-1:
			out["links"], out["rechts"] = order[mid-1], order[mid+1]
		case len(rest) > 1: // both lie on the same side, Windows does not know better
			out["links"], out["rechts"] = rest[0], rest[1]
		case len(rest) == 1 && mid > 0:
			out["links"] = rest[0]
		case len(rest) == 1:
			out["rechts"] = rest[0]
		}
	}
	if swap {
		other := map[string]display{}
		for place, d := range out {
			other[cmp.Or(mirrored[place], place)] = d
		}
		out = other
	}
	return out
}

// beside tells whether two monitors stand next to each other and not one above the other.
func beside(a, b display) bool {
	return 2*(min(a.X+a.W, b.X+b.W)-max(a.X, b.X)) < min(a.W, b.W)
}

// there takes out the monitors that are not connected and tells whether any is left.
func there(chosen map[string]string, all []display) bool {
	for place, name := range chosen {
		if !slices.ContainsFunc(all, func(d display) bool { return d.Name == name }) {
			delete(chosen, place)
		}
	}
	return len(chosen) > 0
}

func mapValues(m map[string]display) (out []display) {
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

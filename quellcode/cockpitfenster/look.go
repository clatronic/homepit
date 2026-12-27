package main

// All that makes up how it looks, for flyPad Remote: It keeps it together with its own pages under one name and brings it
// back later. How the monitors are set up is not part of it.

import (
	"maps"
	"slices"
	"strings"

	"cockpitfenster/cockpit"
)

type appearance struct {
	Choice  map[string]int
	Level   map[string]float64
	Own     map[string]own
	All     cockpit.Adjust
	Each    map[string]cockpit.Adjust
	Of      string // the aircraft that All and Each were set for
	Outside *bool  `json:",omitempty"` // none while no flight is loaded
	Cabin   string `json:",omitempty"` // the camera at a passenger's window
	Text    string `json:",omitempty"` // for people, in their language
}

// appearance is how it looks now. Every feature is in it, so that bringing it back also undoes what is different.
func (o options) appearance(sim flight, lang string) appearance {
	o = o.copy()
	a := appearance{Choice: map[string]int{}, Level: map[string]float64{}, Own: o.Own, All: o.All, Each: o.Each, Of: o.Of}
	if a.Own == nil {
		a.Own = map[string]own{}
	}
	if a.Each == nil {
		a.Each = map[string]cockpit.Adjust{}
	}
	for _, f := range features {
		a.Choice[f.Key] = o.mode(f.Key)
		if f.Level != nil {
			a.Level[f.Key] = o.level(f.Key)
		}
	}
	if sim.Sim {
		outside := sim.Outside
		a.Outside = &outside
		if slices.Contains(cabinCameras, sim.Camera) {
			a.Cabin = sim.Camera
		}
	}
	a.Text = o.sayLook(a.Outside, a.Cabin, lang)
	return a
}

// take sets everything but the camera. What is not in there, or not known, stays as it is.
func (o *options) take(a appearance) {
	for key, m := range a.Choice {
		o.set(key, m)
	}
	for key, l := range a.Level {
		o.setLevel(key, l)
	}
	if a.Own != nil {
		o.Own = nil
		for place, w := range a.Own {
			o.setAt(place, w)
		}
	}
	if a.Each == nil {
		return
	}
	all, each := a.All.Within(), map[string]cockpit.Adjust{}
	for _, place := range allPlaces {
		if v := a.Each[place].Within(); v != (cockpit.Adjust{}) {
			each[place] = v
		}
	}
	if a.Of == "" || a.Of == o.Of || o.Of == "" && a.Of == firstSeat {
		o.All, o.Each = all, each
		return
	}
	o.Seats = maps.Clone(o.Seats) // for the next time in that aircraft
	if o.Seats == nil {
		o.Seats = map[string]seat{}
	}
	o.Seats[a.Of] = seat{all, each}
}

// sayLook sums it up in a short line.
func (o options) sayLook(outside *bool, cabin, lang string) string {
	in := func(text string, values ...string) string { return say(lang, text, values...) }
	comma := ", "
	if lang == "zh" || lang == "ja" {
		comma = "、"
	}
	if cabin != "" {
		return in("Kabinenfenster")
	}
	if outside != nil && !*outside {
		return in("Normales Cockpit")
	}
	var parts []string
	switch m := o.mode("view"); m {
	case viewBare:
		parts = append(parts, in("Nur die Landschaft"))
	case viewOriginal, viewCockpit:
		parts = append(parts, in("Cockpit"), in(featureOf("view").Modes[m-1]))
	default:
		parts = append(parts, in("Landschaft mit Fensterrahmen"))
	}
	parts = append(parts, in("Platz: {0}", in(featureOf("chair").Modes[o.chair()-1])))
	var on, off []string
	for _, f := range features {
		if f.Group != "Stimmung" && f.Group != "Wetter" {
			continue
		}
		if o.on(f.Key) {
			on = append(on, in(f.Name))
		} else {
			off = append(off, in(f.Name))
		}
	}
	switch {
	case o.simCockpit() && o.mode("frames") != 2, !o.on("frames"): // nothing is drawn there
	case len(off) == 0:
		parts = append(parts, in("Alle Effekte"))
	case len(on) == 0:
		parts = append(parts, in("Keine Effekte"))
	case len(on) <= len(off):
		parts = append(parts, on...)
	default:
		parts = append(parts, in("Ohne: {0}", strings.Join(off, comma)))
	}
	return strings.Join(parts, comma)
}

func (o options) simCockpit() bool {
	m := o.mode("view")
	return m == viewOriginal || m == viewCockpit
}

// ready says for a traffic light whether the monitors are set up.
func ready(set, missing bool, f flyState, err error, d desk) (state, text string) {
	switch {
	case !set:
		return "none", "Die Monitore sind noch nicht eingerichtet."
	case missing:
		return "missing", "Ein eingerichteter Monitor fehlt. Schalte ihn ein oder richte neu ein."
	case err != nil:
		return "undone", err.Error()
	case f.Pending:
		return "pending", "Vorgemerkt. Beende den Simulator einmal ganz und starte ihn neu, dann gilt die neue Ansicht."
	}
	if !f.Done && f.Failed == "" { // it has been undone
		return "none", "Die Monitore sind noch nicht eingerichtet."
	}
	if text, done := f.step(d); !done {
		return "undone", text
	}
	return "ok", "Die Monitore sind eingerichtet."
}

package main

// What the pilot has set differently on a single monitor. Whatever is not set there is as on all of them.

import (
	"maps"
	"slices"
)

// The places of the monitors from left to right. links2 and rechts2 stand further out, few pilots have them.
var allPlaces = []string{"links2", "links", "mitte", "rechts", "rechts2"}

var mirrored = map[string]string{"links2": "rechts2", "links": "rechts", "rechts": "links", "rechts2": "links2"}

// How far a monitor can differ in a feature. Empty means not at all.
const (
	eachOff = "aus"  // it can only do without
	eachOwn = "ganz" // everything can be different
)

type own struct {
	Choice map[string]int     `json:",omitempty"`
	Level  map[string]float64 `json:",omitempty"`
}

const asAll = -1 // instead of a mode: no longer different

// modeAt is mode on that monitor.
func (o options) modeAt(place, key string) int {
	all, f := o.mode(key), featureOf(key)
	v, ok := o.Own[place].Choice[key]
	if !ok || f == nil || v < 0 {
		return all
	}
	switch {
	case f.Each == eachOff && v == 0:
		return 0
	case f.Each == eachOwn && v <= max(len(f.Modes), 1) && (v > 0 || !f.Always):
		return v
	}
	return all
}

// framesMode is the mode of "plane" on a monitor, or on all of them, as the view has it: one of them does without.
func (o options) framesMode(place string) int {
	switch {
	case o.mode("view") == viewBare:
		return framesNone
	case place == "":
		return o.mode("plane")
	}
	return o.modeAt(place, "plane")
}

// zooms tells whether the wheel of the mouse may change the zoom. Frames that the addon draws only fit at the usual one.
func (o options) zooms() bool {
	switch o.mode("view") {
	case viewOriginal, viewCockpit, viewBare:
		return o.on("wheel")
	}
	return false
}

func (o options) onAt(place, key string) bool { return o.modeAt(place, key) > 0 }

func (o options) levelAt(place, key string) float64 {
	f := featureOf(key)
	if v, ok := o.Own[place].Level[key]; ok && f != nil && f.Each == eachOwn && f.Level != nil && v >= f.Level.Least && v <= f.Level.Most {
		return v
	}
	return o.level(key)
}

// setAt takes what the page wants for one monitor.
func (o *options) setAt(place string, want own) {
	if !slices.Contains(allPlaces, place) {
		return
	}
	now := own{map[string]int{}, map[string]float64{}}
	maps.Copy(now.Choice, o.Own[place].Choice)
	maps.Copy(now.Level, o.Own[place].Level)
	for key, m := range want.Choice {
		switch f := featureOf(key); {
		case f == nil || f.Each == "" || m > max(len(f.Modes), 1) || m == 0 && f.Always:
		case m < 0 || m > 0 && f.Each == eachOff:
			delete(now.Choice, key)
			delete(now.Level, key)
		default:
			now.Choice[key] = m
		}
	}
	for key, v := range want.Level {
		if f := featureOf(key); f != nil && f.Each == eachOwn && f.Level != nil && v == v {
			now.Level[key] = min(max(v, f.Level.Least), f.Level.Most)
		}
	}
	next := maps.Clone(o.Own) // others may still read the old one
	if next == nil {
		next = map[string]own{}
	}
	if next[place] = now; len(now.Choice)+len(now.Level) == 0 {
		delete(next, place)
	}
	o.Own = next
}

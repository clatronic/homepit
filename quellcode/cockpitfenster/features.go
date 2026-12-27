package main

// Everything that the pilot can turn on and off. The page draws itself from this list, so a new feature needs an entry
// here and asks o.opt.on("key") where it does its work.

import (
	"slices"

	"cockpitfenster/cockpit"
)

type feature struct {
	Key, Name, Text string
	Group           string
	Texts           []string `json:",omitempty"` // about each mode
	Modes           []string // what "on" can mean, the first one is usual. Without any it is just on.
	Off             bool     // unless the pilot turns it on
	Always          bool     // cannot be turned off
	Level           *level   // a slider below
	Button          string   // text of a button below, see overlay.press
	Hot             string   // the keys that turn it on and off
	Each            string   // how far a single monitor can differ, see own.go
}

type level struct {
	Name, Unit               string
	Least, Most, Step, Usual float64
}

// modes of "view"
const (
	viewSeat = iota + 1
	viewFill
	viewOwn
	viewBetween  // nowadays viewSeat with a chair, see set
	viewOriginal // the simulator's cockpit without the instruments
	viewCockpit  // and with them
	viewBare     // no aircraft at all
)

// modes of "plane"
const (
	framesOfCraft = iota + 1
	framesPlain
	framesNone
)

var features = []feature{
	{Key: "frames", Group: "Fenster", Name: "Rahmen und Effekte zeigen", Text: "Der Hauptschalter für alles, was HomePit über das Bild vom Simulator legt.", Modes: []string{"Nur über der Landschaft", "Immer"}, Hot: "Strg+Alt+F", Each: eachOff},
	{Key: "plane", Group: "Fenster", Name: "Fensterrahmen", Modes: []string{"Aus dem Flugzeug", "Neutral", "Ohne Rahmen"}, Always: true, Each: eachOwn}, // its text says how things stand, see featuresNow
	{Key: "view", Group: "Blick", Name: "Ansicht", Always: true, Modes: []string{"Vom Sitz", "Großes Fenster", "Drei Fenster", "Zwischen den Sitzen", "Ohne Instrumente", "Über alle Monitore", "Nur die Landschaft"}, // the page shows them as cards
		Texts: []string{"Wie im Flugzeug. Wechselst du ins normale Cockpit, bleibt alles an seinem Platz.",
			"Die Frontscheibe füllt den mittleren Monitor, das Seitenfenster den linken.",
			"Jeder Monitor hat seine eigene Scheibe und seinen eigenen Blickpunkt.",
			"Der Mittelpfosten steht in der Mitte, die beiden Frontscheiben links und rechts davon.",
			"Nur Fenster und Wände des Cockpits, mit den Regentropfen vom Simulator. Nur im A320.",
			"Das Cockpit in voller Breite, von Monitor zu Monitor ohne Sprung. Nur im A320.",
			""}},
	{Key: "chair", Group: "Blick", Name: "Von welchem Platz?", Always: true, Modes: []string{"Captain", "Mitte", "Copilot"}},
	{Key: "wheel", Group: "Blick", Name: "Zoom mit dem Mausrad", Text: "Drehst du am Rad, siehst du mehr oder weniger von der Landschaft. Nur im normalen Zoom gehen die Bilder von Monitor zu Monitor nahtlos weiter.", Button: "Normaler Zoom"},
	{Key: "menus", Group: "Fenster", Name: "Menüs freihalten", Text: "Bewegst du die Maus, treten die Rahmen auf diesem Monitor zurück, damit du die Menüs des Simulators siehst. Danach kommen sie von selbst wieder. Auch über anderen Programmen erscheinen sie nicht.",
		Modes: []string{"Solange ein Menü offen ist", "Nur bei Mausbewegung"}, Each: eachOff},
	{Key: "light", Group: "Fenster", Name: "Licht im Cockpit", Text: "Wie hell die Rahmen sind.", Modes: []string{"Wie draußen", "Tag", "Dämmerung", "Nacht"}, Always: true, Each: eachOwn},
	{Key: "head", Group: "Fenster", Name: "Kopfbewegung", Text: "Die Rahmen verschieben sich, wenn du dich bewegst. Eine Webcam sieht, wo dein Kopf ist, an diesem PC oder an einem Laptop.",
		Modes: []string{"Laptop im WLAN", "Webcam an diesem PC"}, Off: true, Level: &level{Name: "Stärke", Unit: "%", Least: 25, Most: 200, Step: 5, Usual: 100}, Button: "Mitte setzen", Hot: "Strg+Alt+K", Each: eachOff},
	{Key: "glow", Group: "Stimmung", Name: "Cockpitlicht bei Nacht", Text: "Die Rahmen leuchten so hell, wie die Lichter an Panel, Decke und Anzeigen eingestellt sind.", Each: eachOwn},
	{Key: "mirror", Group: "Stimmung", Name: "Spiegelung der Instrumente", Text: "Fluglage, Navigation und Systemanzeige (PFD, ND, ECAM) spiegeln sich nachts schwach in der Scheibe.", Level: percent("Stärke", 200), Each: eachOwn},
	{Key: "dirt", Group: "Stimmung", Name: "Schmutz und Insekten", Text: "Schlieren, Ränder von Tropfen und Insekten auf der Scheibe.", Level: percent("Stärke", 150), Each: eachOwn},
	{Key: "drops", Group: "Wetter", Name: "Regentropfen", Text: "Fallen auf die Scheibe, wenn es im Simulator regnet.", Modes: []string{"Wie im Simulator", "Immer"}, Hot: "Strg+Alt+R", Each: eachOwn},
	{Key: "wipers", Group: "Wetter", Name: "Scheibenwischer", Text: "Laufen mit den beiden Schaltern im Deckenpanel und wischen die Tropfen weg.", Modes: []string{"Wie im Simulator", "Langsam", "Schnell"}, Each: eachOwn},
	{Key: "ice", Group: "Wetter", Name: "Eis und Beschlag", Text: "Wächst vom Rand, wenn es kalt ist und die Scheibenheizung aus ist. Mit ihr taut es.", Modes: []string{"Wie im Simulator", "Immer"}, Each: eachOwn},
	{Key: "flash", Group: "Wetter", Name: "Blitze und Blinklichter", Text: "Der Rahmen leuchtet mit jedem Blitz auf, in Wolken und Nebel auch mit den Blinklichtern des Flugzeugs (Strobes).", Each: eachOwn},
	{Key: "shake", Group: "Wetter", Name: "Wackeln", Text: "Bei Turbulenzen und beim Aufsetzen.", Level: percent("Stärke", 200), Each: eachOwn},
}

func percent(name string, most float64) *level {
	return &level{Name: name, Unit: "%", Least: 10, Most: most, Step: 10, Usual: 100}
}

// featuresNow is the list for the page.
func featuresNow(c craft, frames int) []feature {
	out := slices.Clone(features)
	for i := range out {
		if out[i].Key == "plane" {
			out[i].Text, out[i].Button = c.says(), c.button()
			switch frames {
			case framesPlain:
				out[i].Text = "In jedem Flugzeug dieselben schlichten Rahmen."
			case framesNone:
				out[i].Text = "Regen, Wischer, Eis und Schmutz laufen auf der ganzen Scheibe weiter, jeweils mit eigenem Schalter."
			}
		}
	}
	return out
}

func featureOf(key string) *feature {
	if i := slices.IndexFunc(features, func(f feature) bool { return f.Key == key }); i >= 0 {
		return &features[i]
	}
	return nil
}

// mode is 0 for off, otherwise which of the modes, counted from 1.
func (o options) mode(key string) int {
	f := featureOf(key)
	if f == nil {
		return 0
	}
	v, ok := o.Choice[key]
	if ok && v >= 0 && v <= max(len(f.Modes), 1) && (v > 0 || !f.Always) {
		return v
	}
	if f.Off {
		return 0
	}
	return 1
}

func (o options) on(key string) bool { return o.mode(key) > 0 }

func (o options) level(key string) float64 {
	f := featureOf(key)
	if f == nil || f.Level == nil {
		return 0
	}
	if v, ok := o.Level[key]; ok && v >= f.Level.Least && v <= f.Level.Most {
		return v
	}
	return f.Level.Usual
}

func (o *options) set(key string, mode int) {
	if f := featureOf(key); f == nil || mode < 0 || mode > max(len(f.Modes), 1) || mode == 0 && f.Always {
		return
	}
	if o.Choice == nil {
		o.Choice = map[string]int{}
	}
	if key == "view" && mode == viewBetween {
		o.Choice["chair"], mode = cockpit.Middle, viewSeat
	}
	o.Choice[key] = mode
}

func (o *options) setLevel(key string, v float64) {
	f := featureOf(key)
	if f == nil || f.Level == nil || v != v {
		return
	}
	if o.Level == nil {
		o.Level = map[string]float64{}
	}
	o.Level[key] = min(max(v, f.Level.Least), f.Level.Most)
}

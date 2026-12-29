package main

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"cockpitfenster/cockpit"
	"cockpitfenster/flugzeug"
)

// goTexts are those that the program itself says. The ones in the pages are found by their T`…`, see texte.txt.
func goTexts() (out []string) {
	for _, f := range features {
		out = append(out, f.Group, f.Name, f.Text, f.Button)
		out = append(out, f.Modes...)
		out = append(out, f.Texts...)
		if f.Level != nil {
			out = append(out, f.Level.Name)
		}
	}
	for _, c := range []craft{{Busy: true}, {}, {Plane: cockpit.Plain}, {Folder: "x", Err: flugzeug.ErrLocked}, {Folder: "x", Err: flugzeug.ErrNoView}, {Folder: "x", Err: os.ErrInvalid},
		{Folder: "x"}, {Folder: "x", Like: true}, {Folder: "x", Like: true, Restart: true}, {Folder: "x", Like: true, Place: -1}} {
		c.Name = "{0}"
		if s := c.says(); strings.HasPrefix(s, "{0}: ") {
			for i, one := range sentences.Split(strings.ReplaceAll(s[5:], ". ", ".\n"), -1) {
				if i == 0 {
					one = "{0}: " + one
				}
				out = append(out, one)
			}
		} else {
			out = append(out, s)
		}
	}
	out = append(out, "Blick nach draußen für dieses Flugzeug einrichten", "Strg+Alt+{0}", "In jedem Flugzeug dieselben schlichten Rahmen.", "Beende zuerst den Simulator.", "Solange er läuft, überschreibt er diese Einstellungen.",
		"Regen, Wischer, Eis und Schmutz laufen auf der ganzen Scheibe weiter, jeweils mit eigenem Schalter.",
		"HomePit läuft schon. Du findest es unten rechts neben der Uhr.", "Der Blick nach draußen ließ sich nicht einrichten: {0}", "Platz: {0}", "Ohne: {0}",
		// from flyPad Remote, see its monitors.go
		"Richte den Aufbau zuerst neu ein.", "Wähle für „{0}“ aus, welcher angeschlossene Monitor das ist.", "Die Einstellungen des Simulators wurden nicht gefunden.", "Starte ihn einmal, beende ihn wieder und tippe dann noch einmal auf „Eintragen“.", "Die Feinabstimmung geht bis 120 Grad.",
		"Die Einstellungen des Simulators sehen anders aus als erwartet.", "Die Winkel stehen nicht in den Einstellungen des Simulators.", "Versuch es noch einmal.", "Mehr als zwölf Aufbauten gehen nicht.", "Fertig, die Fenster sind angelegt.")
	out = append(out, alignHelp...)
	out = append(out, "Die Kopfkamera läuft schon. Du findest sie unten rechts neben der Uhr.", "Die Kopfkamera kann nicht starten: {0}", "Kamerabild und Einstellungen", "Beenden")
	out = append(out, "kein Community-Ordner gefunden", "kein freier Blick nach draußen gefunden", flugzeug.ErrLocked.Error(), flugzeug.ErrGone.Error())
	out = append(out, menuSettings, menuScreens, menuAlign, menuView, menuFrames, menuRain, menuEnd)
	for _, name := range []string{"desk.go", "beamer.go", "flypad.go", "look.go", "head_windows.go", "fetch.go", "kopf/funk.go", "kopf/kamera_windows.go"} {
		data, _ := os.ReadFile(name)
		for _, m := range germanText.FindAllStringSubmatch(string(data), -1) {
			t := m[1]
			for _, f := range []string{"%.0f", "%08X"} {
				t = strings.ReplaceAll(t, f, "{0}")
			}
			switch t {
			case "Das Eintragen hat nicht geklappt: ":
				t += "{0}"
			case "Kamera ":
				t += "{0}: kein Gesicht zu sehen."
			}
			out = append(out, sentences.Split(strings.ReplaceAll(t, ". ", ".\n"), -1)...)
		}
	}
	out = slices.DeleteFunc(out, func(s string) bool { return strings.TrimSpace(s) == "" })
	sort.Strings(out)
	return slices.Compact(out)
}

var badSpace = regexp.MustCompile(" [?!:;»]|« ")
var sentences = regexp.MustCompile("\n")
var germanText = regexp.MustCompile(`"([A-ZÄÖÜ][A-Za-zäöü]+\.? [^"\n]*)"`)

// Every text has a translation, with the same places for names and numbers.
func TestWords(t *testing.T) {
	want := goTexts()
	if os.Getenv("TEXTE") != "" {
		if err := os.WriteFile("texte.txt", []byte(strings.Join(want, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	var inPages []string
	data, err := os.ReadFile("sprache/alle.txt")
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(data, &inPages) != nil || len(inPages) < 300 {
		t.Fatal("alle.txt")
	}
	for _, l := range languages[1:] {
		words := wordsOf()[l]
		for _, k := range append(slices.Clone(want), inPages...) {
			v, ok := words[k]
			holes := func(s string) []string { h := hole.FindAllString(s, -1); sort.Strings(h); return h }
			if !ok || strings.TrimSpace(v) == "" {
				t.Errorf("%s: no words for %q", l, k)
			} else if !slices.Equal(holes(k), holes(v)) {
				t.Errorf("%s: %q lacks a place: %q", l, k, v)
			} else if l == "fr" && badSpace.MatchString(v) {
				t.Errorf("fr: a sign may slip into the next line alone: %q", v)
			} else if strings.Count(k, "<") != strings.Count(v, "<") {
				t.Errorf("%s: %q has other tags: %q", l, k, v)
			}
		}
	}
}

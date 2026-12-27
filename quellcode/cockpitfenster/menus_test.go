package main

import (
	"testing"
	"time"
)

func TestAside(t *testing.T) {
	var a aside
	now := time.Unix(1000, 0)
	menu := false
	busy := func(string) bool { return menu }
	go1 := func(d time.Duration, x int32, more touch) bool {
		now = now.Add(d)
		more.at, more.simulator = point{x, 0}, "mitte"
		if more.on == "" {
			more.on = "mitte"
		}
		return a.step(now, more, busy)["mitte"]
	}
	const tick = 100 * time.Millisecond
	if go1(0, 0, touch{}) || go1(tick, 6, touch{}) {
		t.Error("ein Stoß am Tisch darf nichts ändern")
	}
	if !go1(tick, 40, touch{}) || !go1(2*time.Second, 40, touch{}) {
		t.Error("nach der Maus soll der Rahmen warten")
	}
	if go1(time.Second, 40, touch{}) {
		t.Error("er soll von selbst wiederkommen")
	}
	if !go1(tick, 40, touch{escape: true}) {
		t.Error("Escape")
	}
	menu = true
	for range 20 {
		if !go1(time.Second, 40, touch{}) {
			t.Fatal("solange das Menü offen ist, bleibt er weg")
		}
	}
	if a.hold = now.Add(2 * time.Second); go1(tick, 40, touch{}) {
		t.Error("beim Einstellen soll er zu sehen sein")
	}
	menu = false
	if go1(4*time.Second, 40, touch{}) {
		t.Error("das Menü ist zu")
	}
	for x := int32(40); x < 80; x++ {
		if go1(500*time.Millisecond, x, touch{}) {
			t.Fatal("Zittern ist keine Bewegung")
		}
	}
	if got := a.step(now.Add(tick), touch{at: point{500, 0}, on: "links", simulator: "mitte"}, busy); got["mitte"] || !got["links"] {
		t.Error("nur der Monitor mit der Maus", got)
	}
}

func TestMenuThatWasOpenBefore(t *testing.T) {
	var a aside
	now, asked := time.Unix(1000, 0), 0
	menu := true
	busy := func(string) bool { asked++; return menu }
	still := touch{simulator: "mitte"}
	if !a.step(now, still, busy)["mitte"] {
		t.Error("das Menü war schon offen")
	}
	menu = false
	if a.step(now.Add(2*time.Second), still, busy)["mitte"] {
		t.Error("jetzt ist es zu")
	}
	asked = 0
	for n := range 100 {
		a.step(now.Add(4*time.Second+time.Duration(n)*100*time.Millisecond), still, busy)
	}
	if asked != 0 {
		t.Error("später schaut es nur nach, wenn etwas geschieht")
	}
}

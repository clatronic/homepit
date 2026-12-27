package main

import (
	"testing"
	"time"
)

func TestZoomComesBack(t *testing.T) {
	var k zoomKeeper
	now := time.Now()
	after := func(ms int) time.Time { return now.Add(time.Duration(ms) * time.Millisecond) }
	if k.off(false, 80, now) || k.off(true, 50.2, now) {
		t.Fatal("nothing to bring back")
	}
	if k.off(true, 61, now) || k.off(true, 64, after(200)) || k.off(true, 67, after(400)) {
		t.Fatal("the wheel still turns")
	}
	if !k.off(true, 67, after(700)) {
		t.Fatal("the wheel has changed the zoom")
	}
	if k.off(true, 67, after(1000)) {
		t.Fatal("the simulator needs a moment")
	}
	sent := 0
	for i := range 600 { // a minute without success
		if k.off(true, 67, after(1000+i*100)) {
			sent++
		}
	}
	if sent < 8 || sent > 13 {
		t.Fatalf("%d times", sent)
	}
}

func TestNeighbour(t *testing.T) {
	ids := []string{"glass-multi", "free-multi", "cockpit-multi", "glassmid-multi", "wing-left", "seat-free", "seatmid-free"}
	for i, want := range []int{3, -1, -1, 0, -1, 6, 5} {
		if n := neighbour(ids, i); n != want {
			t.Errorf("%s: %d", ids[i], n)
		}
	}
	if neighbour(ids, -1) >= 0 || neighbour(ids, 7) >= 0 {
		t.Error("none of ours")
	}
}

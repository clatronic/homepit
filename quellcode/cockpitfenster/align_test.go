package main

import (
	"math"
	"testing"

	"cockpitfenster/cockpit"
)

func TestDrag(t *testing.T) {
	a := drag{right: 100, down: 50, wheel: 2}.moved(cockpit.Adjust{Light: 3}, 24, 1440)
	if a.Turn >= 0 || a.High <= 0 || a.Near != 2 || a.Light != 3 {
		t.Fatal(a)
	}
	// 1440 pixels are about 24 degrees
	if a.Turn < -1.8 || a.Turn > -1.5 {
		t.Fatal(a.Turn)
	}
	if b := (drag{right: -100, down: -50, wheel: -2}).moved(a, 24, 1440); math.Abs(b.Turn)+math.Abs(b.High)+math.Abs(b.Near) > 1e-9 {
		t.Fatal(b)
	}
	if b := (drag{right: 1e6, down: 1e6, wheel: 99}).moved(a, 24, 1440); b != b.Within() {
		t.Fatal(b)
	}
}

func TestDrawAlign(t *testing.T) {
	const w, h = 1920, 1080
	px := make([]byte, w*h*4)
	drawAlign(px, w, h, "ru")
	bright := 0
	for i := 0; i < len(px); i += 4 {
		if px[i+3] == 0 {
			t.Fatal("durchsichtig, dort geht die Maus hindurch")
		}
		if px[i] > px[i+3] || px[i+1] > px[i+3] || px[i+2] > px[i+3] {
			t.Fatal("heller als seine Deckkraft")
		}
		if px[i+2] > 240 {
			bright++
		}
	}
	if bright < 2000 {
		t.Fatal("keine Schrift")
	}
}

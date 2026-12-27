package main

import (
	"os"
	"path/filepath"
	"testing"

	"cockpitfenster/cockpit"
)

func TestWithoutFrames(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "cockpitfenster.json"), []byte(`{"Choice":{"plane":0}}`), 0o600)
	if m := loadOptions(dir).mode("plane"); m != framesPlain {
		t.Error("ausgeschaltet hieß früher neutral", m)
	}
	if m := (options{}).mode("plane"); m != framesOfCraft {
		t.Error("üblich", m)
	}
	const w, h = 688, 288
	count := func(plane *cockpit.Plane) (frame, drops int) {
		p := newPicture("mitte", w, h, make([]byte, w*h*4))
		p.look(plane, plane.Look("mitte", cockpit.Usual), true)
		p.running = [2]int{-1, -1}
		p.setLight(lights[0].light)
		p.setRain(1)
		p.paint(p.all())
		for i := 3; i < len(p.raw); i += 4 {
			if p.raw[i] > 0 {
				frame++
			}
			if p.out[i] > 0 && p.raw[i] == 0 {
				drops++
			}
		}
		return frame, drops
	}
	frame, drops := count(cockpit.Plain)
	none, all := count(cockpit.Plain.Bare())
	if frame == 0 || none != 0 || all <= drops {
		t.Error("ohne Rahmen soll der Regen auf die ganze Scheibe fallen", frame, none, drops, all)
	}
}

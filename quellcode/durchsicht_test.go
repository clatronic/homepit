package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// When the list of files no longer fits, the originals of the model stay until it can be brought back.
func TestOriginalsStay(t *testing.T) {
	s, dir, before := modelAircraft(t)
	s.desk.change(func(c *settings) error { c.NoSeat = false; return nil })
	s.use([]string{dir})
	if _, err := os.Stat(kept(s.dir, dir)); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "layout.json")
	good, _ := os.ReadFile(f)
	os.WriteFile(f, []byte(strings.Replace(string(good), "A320_NEO_INTERIOR.xml", "OTHER.xml", 1)), 0o644)
	off := func() (error, error) {
		_, failed, err := extend(true, s.dir, dir, func(bool) map[string]string { return map[string]string{hostScript: "", padScript: "", cameraFile: ""} }, false, -1)
		return failed, err
	}
	if failed, err := off(); failed == nil || err != nil {
		t.Fatalf("%v, %v", failed, err)
	}
	if _, err := os.Stat(kept(s.dir, dir)); err != nil {
		t.Fatal("the originals are gone")
	}
	data, _ := os.ReadFile(f)
	os.WriteFile(f, []byte(strings.Replace(string(data), "OTHER.xml", "A320_NEO_INTERIOR.xml", 1)), 0o644)
	if failed, err := off(); failed != nil || err != nil {
		t.Fatalf("%v, %v", failed, err)
	}
	same(t, "back", all(t, dir), before)
	if _, err := os.Stat(kept(s.dir, dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the copies stay for ever")
	}
}

func TestInside(t *testing.T) {
	for _, c := range []struct {
		folder, parent string
		want           bool
	}{{"/d/MSFS2020/Community/x", "/d/MSFS", false}, {"/d/MSFS/Community/x", "/d/msfs/", true}, {"/d/MSFS", "/d/MSFS", true}, {"/d/x", "/", true}} {
		if got := inside(c.folder, c.parent); got != c.want {
			t.Errorf("%s in %s: %v", c.folder, c.parent, got)
		}
	}
}

// Without the simulator a lineup that is saved again keeps its own camera and weather, not those of the active one.
func TestKeepsItsOwn(t *testing.T) {
	s, _ := newPlane(t)
	s.desk = newDesk(t.TempDir(), "")
	for _, l := range []struct{ name, camera, weather string }{{"Abend", "cockpit", "storm"}, {"Training", extraCameras[0].id, "calm"}, {"Abend", "", ""}} {
		var w *startWeather
		if l.weather != "" {
			w = &startWeather{ID: l.weather, Name: l.weather, Ref: "auto"}
		}
		if err := s.keep(l.name, "", l.camera, w); err != nil {
			t.Fatal(l.name, err)
		}
	}
	c := s.desk.get().Start
	if a := c.active(); a == nil || a.Name != "Abend" || a.Camera != "cockpit" || a.Weather == nil || a.Weather.ID != "storm" || c.Camera != "cockpit" {
		t.Fatalf("%+v", c)
	}
}

func TestCoachDrops(t *testing.T) {
	c := newCoach(t.TempDir())
	page := make(chan []byte, 1)
	c.pages[page] = false
	c.drop()
	if _, open := <-page; open || len(c.pages) != 0 {
		t.Fatal("the stream stays open")
	}
}

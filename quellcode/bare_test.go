package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flypadremote/leer"
)

const tinyModel = `{"asset":{"version":"2.0"},"scenes":[{"name":"A","nodes":[0,2]}],"nodes":[{"name":"a","children":[1]},{"name":"b"},{"name":"c"}]}`

// modelAircraft is an aircraft with a small model, or with the real one if MODEL_DIR names FlyByWire's src/model.
func modelAircraft(t *testing.T) (s *server, dir string, before map[string]string) {
	_, dir = aircraftWith(t, sampleCameras(), true)
	model := map[string]string{
		"A320_NEO.xml":                 "<ModelInfo><LODS/><Behaviors>\r\n</Behaviors>\r\n</ModelInfo>",
		"A320_NEO_INTERIOR.xml":        "<ModelInfo>\n<Behaviors>\n</Behaviors>\n</ModelInfo>\n",
		"A320_NEO_LOD00.gltf":          tinyModel,
		"A320_NEO_LOD01.gltf":          tinyModel + "\n",
		"A320_NEO_INTERIOR_LOD00.gltf": tinyModel,
		"A320_NEO_LOD00.bin":           "bin",
	}
	if real := os.Getenv("MODEL_DIR"); real != "" {
		for _, pattern := range []string{"a320-interior/A320_NEO_INTERIOR_LOD*.gltf", "a320-exterior/A320_NEO_LOD*.gltf", "../behavior/*.xml"} {
			found, _ := filepath.Glob(filepath.Join(real, pattern))
			for _, f := range found {
				data, _ := os.ReadFile(f)
				if modelFile.MatchString(filepath.Base(f)) {
					model[filepath.Base(f)] = string(data)
				}
			}
		}
	}
	var layout struct {
		Content []map[string]any `json:"content"`
	}
	json.Unmarshal([]byte(content(t, dir, "layout.json")), &layout)
	os.MkdirAll(filepath.Join(dir, modelFolder), 0o755)
	for name, text := range model {
		os.WriteFile(filepath.Join(dir, modelFolder, name), []byte(text), 0o644)
		layout.Content = append(layout.Content, map[string]any{"path": modelFolder + "/" + name, "size": len(text), "date": 1})
	}
	out, _ := json.Marshal(layout)
	os.WriteFile(filepath.Join(dir, "layout.json"), out, 0o644)
	home := t.TempDir()
	return &server{port: 1, dir: home, desk: newDesk(home, "")}, dir, all(t, dir)
}

func all(t *testing.T, dir string) map[string]string {
	out := map[string]string{}
	filepath.Walk(dir, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out[filepath.ToSlash(rel)] = content(t, dir, rel)
		}
		return nil
	})
	return out
}

func same(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for name := range want {
		if got[name] != want[name] {
			t.Errorf("%s: %s differs", what, name)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s: %d files, not %d", what, len(got), len(want))
	}
}

func sizesFit(t *testing.T, dir string) {
	t.Helper()
	var layout struct {
		Content []struct {
			Path string
			Size int
		}
	}
	json.Unmarshal([]byte(content(t, dir, "layout.json")), &layout)
	for _, f := range layout.Content {
		if f.Size != len(content(t, dir, f.Path)) {
			t.Errorf("wrong size for %s", f.Path)
		}
	}
}

func remove(t *testing.T, s *server, dir string) {
	t.Helper()
	if _, _, err := extend(true, s.dir, dir, func(bool) map[string]string { return map[string]string{hostScript: "", padScript: "", cameraFile: ""} }, false, -1); err != nil {
		t.Fatal(err)
	}
}

func TestBare(t *testing.T) {
	s, dir, before := modelAircraft(t)
	turn := func(on bool) { s.desk.change(func(c *settings) error { c.NoSeat = !on; return nil }) }
	named := func(want bool) {
		t.Helper()
		if strings.Contains(content(t, dir, hostScript), ",seat-free,seatmid-free,seatfo-free'.split") != want {
			t.Errorf("the camera on the seat is named: %v, not %v", !want, want)
		}
	}
	turn(false)
	s.use([]string{dir})
	named(false)
	plain := all(t, dir)
	for name, text := range before {
		if strings.HasPrefix(name, modelFolder) && plain[name] != text {
			t.Fatal("the model changed although nobody asked")
		}
	}
	turn(true)
	s.use([]string{dir})
	if strings.HasPrefix(s.seat, seatFailed) {
		t.Fatal(s.seat)
	}
	named(true)
	bare := all(t, dir)
	sizesFit(t, dir)
	changed := 0
	n := 3 + len(extraCameras) - 3 // three instrument views in sampleCameras, and those on the seats are our last ones
	number := fmt.Sprintf("Number) %d == (A:CAMERA VIEW TYPE AND INDEX:1, Number) %d == or (A:CAMERA VIEW TYPE AND INDEX:1, Number) %d == or and (L:", n, n+1, n+2)
	for name, text := range bare {
		if !strings.HasPrefix(name, modelFolder) || strings.HasSuffix(name, ".bin") {
			continue
		}
		changed++
		if !leer.Changed([]byte(text)) || strings.HasSuffix(name, ".xml") && !strings.Contains(text, number) {
			t.Errorf("%s has no rule", name)
		}
	}
	if changed < 5 {
		t.Fatal("files missing")
	}
	s.use([]string{dir})
	same(t, "twice", all(t, dir), bare)
	turn(false)
	s.use([]string{dir})
	named(false)
	same(t, "off", all(t, dir), plain)
	if _, err := os.Stat(kept(s.dir, dir)); err == nil {
		t.Error("the copies stay although the originals are back")
	}
	turn(true)
	s.use([]string{dir})
	remove(t, s, dir)
	same(t, "removed", all(t, dir), before)
}

func TestBareWithSimulator(t *testing.T) {
	running := filepath.Join(t.TempDir(), "running")
	t.Setenv("FLYPAD_SIM_RUNNING", running)
	s, dir, _ := modelAircraft(t)
	s.desk.change(func(c *settings) error { c.NoSeat = true; return nil })
	s.use([]string{dir})
	plain := all(t, dir)
	os.WriteFile(running, nil, 0o644)
	s.desk.change(func(c *settings) error { c.NoSeat = false; return nil })
	s.use([]string{dir})
	same(t, "running", all(t, dir), plain)
	if !s.waiting {
		t.Fatal("does not wait")
	}
	os.Remove(running)
	s.use([]string{dir})
	if s.waiting || !leer.Changed([]byte(content(t, dir, modelFolder+"/A320_NEO.xml"))) {
		t.Fatal("not made up for")
	}
}

// Whatever goes wrong with one file, the model stays whole and the rest works.
func TestBareFails(t *testing.T) {
	for what, spoil := range map[string]func(dir string){
		"broken file": func(dir string) {
			f := filepath.Join(dir, modelFolder, "A320_NEO_LOD01.gltf")
			i, _ := os.Stat(f)
			os.WriteFile(f, []byte(strings.Repeat("x", int(i.Size()))), 0o644)
		},
		"file missing": func(dir string) { os.Remove(filepath.Join(dir, modelFolder, "A320_NEO_INTERIOR.xml")) },
		"not listed": func(dir string) {
			f := filepath.Join(dir, "layout.json")
			data, _ := os.ReadFile(f)
			os.WriteFile(f, []byte(strings.Replace(string(data), "A320_NEO_INTERIOR.xml", "OTHER.xml", 1)), 0o644)
		},
		"cannot be written": func(dir string) {
			os.MkdirAll(filepath.Join(dir, modelFolder, "A320_NEO_LOD01.gltf.flypadremote"), 0o755)
		},
	} {
		s, dir, _ := modelAircraft(t)
		spoil(dir)
		before := all(t, dir)
		s.desk.change(func(c *settings) error { c.NoSeat = false; return nil })
		s.use([]string{dir})
		if !strings.HasPrefix(s.seat, seatFailed) {
			t.Errorf("%s: says %q", what, s.seat)
		}
		after := all(t, dir)
		if strings.Contains(after[hostScript], "-free'.split") {
			t.Errorf("%s: the camera on the seat is named", what)
		}
		for name, text := range before {
			if strings.HasPrefix(name, modelFolder) && after[name] != text {
				t.Errorf("%s: %s changed", what, name)
			}
		}
		if !strings.Contains(after[hostScript], beginMark) {
			t.Errorf("%s: the rest does not work", what)
		}
		remove(t, s, dir)
		same(t, what, all(t, dir), before)
	}
}

// A renewed aircraft must not get the model of the old one back.
func TestBareRenewed(t *testing.T) {
	s, dir, _ := modelAircraft(t)
	s.desk.change(func(c *settings) error { c.NoSeat = false; return nil })
	s.use([]string{dir})
	_, _, before := modelAircraft(t)
	for name, text := range before {
		text = strings.ReplaceAll(text, `"name":"c"`, `"name":"d"`)
		before[name] = text
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
	}
	s.use([]string{dir})
	remove(t, s, dir)
	same(t, "renewed", all(t, dir), before)
}

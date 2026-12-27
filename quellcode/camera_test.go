package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The same order of views as in the real file: pilot, instruments, quick view, outside, two more instruments, VR.
func sampleCameras() string {
	cfg := "[VERSION]\nmajor = 1\n"
	for i, sub := range []string{"Pilot", "Instrument", "Instrument", "QuickView", "FixedOnPlaneExtern", "Instrument", "Pilot"} {
		cfg += "\n[CAMERADEFINITION." + string(rune('0'+i)) + "]\nTitle = \"x\"\nSubCategory = \"" + sub + "\"\nSubCategoryItem = \"None\"\n"
	}
	return cfg
}

func aircraftWith(t *testing.T, cfg string, listed bool) (*server, string) {
	dir := t.TempDir()
	files := map[string]string{hostScript: "// host\n", padScript: "// pad\n"}
	if cfg != "" {
		files[cameraFile] = cfg
	}
	content := []map[string]any{}
	for name, text := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(file), 0o755)
		os.WriteFile(file, []byte(text), 0o644)
		if name != cameraFile || listed {
			content = append(content, map[string]any{"path": name, "size": len(text), "date": 1})
		}
	}
	layout, _ := json.Marshal(map[string]any{"content": content})
	os.WriteFile(filepath.Join(dir, "layout.json"), layout, 0o644)
	return &server{port: 1}, dir
}

func content(t *testing.T, dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCameras(t *testing.T) {
	samples := map[string]string{"unix": sampleCameras(), "windows": strings.ReplaceAll(sampleCameras(), "\n", "\r\n")}
	places := map[string]string{"unix": "3", "windows": "3"}
	// CAMERAS_CFG may name the aircraft's real file. It has eleven instrument views.
	if real := os.Getenv("CAMERAS_CFG"); real != "" {
		data, err := os.ReadFile(real)
		if err != nil {
			t.Fatal(err)
		}
		samples["real"], places["real"] = string(data), "11"
	}
	for name, cfg := range samples {
		s, dir := aircraftWith(t, cfg, true)
		s.use([]string{dir})
		got := content(t, dir, cameraFile)
		if !strings.HasPrefix(got, cfg) || strings.Count(got, "zz flyPad Remote") != len(extraCameras) {
			t.Fatalf("%s: cameras missing", name)
		}
		if name == "windows" && strings.Contains(strings.ReplaceAll(got[len(cfg)+30:len(got)-30], "\r\n", ""), "\n") {
			t.Fatalf("%s: mixed line ends", name)
		}
		seen := map[string]bool{}
		for _, m := range cameraNumber.FindAllStringSubmatch(got, -1) {
			if seen[m[1]] {
				t.Fatalf("%s: camera %s twice", name, m[1])
			}
			seen[m[1]] = true
		}
		if !strings.Contains(content(t, dir, hostScript), "Number('"+places[name]+"')") {
			t.Fatalf("%s: wrong place among the instrument views", name)
		}
		var layout struct {
			Content []struct {
				Path string
				Size int
			}
		}
		json.Unmarshal([]byte(content(t, dir, "layout.json")), &layout)
		for _, f := range layout.Content {
			if f.Size != len(content(t, dir, f.Path)) {
				t.Fatalf("%s: layout.json has the wrong size for %s", name, f.Path)
			}
		}
		s.use([]string{dir})
		if s.problem != "" || content(t, dir, cameraFile) != got {
			t.Fatalf("%s: the second start changes something: %s", name, s.problem)
		}
		if _, err := apply(dir, map[string]string{hostScript: "", padScript: "", cameraFile: ""}); err != nil {
			t.Fatal(err)
		}
		if content(t, dir, cameraFile) != cfg || content(t, dir, hostScript) != "// host\n" {
			t.Fatalf("%s: not back to the original", name)
		}
	}
}

func TestWithoutCameraFile(t *testing.T) {
	for _, cfg := range []string{"", sampleCameras()} {
		s, dir := aircraftWith(t, cfg, false)
		s.use([]string{dir})
		host := content(t, dir, hostScript)
		if !strings.Contains(host, beginMark) || !strings.Contains(host, "Number('-1')") || regexp.MustCompile("konnte nicht").MatchString(s.problem) {
			t.Fatal("the rest must work without the cameras: " + s.problem)
		}
		if cfg != "" && content(t, dir, cameraFile) != cfg {
			t.Fatal("cameras.cfg changed although the simulator would ignore it")
		}
	}
}

// Files that change under a running simulator can crash it when it loads the aircraft.
func TestSimulatorRuns(t *testing.T) {
	running := filepath.Join(t.TempDir(), "running")
	t.Setenv("FLYPAD_SIM_RUNNING", running)
	os.WriteFile(running, nil, 0o644)
	s, dir := aircraftWith(t, sampleCameras(), true)
	layout := content(t, dir, "layout.json")
	s.use([]string{dir})
	if content(t, dir, hostScript) != "// host\n" || content(t, dir, "layout.json") != layout || !s.waiting || !strings.Contains(s.problem, "läuft noch") {
		t.Fatal("the aircraft changed under the simulator: " + s.problem)
	}
	go s.useLater(5 * time.Millisecond)
	time.Sleep(30 * time.Millisecond)
	if content(t, dir, hostScript) != "// host\n" {
		t.Fatal("too early")
	}
	os.Remove(running)
	for i := 0; ; i++ {
		s.mu.Lock()
		waiting := s.waiting
		s.mu.Unlock()
		if !waiting {
			break
		}
		if i > 200 {
			t.Fatal("not extended after the simulator has ended")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(content(t, dir, hostScript), beginMark) {
		t.Fatal("not extended")
	}
	// nothing to change: a running simulator is no trouble
	os.WriteFile(running, nil, 0o644)
	if s.use([]string{dir}); s.waiting || s.problem != "" {
		t.Fatal(s.problem)
	}
}

func TestSimulatorHangs(t *testing.T) {
	var w simWatch
	at := time.Now()
	for i, step := range []struct {
		after           time.Duration
		process, window bool
		running         bool
	}{
		{0, false, false, false},
		{0, true, false, true}, // starting
		{time.Minute, true, true, true},
		{time.Hour, true, true, true},
		{time.Hour + time.Second, true, false, true}, // ending
		{time.Hour + time.Minute, true, false, true},
		{time.Hour + 3*time.Minute, true, false, false}, // hangs
		{time.Hour + 4*time.Minute, true, true, true},   // a new one beside it
		{time.Hour + 5*time.Minute, false, false, false},
	} {
		if w.running(step.process, step.window, at.Add(step.after)) != step.running {
			t.Fatalf("step %d", i)
		}
	}
}

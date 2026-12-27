package main

// Runs against a real HomePit service: FLYPAD=<its Linux binary> go test -run TestUndo .

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUndo(t *testing.T) {
	bin := os.Getenv("FLYPAD")
	if bin == "" {
		t.Skip("FLYPAD")
	}
	home := t.TempDir()
	pkg := filepath.Join(home, "package")
	var list []map[string]any
	put := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"html_ui/Pages/VCockpit/Instruments/A32NX/ExtrasHost/index.js": "// original\n",
		"html_ui/Pages/VCockpit/Instruments/A32NX/EFB/efb.js":          "// original\n",
		"SimObjects/AirPlanes/FlyByWire_A320_NEO/cameras.cfg":          "[CAMERADEFINITION.0]\nSubCategory = \"Instrument\"\n",
	} {
		put(filepath.Join(pkg, name), text)
		list = append(list, map[string]any{"path": name, "size": len(text), "date": 1})
	}
	layout, _ := json.Marshal(map[string]any{"content": list})
	put(filepath.Join(pkg, "layout.json"), string(layout))
	cfg := filepath.Join(home, "Microsoft Flight Simulator/UserCfg.opt")
	original := "Version 66\r\n{Video\r\n\tMonitor 0\r\n\tWindowed 1\r\n\tPosX 1920\r\n\tPosY 0\r\n\tVSync 1\r\n}\r\nInstalledPackagesPath \"" + home + "\"\r\n"
	put(cfg, original)
	running := filepath.Join(home, "running")
	all := []display{{Name: `\\.\DISPLAY1`, X: 1920, W: 3440, H: 1440, Main: true}, {Name: `\\.\DISPLAY2`, W: 1920, H: 1080}, {Name: `\\.\DISPLAY3`, X: 5360, W: 1920, H: 1080}}
	seen, _ := json.Marshal(all)
	cmd := exec.Command(bin, "-package", pkg, "-no-browser", "-port", "8396")
	cmd.Env = append(os.Environ(), "XDG_CONFIG_HOME="+filepath.Join(home, "cfg"), "APPDATA="+home, "LOCALAPPDATA="+home, "FLYPAD_DISPLAYS="+string(seen), "FLYPAD_SIM_RUNNING="+running)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	f := flypad{"http://localhost:8396", filepath.Join(home, "cfg/FlyPadRemote")}
	for i := 0; ; i++ {
		if r, err := http.Get(f.base); err == nil {
			r.Body.Close()
			break
		} else if i > 100 {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	read := func() string { b, _ := os.ReadFile(cfg); return string(b) }
	d := suggest(all, nil, nil)
	if err := d.check(); err != nil {
		t.Fatal(err)
	}

	s, err := f.setUp(d)
	if err != nil || !s.Done || read() == original {
		t.Fatalf("set up: %v %+v", err, s)
	}
	if text, done := s.step(d); !done {
		t.Errorf("after setting up: %q", text)
	}
	other := s
	other.MainOn = `\\.\DISPLAY2`
	if _, done := other.step(d); done || s.MainOn != d.Middle.Name {
		t.Errorf("main window: %q", s.MainOn)
	}
	put(running, "")
	if _, err = f.takeBack(); err == nil || !strings.HasPrefix(err.Error(), "Beende zuerst den Simulator.") {
		t.Errorf("while the simulator runs: %v", err)
	}
	os.Remove(running)
	if s, err = f.takeBack(); err != nil || s.Done || s.Say != "Die Fenster sind wieder wie vorher." || read() != original {
		t.Errorf("take back: %v %+v\n%s", err, s, read())
	}

	put(running, "")
	if s, err = f.setUp(d); err != nil || !s.Pending {
		t.Fatalf("for later: %v %+v", err, s)
	}
	if s, err = f.takeBack(); err != nil || s.Pending || s.Done {
		t.Errorf("call off: %v %+v", err, s)
	}
	os.Remove(running)
	time.Sleep(12 * time.Second)
	if read() != original {
		t.Error("set up although called off")
	}

	// wide monitors close to the eyes need far more than the service thinks of by itself
	d.Middle.Inch, d.Left.Inch, d.Right.Inch, d.Distance, d.Closer = 34, 24, 24, 80, 50
	if s, err = f.setUp(d); err != nil || !s.Done {
		t.Fatalf("wide: %v %+v", err, s)
	}
	p := d.plan()
	if l, r := s.Written["Left"], s.Written["Right"]; math.Abs(l-p.SetLeft) > .3 || math.Abs(r-p.SetRight) > .3 {
		t.Errorf("wide: %v, want %v and %v", s.Written, p.SetLeft, p.SetRight)
	}
}

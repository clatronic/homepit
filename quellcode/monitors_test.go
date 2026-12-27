package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const userCfg = "Version 66\r\n{Video\r\n\tAdapter 0\r\n\tMonitor 0\r\n\tWindowed 1\r\n\tFullscreenBorderless 0\r\n\tWindowActive 0\r\n\tResolution 3440 1400\r\n\tFullScreenResolution 3440 1440\r\n\tPosX -8\r\n\tPosY -8\r\n\tVSync 1\r\n}\r\n{Graphics\r\n\t{Texture\r\n\t\tQuality 2\r\n\t}\r\n}\r\nInstalledPackagesPath \"PACKAGES\"\r\n"
const oneWindow = "\tWindowCustom0.Monitor 2\r\n\tWindowCustom0.PosX 3500\r\n\tWindowCustom0.PosY 40\r\n\tWindowCustom0.CameraDegRotationAdd 1.700000 90.000000 0.000000\r\n"

func withWindow(cfg string) string { return strings.Replace(cfg, "\tVSync", oneWindow+"\tVSync", 1) }

func TestPlan(t *testing.T) {
	c := defaultSetups()[0]
	c.Wider = true
	p := c.plan(nil)
	if p.Height != 46 || p.Zoom != "0.329" || math.Abs(p.Left.Angle-82.4) > .2 || p.Left != p.Right {
		t.Fatalf("whole cockpit: %+v", p)
	}
	// half of it: everything twice as large, and the outer pictures turn along
	c.Closer = 50
	q := c.plan(nil)
	if math.Abs(math.Tan(rad(p.Height)/2)/math.Tan(rad(q.Height)/2)-2) > .001 || q.Zoom != "0.171" || math.Abs(q.Left.Angle-half(q.Height, 43.0/18)-half(q.Height, 16.0/9)) > .1 || q.Left.Stand != p.Left.Stand {
		t.Fatalf("closer: %+v", q)
	}
	// from the seat: with a short distance as large as life, so the picture is turned as far as the monitor
	c.Wider, c.Closer, c.Distance = false, 0, 45
	c.Right.Fine = 1.5
	p = c.plan(nil)
	if p.Left.Angle != p.Left.Stand || math.Abs(p.Right.Angle-p.Right.Stand-1.5) > .01 || math.Abs(p.Middle.W-79.6) > .5 {
		t.Fatalf("life-size: %+v", p)
	}
	// equal monitors around the eye: twice half of the monitor
	c = defaultSetups()[1]
	c.Distance = 45
	p = c.plan(nil)
	if want := 4 * deg(math.Atan(p.Middle.W/2/c.Distance)) / 2; math.Abs(p.Left.Angle-want) > .1 {
		t.Fatalf("equal: %v, want %v", p.Left.Angle, want)
	}
	// a monitor that is connected counts with its real shape
	c.Left.On = "x"
	if q := c.plan([]display{{Name: "x", W: 1080, H: 1920}}); q.Left.Angle >= p.Left.Angle {
		t.Fatal("upright monitor")
	}
}

func TestNumbers(t *testing.T) {
	all := []display{{X: 0, W: 3440, H: 1440}, {X: -1920, W: 1920, H: 1080}, {X: 3440, W: 1920, H: 1080}}
	for cfg, want := range map[string][3]int{
		userCfg:             {0, 1, 2},
		withWindow(userCfg): {0, 1, 2},
		strings.Replace(userCfg, "Monitor 0", "Monitor 1", 1):                                                                {1, 0, 2},
		strings.Replace(strings.Replace(withWindow(userCfg), "\tMonitor 0", "\tMonitor 1", 1), "PosX 3500", "PosX -1000", 1): {1, 2, 0},
	} {
		if got := numbers(cfg, all); [3]int(got) != want {
			t.Errorf("got %v, want %v for\n%s", got, want, cfg)
		}
	}
}

// After the monitors were plugged in differently, Windows had given the names of the outer two to each other.
func TestNumbersAfterReplugging(t *testing.T) {
	const one, two, three = `\\.\DISPLAY1`, `\\.\DISPLAY2`, `\\.\DISPLAY3`
	middle := display{Name: one, W: 3440, H: 1440, Main: true}
	left, right := display{X: -1920, W: 1920, H: 1080}, display{X: 3440, W: 1920, H: 1080}
	named := func(d display, name string) display { d.Name = name; return d }
	before := []display{middle, named(left, two), named(right, three)}
	after := []display{middle, named(right, two), named(left, three)}
	cfg, _, err := setWindows(userCfg, windowBlock(0, 1, before[1], -78, "\r\n")+windowBlock(1, 2, before[2], 78, "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]monitorSettings{
		"from an older version": {Done: &setup{}},
		"since":                 {Done: &setup{}, Plugged: plugged(before), Numbers: map[string]int{one: 0, two: 1, three: 2}},
	} {
		for _, all := range [][]display{after, {after[0], after[2], after[1]}} { // in whichever order Windows lists them
			if got := m.numbers(cfg, all); got[one] != 0 || got[two] != 1 || got[three] != 2 {
				t.Errorf("%s: %v", name, got)
			}
		}
	}
	swapped := map[string]int{one: 0, two: 2, three: 1}
	if got := (monitorSettings{Done: &setup{}, Plugged: plugged(after), Numbers: swapped}).numbers(cfg, after); got[two] != 2 {
		t.Error("the pilot's own swap is lost", got)
	}
}

func TestSetWindows(t *testing.T) {
	for _, cfg := range []string{userCfg, withWindow(userCfg), strings.ReplaceAll(withWindow(userCfg), "\r\n", "\n"), "{Video\n\tVSync 1\n}\n"} {
		block := windowBlock(0, 1, display{X: -1920, W: 1920, H: 1080}, -81.1, "\r\n")
		next, old, err := setWindows(cfg, block)
		if err != nil || strings.Count(next, "WindowCustom0.") != 9 || strings.Index(next, "WindowCustom0") > strings.Index(next, "}") {
			t.Fatal(err, next)
		}
		if back, again, err := setWindows(next, old); err != nil || back != cfg || again != block {
			t.Fatalf("not back to the original: %v\n%q\n%q", err, back, cfg)
		}
	}
	if _, _, err := setWindows("{Graphics\n}\n", "x"); err == nil {
		t.Fatal("a file without the video part must stay as it is")
	}
}

func TestSetUp(t *testing.T) {
	for name, cfg := range map[string]string{"none": userCfg, "one": withWindow(userCfg)} {
		s, pkg := aircraftWith(t, sampleCameras(), true)
		s.dir = t.TempDir()
		s.desk = newDesk(s.dir, "")
		home := t.TempDir()
		t.Setenv("LOCALAPPDATA", home)
		t.Setenv("APPDATA", home)
		file := userConfigs()[1]
		os.MkdirAll(filepath.Dir(file), 0o755)
		cfg = strings.Replace(cfg, "PACKAGES", filepath.Dir(pkg), 1)
		os.WriteFile(file, []byte(cfg), 0o644)
		list, _ := json.Marshal([]display{{Name: "A", W: 3440, H: 1440, Main: true}, {Name: "B", X: -1920, W: 1920, H: 1080}, {Name: "C", X: 3440, W: 1920, H: 1080}})
		t.Setenv("FLYPAD_DISPLAYS", string(list))
		running := filepath.Join(home, "running")
		t.Setenv("FLYPAD_SIM_RUNNING", running)
		s.use([]string{pkg})
		read := func() string { b, _ := os.ReadFile(file); return string(b) }
		put := func(c setup) {
			s.desk.change(func(v *settings) error { v.Monitors.Setups = []setup{c}; return nil })
		}
		must := func(f func() (string, error)) {
			t.Helper()
			if _, err := f(); err != nil {
				t.Fatal(err)
			}
		}

		c := defaultSetups()[0]
		put(c)
		if _, err := s.setUp(); err == nil || read() != cfg {
			t.Fatal("no monitors chosen yet")
		}
		single := c
		single.Count = 1
		put(single)
		must(s.setUp)
		if read() != cfg {
			t.Fatal("a single monitor must leave the pilot's own windows alone")
		}
		must(s.takeBack)
		c.Left.On, c.Middle.On, c.Right.On = "B", "A", "C"
		put(c)
		os.WriteFile(running, nil, 0o644)
		if _, err := s.setUp(); err != errRunning || read() != cfg {
			t.Fatal("the simulator is running")
		}
		os.Remove(running)
		must(s.setUp)
		for _, line := range []string{"WindowCustom0.Monitor 1", "WindowCustom0.CameraDegRotationAdd 0.000000 -67.", "WindowCustom1.Monitor 2", "WindowCustom1.PosX 3440", "WindowCustom1.CameraDegRotationAdd 0.000000 67."} {
			if !strings.Contains(read(), line) {
				t.Fatalf("%s: %s is missing in\n%s", name, line, read())
			}
		}
		if strings.Count(content(t, pkg, cameraFile), "InitialZoom = 0.257") != 12 {
			t.Fatal("zoom of the cameras")
		}
		if !strings.Contains(read(), "\tWindowed 0\r\n\tFullscreenBorderless 1\r\n") {
			t.Fatal("the main window still has its title bar")
		}
		// The simulator shows them the wrong way round. That stays when it is set up again.
		if err := s.swapSides(); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			must(s.setUp)
			if !strings.Contains(read(), "WindowCustom0.Monitor 2") || !strings.Contains(read(), "WindowCustom0.PosX -1920") || !strings.Contains(read(), "WindowCustom1.Monitor 1") {
				t.Fatal(read())
			}
		}
		// two monitors after three
		c.Count, c.Side = 2, "right"
		put(c)
		must(s.setUp)
		if strings.Contains(read(), "WindowCustom1") || !strings.Contains(read(), "WindowCustom0.PosX 3440") {
			t.Fatal(read())
		}
		must(s.takeBack)
		if read() != cfg {
			t.Fatalf("%s: not back to the original\n%s", name, read())
		}
		if strings.Contains(content(t, pkg, cameraFile), "InitialZoom = 0.257") {
			t.Fatal("the cameras kept the zoom of the setup")
		}
		if copies, _ := filepath.Glob(filepath.Join(s.dir, "sicherung", "*.opt")); len(copies) == 0 {
			t.Fatal("no copy")
		}
	}
}

func TestFiveMonitors(t *testing.T) {
	all := []display{{Name: "m", W: 1920, H: 1080}, {Name: "l", X: -1920, W: 1920, H: 1080}, {Name: "r", X: 1920, W: 1920, H: 1080}, {Name: "ll", X: -3840, W: 1920, H: 1080}, {Name: "rr", X: 3840, W: 1920, H: 1080}}
	c := defaultSetups()[1]
	c.Left.On, c.Middle.On, c.Right.On = "l", "m", "r"
	c.Right.Fine = 5
	three := c.plan(all)
	if three.FarLeft != (spot{}) || c.check() != nil {
		t.Fatal(three)
	}
	c.FarLeft, c.FarRight = screen{Inch: 24, Shape: "16:9", On: "ll"}, screen{Inch: 24, Shape: "16:9", On: "rr", Fine: -3}
	if err := c.check(); err != nil {
		t.Fatal(err)
	}
	p := c.plan(all)
	near := func(a, b float64) bool { return math.Abs(a-b) < .11 }
	if p.Left != three.Left || p.Right != three.Right || !near(p.FarLeft.Angle, 2*p.Left.Angle) || !near(p.FarRight.Angle, 2*p.Left.Angle-3) || !near(p.FarLeft.Stand, 2*p.Left.Stand) {
		t.Fatalf("%+v", p)
	}
	c.FarLeft.Fine = 120
	if a := c.plan(all).FarLeft.Angle; a != 180 {
		t.Fatal(a)
	}
	c.FarLeft.Fine = 121
	if c.check() == nil {
		t.Fatal("too far")
	}
	c.FarLeft.Fine = 0

	home := t.TempDir()
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("APPDATA", home)
	t.Setenv("FLYPAD_SIM_RUNNING", filepath.Join(home, "running"))
	list, _ := json.Marshal(all)
	t.Setenv("FLYPAD_DISPLAYS", string(list))
	file := userConfigs()[1]
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte(userCfg), 0o644)
	s := &server{dir: t.TempDir()}
	s.desk = newDesk(s.dir, "")
	put := func(c setup) {
		s.desk.change(func(v *settings) error { v.Monitors.Setups = []setup{c}; return nil })
	}
	put(c)
	if _, err := s.setUp(); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(file)
	got := c.written(string(cfg), all)
	if len(got) != 4 || got["FarLeft"] != p.FarLeft.Angle || got["FarRight"] != p.FarRight.Angle || got["Left"] != p.Left.Angle || got["Right"] != p.Right.Angle || !strings.Contains(string(cfg), "WindowCustom3.PosX 3840") {
		t.Fatal(got, string(cfg))
	}
	old := s.desk.get().Monitors.Numbers
	if err := s.swapSides(); err != nil {
		t.Fatal(err)
	}
	if now := s.desk.get().Monitors.Numbers; now["l"] != old["r"] || now["ll"] != old["rr"] || now["rr"] != old["ll"] || now["m"] != old["m"] {
		t.Fatal(old, now)
	}
	// Without the right monitor the one beyond it does not count.
	c.Count, c.Side = 2, "left"
	put(c)
	if _, err := s.setUp(); err != nil {
		t.Fatal(err)
	}
	cfg, _ = os.ReadFile(file)
	if got := c.written(string(cfg), all); len(got) != 2 || got["FarLeft"] == 0 || strings.Contains(string(cfg), "WindowCustom2.") {
		t.Fatal(got)
	}
	// A saved setup from before has no such places.
	var was setup
	if json.Unmarshal([]byte(`{"Name":"a","Count":3,"Side":"right","Left":{"Inch":24,"Shape":"16:9"},"Middle":{"Inch":24,"Shape":"16:9"},"Right":{"Inch":24,"Shape":"16:9"},"Distance":70}`), &was); was.check() != nil {
		t.Fatal(was.check())
	}
}

func TestWritten(t *testing.T) {
	all := []display{{Name: "m", W: 3440, H: 1440}, {Name: "r", X: 3440, W: 1920, H: 1080}}
	c := defaultSetups()[0]
	c.Count, c.Middle.On, c.Right.On = 2, "m", "r"
	if got := c.written(withWindow(userCfg), all); len(got) != 1 || got["Right"] != 90 {
		t.Fatal(got)
	}
}

func TestOlderZoom(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"Monitors":{"Setups":[{"Name":"a","Trim":50},{"Name":"b","Trim":200},{"Name":"c"}]}}`), 0o644)
	got := newDesk(dir, "").get().Monitors.Setups
	if got[0].Closer != 50 || got[1].Closer != -70 || got[2].Closer != 0 || got[0].Trim != 0 {
		t.Fatalf("%+v", got)
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func newServer(t *testing.T) *server {
	t.Helper()
	dir := t.TempDir()
	return &server{hub: newHub(), desk: newDesk(dir, ""), dir: dir, key: "0123456789abcdef", pin: "123456"}
}

func ids(list []*window) (out []int) {
	for _, w := range list {
		out = append(out, w.ID)
	}
	return out
}

// A window made after a lineup was saved belongs to no lineup, so none may take it away. Undo gives everything back.
func TestLineupWindows(t *testing.T) {
	s := newServer(t)
	set := func(f func(v *settings)) { s.desk.change(func(v *settings) error { f(v); return nil }) }
	set(func(v *settings) {
		v.Windows, v.NextID = []*window{{ID: 1, View: "pfd"}, {ID: 2, View: "nd"}}, 2
	})
	if err := s.keep("  Zu   zweit ", "", "", nil); err != nil {
		t.Fatal(err)
	}
	set(func(v *settings) { v.Windows = v.Windows[:1] })
	if err := s.keep("Allein", "", "", nil); err != nil {
		t.Fatal(err)
	}
	set(func(v *settings) { v.Windows, v.NextID = append(v.Windows, &window{ID: 3, View: "map"}), 3 })
	before := s.snapshot(true)
	if err := s.take("Zu zweit"); err != nil {
		t.Fatal(err)
	}
	if got := ids(s.desk.get().Windows); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("windows %v", got)
	}
	if s.desk.get().Start.Active != "Zu zweit" {
		t.Fatal("not active")
	}
	s.note(before)
	set(func(v *settings) { v.Windows, v.NextID = append(v.Windows, &window{ID: 4, View: "wx"}), 4 })
	v := s.desk.get()
	v.lay(before.windows, func(id int) bool { return id > before.nextID })
	if got := ids(v.Windows); !slices.Equal(got, []int{1, 3, 4}) {
		t.Fatalf("undo: windows %v", got)
	}
	if err := s.take("Allein"); err != nil {
		t.Fatal(err)
	}
	if got := ids(s.desk.get().Windows); !slices.Equal(got, []int{1, 3, 4}) {
		t.Fatalf("without the second window: %v", got)
	}
	if s.take("gibt es nicht") == nil {
		t.Fatal("unknown lineup")
	}
}

// A tablet that sleeps while the pilot saves again keeps its page, and eight lineups are enough.
func TestLineupKeeps(t *testing.T) {
	s := newServer(t)
	s.desk.change(func(v *settings) error {
		v.Start.Lineups = []lineup{{Name: "A", Devices: []device{{ID: "tablet-1", Kind: "tablet", View: "map"}}}}
		return nil
	})
	if err := s.keep("A", "", "", nil); err != nil {
		t.Fatal(err)
	}
	if d := s.desk.get().Start.Lineups[0].Devices; len(d) != 1 || d[0].View != "map" {
		t.Fatalf("devices %v", d)
	}
	for i := range 7 {
		if err := s.keep(fmt.Sprint("N", i), "", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if s.keep("zu viel", "", "", nil) == nil {
		t.Fatal("more than eight")
	}
	if err := s.keep("N3", "", "", nil); err != nil {
		t.Fatal("saving again must work: ", err)
	}
}

// Only the simulator knows the key in the address, a web page in a sandbox does not.
func TestAgentKey(t *testing.T) {
	s, _ := newPlane(t)
	s.agentKey = "geheim-geheim-1"
	dial := func(query, origin string) bool {
		h := http.Header{}
		if origin != "" {
			h.Set("Origin", origin)
		}
		ws, _, err := websocket.DefaultDialer.Dial(fmt.Sprintf("ws://localhost:%d/agent%s", s.port, query), h)
		if err == nil {
			ws.Close()
		}
		return err == nil
	}
	for _, c := range []struct {
		query, origin string
		ok            bool
	}{
		{"", "null", false}, {"?t=falsch", "null", false}, {"?t=geheim-geheim-1", "null", true},
		{"?t=geheim-geheim-1", "https://example.org", false}, {"", "coui://html_ui", true},
	} {
		if dial(c.query, c.origin) != c.ok {
			t.Errorf("%q from %q must be %v", c.query, c.origin, c.ok)
		}
	}
}

// Removing the program puts the simulator's windows back, too, but never while the simulator runs.
func TestUninstall(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	bin := filepath.Join(t.TempDir(), "homepit")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	s, pkg := aircraftWith(t, sampleCameras(), true)
	home := t.TempDir()
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	running := filepath.Join(home, "running")
	t.Setenv("FLYPAD_SIM_RUNNING", running)
	t.Setenv("FLYPAD_DISPLAYS", `[{"Name":"A","W":3440,"H":1440,"Main":true},{"Name":"B","X":-1920,"W":1920,"H":1080},{"Name":"C","X":3440,"W":1920,"H":1080}]`)
	file := userConfigs()[1]
	os.MkdirAll(filepath.Dir(file), 0o755)
	cfg := strings.Replace(userCfg, "PACKAGES", filepath.Dir(pkg), 1)
	os.WriteFile(file, []byte(cfg), 0o644)
	s.dir = filepath.Join(home, "FlyPadRemote")
	os.MkdirAll(s.dir, 0o755)
	s.desk = newDesk(s.dir, "")
	s.use([]string{pkg})
	c := defaultSetups()[0]
	c.Left.On, c.Middle.On, c.Right.On = "B", "A", "C"
	s.desk.change(func(v *settings) error { v.Monitors.Setups = []setup{c}; return nil })
	if _, err := s.setUp(); err != nil {
		t.Fatal(err)
	}
	read := func() string { b, _ := os.ReadFile(file); return string(b) }
	if read() == cfg {
		t.Fatal("nothing was set up")
	}
	remove := func(args ...string) error {
		out, err := exec.Command(bin, append([]string{"-package", pkg, "-uninstall", "-silent"}, args...)...).CombinedOutput()
		t.Logf("%v: %s", args, out)
		return err
	}
	os.WriteFile(running, nil, 0o644)
	if remove() == nil || read() == cfg {
		t.Fatal("must refuse while the simulator runs")
	}
	os.Remove(running)
	// An aircraft and a file that an update has taken away must not stand in the way.
	s.desk.change(func(v *settings) error {
		v.Extended = append(v.Extended, filepath.Join(home, "weg"))
		return nil
	})
	layout := filepath.Join(pkg, "layout.json")
	good, _ := os.ReadFile(layout)
	os.WriteFile(layout, []byte("{"), 0o644)
	if remove() == nil || read() == cfg {
		t.Fatal("when the aircraft cannot be put back, the monitors stay, too")
	}
	os.WriteFile(layout, good, 0o644)
	outside := filepath.Join(filepath.Dir(pkg), "Community", "zz-cockpitfenster-aussensicht")
	os.MkdirAll(filepath.Join(outside, "SimObjects"), 0o755)
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("the cameras for other aircraft are still there")
	}
	if read() != cfg {
		t.Fatalf("not as before:\n%s", read())
	}
	if strings.Contains(content(t, pkg, hostScript), "FLYPAD-REMOTE") {
		t.Fatal("the aircraft was extended again")
	}
	s.use([]string{pkg})
	os.Remove(filepath.Join(pkg, filepath.FromSlash(padScript)))
	if err := remove(); err != nil || strings.Contains(content(t, pkg, hostScript), "FLYPAD-REMOTE") {
		t.Fatal("a missing file is in the way: ", err)
	}
	// Forced while the simulator runs, the monitors stay. The installer has to know.
	s.desk = newDesk(s.dir, "")
	if _, err := s.setUp(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(running, nil, 0o644)
	if remove("-force") == nil || read() == cfg {
		t.Fatal("must say that the monitors are still set up")
	}
}

// What could not be written to the disk has not happened, and undo can be tried again.
func TestFailedSave(t *testing.T) {
	dir := t.TempDir()
	d := newDesk(dir, "")
	if err := d.change(func(v *settings) error { v.NextID = 1; return nil }); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(d.file+".flypadremote", 0o755) // nothing can be written now
	if d.change(func(v *settings) error {
		v.NextID = 2
		v.Windows = append(v.Windows, &window{ID: 2, View: "pfd"})
		return nil
	}) == nil {
		t.Fatal("no error")
	}
	if c := d.get(); c.NextID != 1 || len(c.Windows) != 0 {
		t.Fatal("a failed change stayed")
	}
	s, _ := newPlane(t)
	s.desk = d
	s.before = &undoing{}
	if s.undo("") == nil || s.before == nil {
		t.Fatal("undo is gone though it failed")
	}
	os.Remove(d.file + ".flypadremote")
	if err := d.change(func(v *settings) error { v.Manual = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if c := newDesk(dir, "").get(); c.NextID != 1 || !c.Manual {
		t.Fatal(c)
	}
}

// A file that another program holds is not an empty one.
func TestLockedSettings(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "settings.json"), 0o755) // can be found but not read
	d := newDesk(dir, "")
	if d.change(func(v *settings) error { v.Manual = true; return nil }) == nil {
		t.Fatal("must not write over settings that it could not read")
	}
	begin := time.Now()
	if newDesk(t.TempDir(), "").unread || time.Since(begin) > time.Second {
		t.Fatal("no settings yet is no reason to wait")
	}
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	os.MkdirAll(filepath.Join(dir, "FlyPadRemote", "key.txt"), 0o755)
	if _, err := loadSecret("key.txt", regexp.MustCompile(`^\S{12,}$`), newKey); err == nil {
		t.Fatal("a new key would sign all devices out")
	}
}

// The aircraft may be installed, or move, while HomePit runs.
func TestFoundLater(t *testing.T) {
	s, pkg := aircraftWith(t, sampleCameras(), true)
	home := t.TempDir()
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("APPDATA", home)
	file := userConfigs()[1]
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte(`InstalledPackagesPath "`+home+`"`), 0o644)
	s.dir = home
	s.desk = newDesk(home, "")
	s.use(findPackages())
	go s.watch(20 * time.Millisecond)
	where := filepath.Join(home, "Community", packageName)
	os.MkdirAll(filepath.Dir(where), 0o755)
	time.Sleep(100 * time.Millisecond)
	if err := os.Rename(pkg, where); err != nil {
		t.Skip(err)
	}
	folder := func() string { s.mu.Lock(); defer s.mu.Unlock(); return s.folder }
	until := func(what, want string) {
		t.Helper()
		for range 200 {
			if folder() == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: %q", what, folder())
	}
	until("installed", where)
	if !strings.Contains(content(t, where, hostScript), "FLYPAD-REMOTE") {
		t.Fatal("not extended")
	}
	away := filepath.Join(home, "weg")
	os.Rename(where, away)
	until("gone", "")
	os.Rename(away, where)
	until("back", where)
}

// What kept HomePit from changing the aircraft may be over a minute later.
func TestTriesAgain(t *testing.T) {
	s, pkg := aircraftWith(t, sampleCameras(), true)
	s.dir = t.TempDir()
	s.desk = newDesk(s.dir, "")
	block := filepath.Join(pkg, filepath.FromSlash(hostScript)) + ".flypadremote"
	os.MkdirAll(filepath.Join(block, "x"), 0o755) // nothing can be written now
	s.use([]string{pkg})
	state := func() (string, bool) { s.mu.Lock(); defer s.mu.Unlock(); return s.problem, s.broken }
	if problem, broken := state(); !broken || !strings.Contains(problem, "jede Minute") || strings.Contains(problem, "flypadremote") {
		t.Fatal(problem)
	}
	os.RemoveAll(block)
	go s.watch(20 * time.Millisecond)
	for range 200 {
		if _, broken := state(); !broken {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if problem, broken := state(); broken || strings.Contains(problem, "jede Minute") || !strings.Contains(content(t, pkg, hostScript), "FLYPAD-REMOTE") {
		t.Fatal(problem)
	}
	s.use([]string{filepath.Join(s.dir, "gibtsnicht")})
	if problem, _ := state(); !strings.HasPrefix(problem, "Den Ordner des A32NX gibt es nicht mehr.") {
		t.Fatal(problem)
	}
}

// A damaged file costs nothing, the copy of the last change takes over.
func TestDamagedSettings(t *testing.T) {
	dir := t.TempDir()
	if err := newDesk(dir, "").change(func(v *settings) error { v.NextID = 7; return nil }); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "settings.json")
	for _, bad := range []string{"", `{"NextID": 7, "Win`, "\x00\x00\x00"} {
		os.WriteFile(file, []byte(bad), 0o644)
		if c := newDesk(dir, "").get(); c.NextID != 7 {
			t.Fatalf("%q: %v", bad, c)
		}
	}
	os.WriteFile(file+".gut", []byte("{"), 0o644)
	if c := newDesk(dir, "").get(); c.NextID != 0 {
		t.Fatal(c)
	}
}

// Two switches in a row must not write the same files at the same time.
func TestUseTwice(t *testing.T) {
	s, pkg := aircraftWith(t, sampleCameras(), true)
	s.dir = t.TempDir()
	s.desk = newDesk(s.dir, "")
	s.use([]string{pkg})
	for range 20 {
		var all sync.WaitGroup
		for _, zoom := range []string{"0.200", "0.31"} {
			s.desk.change(func(v *settings) error { v.Monitors.Zoom = zoom; return nil })
			all.Add(1)
			go func() { defer all.Done(); s.use([]string{pkg}) }()
		}
		all.Wait()
		var layout struct {
			Content []struct {
				Path string
				Size int
			}
		}
		json.Unmarshal([]byte(content(t, pkg, "layout.json")), &layout)
		for _, f := range layout.Content {
			if len(content(t, pkg, f.Path)) != f.Size {
				t.Fatalf("%s does not fit layout.json", f.Path)
			}
		}
	}
}

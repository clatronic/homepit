package main

// Several monitors for the view outside: what stands where, how far the outer pictures are turned, and the simulator's
// own list of render windows in UserCfg.opt.

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A monitor that Windows knows.
type display struct {
	Name       string // for example \\.\DISPLAY2
	X, Y, W, H int
	Inch       float64 // 0 if the monitor does not tell
	Main       bool
	Scale      float64 // 1.5 for 150 %
}

// A monitor on the pilot's desk.
type screen struct {
	Inch  float64
	Shape string  // a key of shapes
	On    string  // the display's name, "" as long as none is chosen
	Fine  float64 // degrees added by hand, outwards
}

type setup struct {
	Name                string
	Count               int
	Side                string // where the second of two monitors stands
	Left, Middle, Right screen
	FarLeft, FarRight   screen  // two more beyond the outer ones, if On is set
	Distance            float64 // from the eye to the middle monitor in cm
	Wider               bool    // front and side windows from the middle, instead of the open air
	Closer              float64 `json:",omitempty"` // how much closer everything is, in percent: 50 shows things twice as large
	Trim                float64 `json:",omitempty"` // the older zoom, see newDesk
}

type monitorSettings struct {
	Setups []setup
	Active int
	// What was last written for the simulator, and the render windows that were there before.
	Done *setup
	Old  string
	File string `json:",omitempty"` // the UserCfg.opt that these are from
	// How the main window was shown before: Windowed and FullscreenBorderless.
	OldMain [2]string
	Zoom    string // of the cameras for several monitors, "" for the usual one
	// The angles that were last written, and when. The simulator writes the file, too.
	Wrote   map[string]float64 `json:",omitempty"`
	WroteAt string             `json:",omitempty"`
	Pending bool               `json:",omitempty"` // set up as soon as the simulator has ended
	Failed  string             `json:",omitempty"` // why that did not work
	// The simulator's number of each monitor by its name, for the monitors as they were plugged in at that time.
	Numbers map[string]int `json:",omitempty"`
	Plugged string         `json:",omitempty"`
}

const mostCloser = 70

var shapes = map[string]float64{"16:9": 16.0 / 9, "21:9": 43.0 / 18, "32:9": 32.0 / 9}

func defaultSetups() []setup {
	wide, std := screen{Inch: 34, Shape: "21:9"}, screen{Inch: 24, Shape: "16:9"}
	return []setup{
		{Name: "34 Zoll und zwei 24er", Count: 3, Side: "right", Left: std, Middle: wide, Right: std, Distance: 70},
		{Name: "Drei gleiche", Count: 3, Side: "right", Left: std, Middle: std, Right: std, Distance: 70},
	}
}

func (m monitorSettings) current() setup {
	if m.Active < 0 || m.Active >= len(m.Setups) {
		return defaultSetups()[0]
	}
	return m.Setups[m.Active]
}

func (c setup) check() error {
	if c.Count < 1 || c.Count > 3 || c.Side != "left" && c.Side != "right" {
		return errors.New("Es gehen ein bis drei Monitore.")
	}
	if n := len([]rune(c.Name)); n < 1 || n > 40 {
		return errors.New("Der Name braucht 1 bis 40 Zeichen.")
	}
	if !(c.Distance >= 30 && c.Distance <= 300) {
		return errors.New("Der Abstand muss zwischen 30 und 300 cm liegen.")
	}
	if !(math.Abs(c.Closer) <= mostCloser) {
		return errors.New("Der Zoom geht bis 70 Prozent.")
	}
	for _, s := range []screen{c.Left, c.Middle, c.Right} {
		if !(s.Inch >= 10 && s.Inch <= 100) || shapes[s.Shape] == 0 {
			return errors.New("Die Größe muss zwischen 10 und 100 Zoll liegen.")
		}
		if !(math.Abs(s.Fine) <= 120) || len(s.On) > 200 {
			return errors.New("Die Feinabstimmung geht bis 120 Grad.")
		}
	}
	for _, s := range []screen{c.FarLeft, c.FarRight} {
		if s.On == "" {
			continue
		}
		if !(s.Inch >= 10 && s.Inch <= 100) || shapes[s.Shape] == 0 {
			return errors.New("Die Größe muss zwischen 10 und 100 Zoll liegen.")
		}
		if !(math.Abs(s.Fine) <= 120) || len(s.On) > 200 {
			return errors.New("Die Feinabstimmung ganz außen geht bis 120 Grad.")
		}
	}
	return nil
}

// far tells which of the two outermost monitors belong to the setup. Each stands beside the left or the right one.
func (c setup) far() (left, right bool) {
	left, right = c.used()
	return left && c.FarLeft.On != "", right && c.FarRight.On != ""
}

// used tells which of the outer monitors belong to the setup.
func (c setup) used() (left, right bool) {
	return c.Count == 3 || c.Count == 2 && c.Side == "left", c.Count == 3 || c.Count == 2 && c.Side == "right"
}

type spot struct {
	W, H         float64 // cm
	Angle, Stand float64 // degrees outwards: the picture in the simulator, and the monitor on the desk
}

type plan struct {
	Left, Middle, Right spot
	FarLeft, FarRight   spot
	Height              float64 // of the picture, in degrees
	Base, Real          float64 // the same without the pilot's own zoom, and as large as life
	Zoom                string
}

func rad(deg float64) float64 { return deg * math.Pi / 180 }
func deg(rad float64) float64 { return rad * 180 / math.Pi }

// half returns half the width of a picture in degrees. All windows of the simulator share the height.
func half(height, aspect float64) float64 { return deg(math.Atan(math.Tan(rad(height)/2) * aspect)) }

func (c setup) plan(all []display) plan {
	aspect := func(s screen) float64 {
		for _, d := range all {
			if d.Name == s.On && d.H > 0 {
				return float64(d.W) / float64(d.H)
			}
		}
		return shapes[s.Shape]
	}
	size := func(s screen) spot {
		h := s.Inch * 2.54 / math.Hypot(1, aspect(s))
		return spot{W: h * aspect(s), H: h}
	}
	p := plan{Left: size(c.Left), Middle: size(c.Middle), Right: size(c.Right)}
	if c.FarLeft.On != "" {
		p.FarLeft = size(c.FarLeft)
	}
	if c.FarRight.On != "" {
		p.FarRight = size(c.FarRight)
	}
	// At this height things look as large as they would through a window in place of the monitor.
	real := min(max(2*deg(math.Atan(p.Middle.H/2/c.Distance)), 18), 60)
	p.Height = max(real, 36) // a little more than life-size, and the window in front of the pilot still fits the middle monitor
	if c.Wider {
		p.Height = max(real, 46) // the front windows on a widescreen, the side windows beside it, see camera.go
	}
	p.Base, p.Real = p.Height, real
	p.Height = 2 * deg(math.Atan(math.Tan(rad(p.Base)/2)*(1-c.Closer/100)))
	round := func(v float64) float64 { return math.Round(v*10) / 10 }
	for _, o := range []struct {
		s, far *spot
		c, out screen
	}{{&p.Left, &p.FarLeft, c.Left, c.FarLeft}, {&p.Right, &p.FarRight, c.Right, c.FarRight}} {
		angle := half(p.Height, aspect(c.Middle)) + half(p.Height, aspect(o.c))
		stand := half(real, aspect(c.Middle)) + half(real, aspect(o.c))
		o.s.Angle, o.s.Stand = round(angle+o.c.Fine), round(stand)
		if o.out.On != "" { // beside its neighbour as planned, not as adjusted by hand
			o.far.Angle = min(round(min(angle+half(p.Height, aspect(o.c))+half(p.Height, aspect(o.out)), 180)+o.out.Fine), 180)
			o.far.Stand = round(stand + half(real, aspect(o.c)) + half(real, aspect(o.out)))
		}
	}
	p.Zoom = fmt.Sprintf("%.3f", p.Height/140) // see camera.go: measured by others, not documented
	return p
}

// ---------- UserCfg.opt ----------

var (
	customLine  = regexp.MustCompile(`(?m)^[ \t]*WindowCustom(\d+)\.(\w+)[ \t]*([^\r\n]*)\r?\n?`)
	installPath = regexp.MustCompile(`InstalledPackagesPath\s+"([^"]+)"`)
)

// video returns the settings of the main window and where a line can be added to them.
func video(cfg string) (main map[string]string, end int, err error) {
	main = map[string]string{}
	depth, at, in, after := 0, 0, false, -1
	for line := range strings.Lines(cfg) {
		text := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(text, "{"):
			if depth == 0 && strings.EqualFold(strings.TrimSpace(text[1:]), "Video") {
				in = true
			}
			depth++
		case strings.HasPrefix(text, "}"):
			depth--
			if in && depth == 0 {
				if after < 0 {
					after = at
				}
				return main, after, nil
			}
		case in && depth == 1 && !strings.HasPrefix(text, "WindowCustom"):
			key, value, _ := strings.Cut(text, " ")
			main[key] = strings.TrimSpace(value)
			if key == "PosY" {
				after = at + len(line)
			}
		}
		at += len(line)
	}
	return nil, 0, errors.New("Die Einstellungen des Simulators sehen anders aus als erwartet.")
}

// setWindows replaces the simulator's extra render windows and returns the lines that were there.
func setWindows(cfg, block string) (next, old string, err error) {
	first := -1
	for _, m := range customLine.FindAllStringIndex(cfg, -1) {
		if first < 0 {
			first = m[0]
		}
		old += cfg[m[0]:m[1]]
	}
	rest := customLine.ReplaceAllString(cfg, "")
	_, end, err := video(rest)
	if err != nil {
		return "", "", err
	}
	if first >= 0 {
		end = first
	}
	return rest[:end] + block + rest[end:], old, nil
}

var mainLines = [2]*regexp.Regexp{regexp.MustCompile(`(?m)^([ \t]*Windowed[ \t]+)(\S+)`), regexp.MustCompile(`(?m)^([ \t]*FullscreenBorderless[ \t]+)(\S+)`)}

// setMain changes how the main window is shown. An empty value leaves a line alone. It returns the values from before.
func setMain(cfg string, to [2]string) (next string, old [2]string) {
	for i, line := range mainLines {
		if m := line.FindStringSubmatchIndex(cfg); m != nil && to[i] != "" {
			old[i] = cfg[m[4]:m[5]]
			cfg = cfg[:m[4]] + to[i] + cfg[m[5]:]
		}
	}
	return cfg, old
}

// windowBlock describes one more render window without a frame, the way MSFS 2020 writes it.
func windowBlock(slot, monitor int, d display, angle float64, eol string) string {
	size := fmt.Sprintf("%d %d", d.W, d.H)
	out := ""
	for _, v := range [][2]string{
		{"Monitor", fmt.Sprint(monitor)}, {"Windowed", "0"}, {"FullscreenBorderless", "1"}, {"WindowActive", "1"}, {"Resolution", size},
		{"FullScreenResolution", size}, {"PosX", fmt.Sprint(d.X)}, {"PosY", fmt.Sprint(d.Y)}, {"CameraDegRotationAdd", fmt.Sprintf("0.000000 %.6f 0.000000", angle)},
	} {
		out += fmt.Sprintf("\tWindowCustom%d.%s %s%s", slot, v[0], v[1], eol)
	}
	return out
}

func displayAt(all []display, x, y int) int {
	return slices.IndexFunc(all, func(d display) bool { return x >= d.X && x < d.X+d.W && y >= d.Y && y < d.Y+d.H })
}

func windowPlace(all []display, v map[string]string) int {
	x, errX := strconv.Atoi(v["PosX"])
	y, errY := strconv.Atoi(v["PosY"])
	if errX != nil || errY != nil {
		return -1
	}
	return displayAt(all, x+16, y+16) // a large window lies a few pixels outside its monitor
}

// numbers finds out which number the simulator gives each display. Windows that already lie somewhere show it. The others
// get the remaining numbers in the order in which Windows lists the displays.
func numbers(cfg string, all []display) []int {
	out := make([]int, len(all))
	for i := range out {
		out[i] = -1
	}
	windows := map[string]map[string]string{}
	windows["main"], _, _ = video(cfg)
	for _, m := range customLine.FindAllStringSubmatch(cfg, -1) {
		if windows[m[1]] == nil {
			windows[m[1]] = map[string]string{}
		}
		windows[m[1]][m[2]] = strings.TrimSpace(m[3])
	}
	names := []string{}
	for name := range windows {
		names = append(names, name)
	}
	slices.Sort(names)
	slices.Reverse(names) // the main window first
	for _, name := range names {
		n, err := strconv.Atoi(windows[name]["Monitor"])
		if i := windowPlace(all, windows[name]); err == nil && n >= 0 && n < len(all) && i >= 0 && out[i] < 0 && !slices.Contains(out, n) {
			out[i] = n
		}
	}
	for i := range out {
		if out[i] < 0 && !slices.Contains(out, i) {
			out[i] = i
		}
	}
	for i := range out {
		for n := 0; out[i] < 0; n++ {
			if !slices.Contains(out, n) {
				out[i] = n
			}
		}
	}
	return out
}

// plugged tells one arrangement of monitors from another.
func plugged(all []display) string {
	names := []string{}
	for _, d := range all {
		names = append(names, fmt.Sprintf("%s %d %d %d %d", d.Name, d.X, d.Y, d.W, d.H))
	}
	slices.Sort(names)
	return strings.Join(names, "; ")
}

// numbers is about our own windows, too. Once the monitors are plugged in differently, the numbers in those are no longer
// true: Windows gave the names anew, and left and right would change places.
func (m monitorSettings) numbers(cfg string, all []display) map[string]int {
	if m.Plugged == plugged(all) && len(m.Numbers) == len(all) {
		return m.Numbers
	}
	if m.Done != nil {
		cfg = customLine.ReplaceAllString(cfg, "")
	}
	inOrder := slices.Clone(all)
	slices.SortStableFunc(inOrder, func(a, b display) int { return cmp.Compare(a.number(), b.number()) })
	out := map[string]int{}
	for i, n := range numbers(cfg, inOrder) {
		out[inOrder[i].Name] = n
	}
	return out
}

// number is the 2 in \\.\DISPLAY2.
func (d display) number() int {
	n, _ := strconv.Atoi(d.Name[strings.LastIndexFunc(d.Name, func(r rune) bool { return r < '0' || r > '9' })+1:])
	return n
}

// canSwap says whether the numbers of the left and the right monitor are known, so that they can change places.
func (m monitorSettings) canSwap(all []display) bool {
	return m.Done != nil && !m.Pending && m.Done.Count == 3 && m.Plugged == plugged(all) && len(m.Numbers) == len(all)
}

// swapSides is for when the simulator shows the left picture on the right monitor and the other way round.
func (s *server) swapSides() error {
	all := displays()
	if !s.desk.get().Monitors.canSwap(all) {
		return errors.New("Richte den Aufbau zuerst neu ein.")
	}
	return s.desk.change(func(v *settings) error {
		c, next := v.Monitors.Done, maps.Clone(v.Monitors.Numbers)
		next[c.Left.On], next[c.Right.On] = next[c.Right.On], next[c.Left.On]
		if left, right := c.far(); left && right {
			next[c.FarLeft.On], next[c.FarRight.On] = next[c.FarRight.On], next[c.FarLeft.On]
		}
		v.Monitors.Numbers = next
		return nil
	})
}

// inside says whether a folder lies in another one. D:\MSFS2020 does not lie in D:\MSFS.
func inside(folder, parent string) bool {
	clean := func(p string) string {
		return strings.TrimRight(strings.ToLower(filepath.ToSlash(filepath.Clean(p))), "/") + "/"
	}
	return strings.HasPrefix(clean(folder), clean(parent))
}

// simConfig finds the UserCfg.opt of the simulator whose aircraft we use.
func simConfig(folder string) string {
	found, newest := "", time.Time{}
	for _, file := range userConfigs() {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if s, err := os.Stat(file); err == nil && (found == "" || s.ModTime().After(newest)) { // the simulator that ran last
			found, newest = file, s.ModTime()
		}
		if m := installPath.FindSubmatch(data); m != nil && folder != "" && inside(folder, string(m[1])) {
			return file
		}
	}
	return found
}

// extraWindows counts the render windows the simulator has besides its main one.
func extraWindows(folder string) int {
	data, err := os.ReadFile(simConfig(folder))
	if err != nil {
		return 0
	}
	seen := map[string]bool{}
	for _, l := range customLine.FindAllStringSubmatch(string(data), -1) {
		seen[l[1]] = true
	}
	return len(seen)
}

// writeConfig keeps a copy of the old file. It writes into the file itself, because a new one would get other permissions
// in the folder of a Store app.
func (s *server) writeConfig(file string, old, next []byte) error {
	dir := filepath.Join(s.dir, "sicherung")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "UserCfg "+time.Now().Format("2006-01-02 15.04.05")+".opt"), old, 0o600); err != nil {
		return err
	}
	if copies, _ := filepath.Glob(filepath.Join(dir, "UserCfg *.opt")); len(copies) > 20 {
		// The first copy stays, it is from before HomePit.
		for _, f := range copies[1 : len(copies)-19] {
			os.Remove(f)
		}
	}
	err := os.WriteFile(file, next, 0o644)
	if err != nil {
		os.WriteFile(file, old, 0o644)
	}
	if errors.Is(err, os.ErrPermission) {
		log.Printf("UserCfg.opt: %v", err)
		return errors.New("Die Datei UserCfg.opt ist schreibgeschützt. Entferne in ihren Eigenschaften den Haken bei „Schreibgeschützt“ und versuche es noch einmal.")
	}
	return err
}

var errRunning = errors.New("Beende zuerst den Simulator. Solange er läuft, überschreibt er diese Einstellungen.")

// setUp turns the current setup into render windows of the simulator.
func (s *server) setUp() (string, error) {
	if simRunning() {
		return "", errRunning
	}
	all := displays()
	m := s.desk.get().Monitors
	c := m.current()
	p := c.plan(all)
	find := func(place string, v screen) (display, error) {
		if i := slices.IndexFunc(all, func(d display) bool { return d.Name == v.On }); i >= 0 {
			return all[i], nil
		}
		return display{}, fmt.Errorf("Wähle für „%s“ aus, welcher angeschlossene Monitor das ist.", place)
	}
	type outer struct {
		d     display
		angle float64
	}
	var windows []outer
	left, right := c.used()
	farLeft, farRight := c.far()
	for _, v := range []struct {
		used  bool
		place string
		on    screen
		angle float64
	}{{left, "Links", c.Left, -p.Left.Angle}, {right, "Rechts", c.Right, p.Right.Angle}, {farLeft, "Ganz links", c.FarLeft, -p.FarLeft.Angle}, {farRight, "Ganz rechts", c.FarRight, p.FarRight.Angle}} {
		if !v.used {
			continue
		}
		d, err := find(v.place, v.on)
		if err != nil {
			return "", err
		}
		windows = append(windows, outer{d, v.angle})
	}
	s.mu.Lock()
	folder, pkgs := s.folder, s.pkgs
	s.mu.Unlock()
	file := simConfig(folder)
	if file == "" {
		return "", errors.New("Die Einstellungen des Simulators wurden nicht gefunden. Starte ihn einmal, beende ihn wieder und tippe dann noch einmal auf „Eintragen“.")
	}
	if m.Done != nil && m.File != "" && m.File != file { // another simulator now, the first one gets its own windows back
		if err := s.restore(m.File, m); err != nil && !errors.Is(err, errNoConfig) {
			return "", err // what we know about its own windows must not get lost
		}
		m.Done, m.Old, m.OldMain = nil, "", [2]string{}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	eol := "\n"
	if strings.Contains(string(data), "\r\n") {
		eol = "\r\n"
	}
	block, number := "", m.numbers(string(data), all)
	for i, o := range windows {
		block += windowBlock(i, number[o.d.Name], o.d, o.angle, eol)
	}
	if len(windows) == 0 { // a single monitor needs none of ours
		block = strings.Join(customLine.FindAllString(string(data), -1), "")
		if m.Done != nil {
			block = m.Old
		}
	}
	next, old, err := setWindows(string(data), block)
	if err != nil {
		return "", err
	}
	before := s.desk.get().Monitors
	m.File = file
	if m.Done == nil {
		m.Old = old
	}
	// Without its title bar the middle picture has the height of the others.
	if len(windows) > 0 {
		var was [2]string
		if next, was = setMain(next, [2]string{"0", "1"}); m.OldMain == [2]string{} {
			m.OldMain = was
		}
	} else {
		next, _ = setMain(next, m.OldMain)
		m.OldMain = [2]string{}
	}
	m.Zoom, m.Done, m.Numbers, m.Plugged = p.Zoom, &c, number, plugged(all)
	// The old windows are noted before they go away.
	if err := s.desk.change(func(v *settings) error {
		v.Monitors.Old, v.Monitors.OldMain, v.Monitors.Zoom, v.Monitors.Done, v.Monitors.File = m.Old, m.OldMain, m.Zoom, m.Done, m.File
		v.Monitors.Numbers, v.Monitors.Plugged = m.Numbers, m.Plugged
		v.Monitors.Pending, v.Monitors.Failed = false, ""
		return nil
	}); err != nil {
		return "", err
	}
	if next != string(data) {
		if err := s.writeConfig(file, data, []byte(next)); err != nil {
			s.desk.change(func(v *settings) error { v.Monitors = before; return nil })
			return "", err
		}
	}
	if now, err := os.ReadFile(file); err == nil {
		wrote := c.written(string(now), all)
		log.Printf("Monitore eingerichtet in %s: %v, Kamera %s, Nummern %v", file, wrote, m.Zoom, m.Numbers)
		if len(wrote) != len(windows) {
			return "", errors.New("Die Winkel stehen nicht in den Einstellungen des Simulators. Versuch es noch einmal.")
		}
		s.desk.change(func(v *settings) error {
			v.Monitors.Wrote, v.Monitors.WroteAt = wrote, time.Now().Format("02.01., 15:04")
			return nil
		})
	}
	s.use(pkgs) // the cameras get their new zoom
	return "Fertig, die Fenster sind angelegt.", nil
}

var errNoConfig = errors.New("Die Einstellungen des Simulators wurden nicht gefunden.")

// restore writes the windows from before HomePit into this UserCfg.opt.
func (s *server) restore(file string, m monitorSettings) error {
	data, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		return errNoConfig
	} else if err != nil {
		return err
	}
	next, _, err := setWindows(string(data), m.Old)
	if err != nil {
		return err
	}
	if next, _ = setMain(next, m.OldMain); next == string(data) {
		return nil
	}
	return s.writeConfig(file, data, []byte(next))
}

// takeBack puts the simulator's render windows back to what they were.
func (s *server) takeBack() (string, error) {
	m := s.desk.get().Monitors
	if m.Done == nil {
		return "Es war nichts eingerichtet.", nil
	}
	if simRunning() {
		return "", errRunning
	}
	s.mu.Lock()
	folder, pkgs := s.folder, s.pkgs
	s.mu.Unlock()
	if err := s.restore(cmp.Or(m.File, simConfig(folder)), m); err != nil {
		return "", err
	}
	if err := s.desk.change(func(v *settings) error {
		v.Monitors.Done, v.Monitors.Old, v.Monitors.OldMain, v.Monitors.File, v.Monitors.Pending = nil, "", [2]string{}, "", false
		v.Monitors.Zoom = ""
		return nil
	}); err != nil {
		return "", err
	}
	s.use(pkgs) // the cameras get their own zoom back
	return "Die Fenster sind wieder wie vorher.", nil
}

// written reads back how far outwards the simulator's extra windows on the outer monitors are turned.
func (c setup) written(cfg string, all []display) map[string]float64 {
	windows := map[string]map[string]string{}
	for _, m := range customLine.FindAllStringSubmatch(cfg, -1) {
		if windows[m[1]] == nil {
			windows[m[1]] = map[string]string{}
		}
		windows[m[1]][m[2]] = strings.TrimSpace(m[3])
	}
	spots, out := c.spots(all), map[string]float64{}
	for _, v := range windows {
		turn := strings.Fields(v["CameraDegRotationAdd"])
		i := windowPlace(all, v)
		if i < 0 || len(turn) != 3 {
			continue
		}
		angle, err := strconv.ParseFloat(turn[1], 64)
		if err != nil {
			continue
		}
		switch place := spots[all[i].Name]; place {
		case "Left", "FarLeft":
			out[place] = -angle
		case "Right", "FarRight":
			out[place] = angle
		}
	}
	return out
}

// setUpLater does what the pilot has asked for while the simulator was running. The simulator saves its settings when it
// ends, so it has to be gone twice in a row.
func (s *server) setUpLater(every time.Duration) {
	gone := 0
	for range time.Tick(every) {
		if !s.desk.get().Monitors.Pending || simRunning() {
			gone = 0
			continue
		}
		if gone++; gone < 2 {
			continue
		}
		s.monitorsMu.Lock()
		if s.desk.get().Monitors.Pending {
			if _, err := s.setUp(); err != nil && err != errRunning {
				log.Printf("Monitore nach dem Beenden: %v", err)
				s.desk.change(func(v *settings) error { v.Monitors.Pending, v.Monitors.Failed = false, err.Error(); return nil })
			}
		}
		s.monitorsMu.Unlock()
		gone = 0
	}
}

// monitors serves the management of the monitors on the view page.
func (s *server) monitors(w http.ResponseWriter, r *http.Request) {
	say, bad := "", false
	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var m struct {
			Do     string
			View   string
			Setups []setup
			Active int
		}
		if json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&m) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		s.monitorsMu.Lock()
		var err error
		switch m.Do {
		case "save":
			if len(m.Setups) < 1 || len(m.Setups) > 12 || m.Active < 0 || m.Active >= len(m.Setups) {
				err = errors.New("Mehr als zwölf Aufbauten gehen nicht.")
			}
			for _, c := range m.Setups {
				if err == nil {
					err = c.check()
				}
			}
			if err == nil {
				err = s.desk.change(func(v *settings) error { v.Monitors.Setups, v.Monitors.Active = m.Setups, m.Active; return nil })
			}
			if err == nil {
				s.followSetup()
			}
		case "swap":
			if err = s.swapSides(); err != nil {
				break
			}
			if simRunning() {
				err = s.desk.change(func(v *settings) error { v.Monitors.Pending, v.Monitors.Failed = true, ""; return nil })
			} else {
				say, err = s.setUp()
			}
		case "apply":
			if pending := s.desk.get().Monitors.Pending; pending || simRunning() {
				err = s.desk.change(func(v *settings) error { v.Monitors.Pending, v.Monitors.Failed = !pending, ""; return nil })
			} else {
				say, err = s.setUp()
			}
		case "show":
			err = s.showPreview(m.View)
		case "hide":
			s.setPreview("")
		case "remove":
			say, err = s.takeBack()
		default:
			err = errors.New("Unbekannte Einstellung.")
		}
		s.monitorsMu.Unlock()
		if err != nil {
			log.Printf("Monitore %q: %v", m.Do, err)
			say, bad = err.Error(), true
		}
	}

	m := s.desk.get().Monitors
	if len(m.Setups) == 0 {
		m.Setups, m.Active = defaultSetups(), 0
	}
	all := displays()
	s.mu.Lock()
	folder := s.folder
	s.mu.Unlock()
	mainOn, others, config := "", 0, false
	var written map[string]float64
	changed := false
	if data, err := os.ReadFile(simConfig(folder)); err == nil {
		if main, _, err := video(string(data)); err == nil {
			config = true
			written = m.current().written(string(data), all)
			if m.Done != nil {
				now := m.Done.written(string(data), all)
				for place, angle := range m.Wrote {
					is, ok := now[place]
					changed = changed || !ok || math.Abs(is-angle) > .2
				}
			}
			if i := windowPlace(all, main); i >= 0 {
				mainOn = all[i].Name
			}
		}
		if m.Done == nil {
			others = extraWindows(folder)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{
		"Setups": m.Setups, "Active": m.Active, "Plan": m.current().plan(all), "Displays": all, "Running": simRunning(), "Config": config,
		"MainOn": mainOn, "Others": others, "Done": m.Done != nil, "Same": m.Done != nil && *m.Done == m.current() && m.Zoom == m.current().plan(all).Zoom, "Pending": m.Pending, "Swap": m.canSwap(all), "Failed": m.Failed, "Preview": s.previewing(), "Written": written, "Changed": changed, "WroteAt": m.WroteAt, "File": simConfig(folder), "Zoom": cmp.Or(m.Zoom, usualZoom), "Say": say, "Bad": bad,
	})
}

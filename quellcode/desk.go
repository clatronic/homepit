package main

// Windows on this PC: which views open by themselves, where they lie and how large they are.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type window struct {
	ID   int
	View string // the part of the address behind #, for example nd-fo-pur
	// Position and size as the browser counts them. Without a size the browser decides.
	X, Y, W, H int
	Full       bool
	seen       time.Time
	closing    bool
}

type settings struct {
	Folder    string   // A32NX folder, if the pilot named one
	Extended  []string `json:",omitempty"` // every folder that was extended, to put them all back in the end
	Manual    bool     // windows open only on request
	NoFrames  bool     `json:",omitempty"` // Cockpitfenster does not start with us
	NoSeat    bool     `json:",omitempty"` // the aircraft stays visible for the camera on the seat, see bare.go
	NoUpdates bool     `json:",omitempty"` // it does not look for newer versions
	Silent    bool     // this program does not speak the calls
	Headset   bool     // the copilot sounds like an intercom headset, here and on the page
	NextID    int
	Assistant time.Time `json:",omitzero"` // when a voice assistant was last here
	Windows   []*window
	Monitors  monitorSettings
	Start     startSettings
}

type desk struct {
	mu      sync.Mutex
	file    string
	browser string
	set     settings
	removed *window // the last one, see back
	unread  bool    // the file is there but could not be read. It must not be overwritten.
}

func (d *desk) has(id int) bool {
	return slices.ContainsFunc(d.get().Windows, func(w *window) bool { return w.ID == id })
}

// In the order and with the names of web/views.js, see TestViews.
var views = []struct{ ID, Label string }{
	{"home", "Übersicht"},
	{"cop", "Copilot"}, {"map", "Flugkarte"}, {"wx", "Wetter und Uhrzeit"}, {"real", "Echte Flüge"},
	{"pad", "flyPad"}, {"mcdu", "Bordcomputer (MCDU)"}, {"ovh", "Deckenpanel (Overhead)"},
	{"all", "Vier Hauptanzeigen"}, {"pfd", "Fluglage (PFD)"}, {"nd", "Navigation (ND)"}, {"ewd", "Triebwerke und Warnungen (E/WD)"}, {"sd", "Flugzeugsysteme (SD)"}, {"isis", "Reserve-Instrument (ISIS)"}, {"fcu", "Autopilot-Anzeige (FCU)"},
	{"win", "Ansicht wählen"}, {"fx", "Fenster-Effekte"}, {"track", "Headtracking"},
	{"coach", "Fluglehrer"}, {"fail", "Ausfälle üben"}, {"land", "Landung auswerten"},
	{"start", "Gespeicherte Einstellungen"}, {"desk", "Monitore einrichten"}, {"set", "Einstellungen"},
}

var viewPattern = regexp.MustCompile(`^([a-z]+)(-fo)?(-pur)?$`)

// viewLabel names a view, or returns "" if there is no such view.
func viewLabel(view string) string {
	m := viewPattern.FindStringSubmatch(view)
	if m == nil {
		return ""
	}
	if m[1] == "cam" {
		m[1] = "win" // the page before it, see index.html
	}
	for _, v := range views {
		if v.ID == m[1] {
			if m[2] != "" && slices.Contains([]string{"pfd", "nd", "all"}, v.ID) {
				return v.Label + ", Copilot"
			}
			return v.Label
		}
	}
	return ""
}

// viewLabelIn is viewLabel in another language.
func viewLabelIn(l, view string) string {
	name, seat, _ := strings.Cut(viewLabel(view), ", ")
	name, code, coded := strings.Cut(name, " (")
	if name = say(l, name); coded {
		name += " (" + code
	}
	if seat != "" {
		name += ", " + say(l, seat)
	}
	return name
}

func newDesk(dir, browser string) *desk {
	d := &desk{file: filepath.Join(dir, "settings.json"), browser: browser}
	data, err := readFile(d.file)
	if err == nil {
		if err := json.Unmarshal(data, &d.set); err != nil {
			log.Printf("Einstellungen nicht lesbar, sie liegen jetzt in settings.json.defekt: %v", err)
			if _, err := os.Stat(d.file + ".defekt"); err != nil { // the next change overwrites it
				os.WriteFile(d.file+".defekt", data, 0o644)
			}
			d.set = settings{}
			if data, err := readFile(d.file + ".gut"); err == nil && json.Unmarshal(data, &d.set) == nil {
				log.Print("Die Einstellungen kommen aus der Kopie der letzten Änderung")
			} else {
				d.set = settings{}
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		log.Printf("Einstellungen nicht lesbar, es wird nichts gespeichert: %v", err)
		d.unread = true
	}
	for i := range d.set.Monitors.Setups { // up to 0.23 this changed the zoom but not the angles
		if c := &d.set.Monitors.Setups[i]; c.Trim != 0 {
			c.Closer, c.Trim = min(max(100-c.Trim, -mostCloser), mostCloser), 0
		}
	}
	d.set.Windows = slices.DeleteFunc(d.set.Windows, func(w *window) bool { return w == nil || viewLabel(w.View) == "" })
	return d
}

// saveError says in plain words that something could not be written.
func saveError(err error) error {
	if err == nil {
		return nil
	}
	if log.Printf("Speichern: %v", err); errors.Is(err, os.ErrPermission) {
		return err
	}
	return errors.New("Das ließ sich nicht speichern. Ist die Festplatte voll?")
}

// change edits the settings and saves them.
func (d *desk) change(edit func(*settings) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.unread {
		return errors.New("Die Einstellungen sind gerade nicht lesbar. Starte HomePit neu.")
	}
	next := d.copy() // only what is on the disk counts, or a change that failed would be saved with the next one
	if err := edit(&next); err != nil {
		return err
	}
	data, err := json.MarshalIndent(next, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(d.file), 0o755); err != nil {
		return err
	}
	if err := saveError(writeFile(d.file, data)); err != nil {
		return err
	}
	if err := writeFile(d.file+".gut", data); err != nil { // for the case that something damages the file
		log.Printf("Kopie der Einstellungen: %v", err)
	}
	d.set = next
	return nil
}

func (d *desk) get() settings {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.copy()
}

// copy is for callers that hold the lock.
func (d *desk) copy() settings {
	s := d.set
	s.Windows = nil
	for _, w := range d.set.Windows {
		c := *w
		s.Windows = append(s.Windows, &c)
	}
	return s
}

var errNoWindow = errors.New("Dieses Fenster gibt es nicht mehr.")

func (d *desk) edit(id int, edit func(*window)) error {
	return d.change(func(s *settings) error {
		for _, w := range s.Windows {
			if w.ID == id {
				edit(w)
				return nil
			}
		}
		return errNoWindow
	})
}

// seen notes a sign of life. It is not worth a write to the disk.
func (d *desk) seen(id int) (known, placed bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.set.Windows {
		if w.ID == id && !w.closing {
			w.seen = time.Now()
			return true, w.W > 0
		}
	}
	return false, false
}

// gone notes that a window was closed.
func (d *desk) gone(id int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.set.Windows {
		if w.ID == id {
			w.seen = time.Time{}
		}
	}
}

func (d *desk) add(view string) (int, error) {
	id := 0
	err := d.change(func(s *settings) error {
		if len(s.Windows) >= 16 {
			return errors.New("Mehr als 16 Fenster gehen nicht.")
		}
		s.NextID++
		id = s.NextID
		s.Windows = append(s.Windows, &window{ID: id, View: view})
		return nil
	})
	return id, err
}

func (d *desk) profile(id int) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "FlyPadRemote", "Fenster", fmt.Sprint(id))
}

// back undoes the last removal.
func (d *desk) back() error {
	err := d.change(func(s *settings) error {
		if d.removed == nil {
			return errNoWindow
		}
		if !slices.ContainsFunc(s.Windows, func(w *window) bool { return w.ID == d.removed.ID }) { // a lineup may have brought it back
			s.Windows = append(s.Windows, d.removed)
		}
		return nil
	})
	if err == nil {
		d.mu.Lock()
		d.removed = nil
		d.mu.Unlock()
	}
	return err
}

func (d *desk) remove(id int) error {
	var gone *window
	err := d.change(func(s *settings) error {
		for _, w := range s.Windows {
			if w.ID == id {
				c := *w
				c.seen = time.Time{}
				gone = &c
			}
		}
		s.Windows = slices.DeleteFunc(s.Windows, func(w *window) bool { return w.ID == id })
		return nil
	})
	if err == nil {
		d.mu.Lock()
		if gone != nil {
			d.removed = gone
		}
		d.mu.Unlock()
		go func() {
			// The window closes itself first, and the browser needs a moment to let go of its files.
			for range 10 {
				time.Sleep(3 * time.Second)
				if d.has(id) {
					return
				}
				if !profileInUse(d.profile(id)) && os.RemoveAll(d.profile(id)) == nil {
					return
				}
			}
		}()
	}
	return err
}

// browserArgs opens a window of its own: without tabs and address line, at its old place.
// Each window has its own profile, because a running browser ignores the place given for a further window.
func browserArgs(w *window, profile, base, key string) []string {
	args := []string{
		"--app=" + fmt.Sprintf("%s/?k=%s&win=%d#%s", base, key, w.ID, w.View),
		"--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check", "--disable-background-mode", "--hide-crash-restore-bubble",
	}
	if w.W > 0 && w.H > 0 {
		args = append(args, fmt.Sprintf("--window-position=%d,%d", w.X, w.Y), fmt.Sprintf("--window-size=%d,%d", w.W, w.H))
	}
	if w.Full {
		args = append(args, "--start-fullscreen")
	}
	return args
}

func (d *desk) open(id int, base, key string) error {
	for _, w := range d.get().Windows {
		if w.ID != id {
			continue
		}
		browser := d.browser
		if browser == "" {
			browser = findBrowser()
		}
		if browser == "" {
			return errors.New("Weder Edge noch Chrome gefunden.")
		}
		profile := d.profile(id)
		if err := os.MkdirAll(profile, 0o755); err != nil {
			return err
		}
		cmd := exec.Command(browser, browserArgs(w, profile, base, key)...)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("Der Browser startet nicht: %w", err)
		}
		go cmd.Wait()
		return nil
	}
	return errNoWindow
}

// reopen closes a window and opens it anew. A browser that is still running would ignore how the new one should look.
func (d *desk) reopen(id int, base, key string) {
	closing := func(on bool) {
		d.mu.Lock()
		defer d.mu.Unlock()
		for _, w := range d.set.Windows {
			if w.ID == id {
				w.closing = on
			}
		}
	}
	closing(true)
	for range 40 {
		time.Sleep(200 * time.Millisecond)
		if !profileInUse(d.profile(id)) {
			break
		}
	}
	closing(false)
	if err := d.open(id, base, key); err != nil {
		log.Printf("Fenster %d: %v", id, err)
	}
}

// closeAll has the pages of all windows close themselves and waits for the browsers to end.
func (d *desk) closeAll(limit time.Duration) {
	d.mu.Lock()
	for _, w := range d.set.Windows {
		w.closing = true
	}
	d.mu.Unlock()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if !slices.ContainsFunc(d.get().Windows, func(w *window) bool { return profileInUse(d.profile(w.ID)) }) {
			return
		}
	}
}

// openAll opens the remembered windows. Windows that are still there stay as they are.
func (d *desk) openAll(base, key string) {
	for _, w := range d.get().Windows {
		if profileInUse(d.profile(w.ID)) {
			continue
		}
		if err := d.open(w.ID, base, key); err != nil {
			log.Printf("Fenster %s: %v", viewLabel(w.View), err)
		}
	}
}

// folderOf accepts the aircraft's folder or the Community folder above it.
func folderOf(input string) (string, error) {
	input = strings.Trim(strings.TrimSpace(input), `"`)
	if input == "" {
		return "", nil
	}
	for _, dir := range []string{input, filepath.Join(input, packageName)} {
		if _, err := os.Stat(filepath.Join(dir, "layout.json")); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(hostScript))); err == nil {
			return filepath.Clean(dir), nil
		}
	}
	return "", errors.New("In diesem Ordner liegt kein FlyByWire A32NX.")
}

package main

// A cockpit under a name: what the monitors show, the pilot's place, effects, weather, windows on this PC and the pages of
// the tablets, for example for flying alone or with a friend. One tap brings all of it back. And the check whether
// everything is ready to fly.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type lineup struct {
	Name    string
	Camera  string          `json:",omitempty"`
	Weather *startWeather   `json:",omitempty"`
	Look    json.RawMessage `json:",omitempty"` // of Cockpitfenster, only that program knows what is in it
	Lang    string          `json:",omitempty"` // the language of its text
	Windows []window        `json:",omitempty"`
	Devices []device        `json:",omitempty"`
}

// device is a tablet, a phone or another PC, and the view that is open there.
type device struct {
	ID   string // made up by the page
	Kind string // tablet, phone or pc
	View string // as in window
}

const mostLineups = 8

func (d device) ok() bool {
	return d.ID != "" && len(d.ID) <= 40 && slices.Contains([]string{"tablet", "phone", "pc"}, d.Kind) && viewLabel(d.View) != ""
}

// newest finds the connection of every device. A second tab of the same browser is the same device, the last page counts.
func (h *hub) newest() map[string]*conn {
	out := map[string]*conn{}
	for c := range h.tablets {
		if o := out[c.page.ID]; c.page.ok() && (o == nil || o.pageNo < c.pageNo) {
			out[c.page.ID] = c
		}
	}
	return out
}

// open lists the devices that have HomePit open, each once.
func (h *hub) open() []device {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []device
	for _, c := range h.newest() {
		out = append(out, c.page)
	}
	slices.SortFunc(out, func(a, b device) int { return strings.Compare(a.Kind+a.ID, b.Kind+b.ID) })
	return out
}

// turn opens the views on the devices. The one that asked for it does that itself, after it has shown the answer.
func (h *hub) turn(devices []device, except string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.newest()
	for _, d := range devices {
		if c := now[d.ID]; c != nil && d.ID != except {
			c.send(msg{"t": "show", "view": d.View})
		}
	}
}

// askFrames reads from Cockpitfenster, or with a body sends to it.
func (s *server) askFrames(path string, body []byte) ([]byte, error) {
	target := s.frameTarget()
	if target == nil {
		return nil, http.ErrServerClosed
	}
	method, content := http.MethodGet, io.Reader(nil)
	if body != nil {
		method, content = http.MethodPost, bytes.NewReader(body)
	}
	r, err := http.NewRequest(method, target.JoinPath(path).String(), content)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Origin", target.Scheme+"://"+target.Host)
	r.Header.Set("Content-Type", "application/json")
	answer, err := (&http.Client{Timeout: 3 * time.Second}).Do(r)
	if err != nil {
		return nil, errors.New("Cockpitfenster antwortet nicht") // the address holds its key, so it stays out of the log
	}
	defer answer.Body.Close()
	data, err := io.ReadAll(io.LimitReader(answer.Body, 65536))
	if err == nil && answer.StatusCode != http.StatusOK {
		err = errors.New(answer.Status)
	}
	return data, err
}

// look is what the monitors show right now, nil without the program for it.
func (s *server) look() json.RawMessage {
	data, err := s.askFrames("look", nil)
	if err != nil || !json.Valid(data) {
		return nil
	}
	return data
}

// text says in a few words what the monitors show. Only Cockpitfenster can word it, so another language gets none.
func (l lineup) text(lang string) string {
	var v struct{ Text string }
	if l.Lang == "" || l.Lang == lang {
		json.Unmarshal(l.Look, &v)
	}
	return v.Text
}

func lineupName(name string) string { return strings.Join(strings.Fields(name), " ") }

func (c startSettings) named(name string) int {
	return slices.IndexFunc(c.Lineups, func(l lineup) bool { return strings.EqualFold(l.Name, name) })
}

// room tells why a lineup of this name cannot be saved.
func (c startSettings) room(name string) error {
	switch {
	case name == "":
		return errors.New("Gib zuerst einen Namen ein.")
	case utf8.RuneCountInString(name) > 40:
		return errors.New("Der Name ist zu lang.")
	case c.named(name) < 0 && len(c.Lineups) >= mostLineups:
		return errors.New("Mehr als acht gespeicherte Einstellungen gehen nicht. Lösche zuerst eine.")
	}
	return nil
}

const mostDevices = 16

// keep saves the cockpit as it is now. A name that is already there gets the new state. The PC that asks does not count: the
// page for this is open there, and it would jump away from the overview after every tap. A tablet counts with the page before.
// Without the simulator camera and weather are not known. Then a name that is already there keeps its own.
func (s *server) keep(name, asks, camera string, weather *startWeather) error {
	name = lineupName(name)
	now := lineup{Name: name, Look: s.look(), Lang: s.lang(), Devices: slices.DeleteFunc(s.hub.open(), func(d device) bool { return d.ID == asks && d.Kind == "pc" })}
	return s.desk.change(func(v *settings) error {
		now.Camera, now.Weather = v.Start.Camera, v.Start.Weather
		if i := v.Start.named(name); i >= 0 {
			now.Camera, now.Weather = v.Start.Lineups[i].Camera, v.Start.Lineups[i].Weather
		}
		if camera != "" {
			now.Camera = camera
		}
		if weather != nil {
			now.Weather = weather
		}
		for _, w := range v.Windows {
			now.Windows = append(now.Windows, *w)
		}
		if err := v.Start.room(name); err != nil {
			return err
		}
		i := v.Start.named(name)
		if i < 0 {
			i, v.Start.Lineups = len(v.Start.Lineups), append(slices.Clone(v.Start.Lineups), lineup{})
		} else {
			v.Start.Lineups = slices.Clone(v.Start.Lineups)
			// Without the program there is nothing new to keep, and a tablet that sleeps keeps its page.
			old := v.Start.Lineups[i]
			if now.Look == nil {
				now.Look, now.Lang = old.Look, old.Lang
			}
			for _, d := range old.Devices {
				if len(now.Devices) < mostDevices && !slices.ContainsFunc(now.Devices, func(o device) bool { return o.ID == d.ID }) {
					now.Devices = append(now.Devices, d)
				}
			}
		}
		v.Start.Lineups[i], v.Start.Active, v.Start.Camera, v.Start.Weather = now, name, now.Camera, now.Weather
		return v.Start.check()
	})
}

func (s *server) forget(name string) error {
	return s.desk.change(func(v *settings) error {
		v.Start.Lineups = slices.DeleteFunc(slices.Clone(v.Start.Lineups), func(l lineup) bool { return l.Name == name })
		if v.Start.Active == name {
			v.Start.Active = ""
		}
		return nil
	})
}

// active is the lineup that was set last.
func (c startSettings) active() *lineup {
	for i := range c.Lineups {
		if c.Lineups[i].Name == c.Active {
			return &c.Lineups[i]
		}
	}
	return nil
}

// take makes a lineup the active one, with its camera, weather and windows.
func (s *server) take(name string) error {
	var again []int // windows that are open but have to look different
	err := s.desk.change(func(v *settings) error {
		i := slices.IndexFunc(v.Start.Lineups, func(l lineup) bool { return l.Name == name })
		if i < 0 {
			return errors.New("Diese Einstellung gibt es nicht mehr.")
		}
		l := v.Start.Lineups[i]
		v.Start.Active, v.Start.Camera, v.Start.Weather = name, l.Camera, l.Weather
		if v.Start.NoWindows {
			return nil
		}
		// A window that no lineup knows was made after them all. It stays.
		again = v.lay(l.Windows, func(id int) bool {
			return !slices.ContainsFunc(v.Start.Lineups, func(l lineup) bool {
				return slices.ContainsFunc(l.Windows, func(w window) bool { return w.ID == id })
			})
		})
		return nil
	})
	s.redraw(again)
	return err
}

// lay puts these windows in place of the present ones, except for those that stay. It returns the ones that have to look
// different. The pages of windows that are no longer there close themselves.
func (v *settings) lay(list []window, stays func(id int) bool) (again []int) {
	var next []*window
	for _, w := range list {
		w.seen, w.closing = time.Time{}, false
		for _, o := range v.Windows {
			if o.ID != w.ID {
				continue
			}
			w.seen, w.closing = o.seen, o.closing
			if o.View != w.View || o.Full != w.Full || o.X != w.X || o.Y != w.Y || o.W != w.W || o.H != w.H {
				again = append(again, w.ID)
			}
		}
		next = append(next, &w)
	}
	for _, o := range v.Windows {
		if stays(o.ID) && !slices.ContainsFunc(next, func(w *window) bool { return w.ID == o.ID }) {
			next = append(next, o)
		}
	}
	v.Windows = next
	return again
}

// redraw opens windows anew that are open and have to look different.
func (s *server) redraw(ids []int) {
	key, _ := s.secrets()
	for _, id := range ids {
		if profileInUse(s.desk.profile(id)) {
			go s.desk.reopen(id, s.base(), key)
		}
	}
}

// ready serves the check for the overview: is everything there that a flight needs?
func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	connected, _ := s.hub.status()
	s.mu.Lock()
	problem, folder, waiting := s.problem, s.folder, s.waiting
	s.mu.Unlock()
	var now struct {
		Sim, Plane, Monitors, Problem string
		Devices                       int
		Frames                        bool   // there is a page for the monitors
		Say                           string // what is left to do for the monitors, in the language of the pages
		PC                            bool   // the page is open on the PC itself
	}
	now.PC, now.Sim, now.Plane = isLoopback(r), "off", "off"
	if connected || simRunning() {
		now.Sim = "ok"
	}
	switch {
	case folder == "" && !connected:
		now.Plane = "missing"
	case waiting:
		now.Plane = "restart"
	case problem != "" && problem != goodNews && !connected:
		now.Plane = "problem"
		if now.PC {
			now.Problem = problem // it may name folders of this PC
		}
	case connected:
		now.Plane = "ok"
	case now.Sim == "ok":
		now.Plane = "wait"
	}
	now.Frames = s.frameTarget() != nil || frameProgram() != ""
	if state, _ := s.monitorState(); state == "" {
		now.Monitors = "none"
	} else {
		now.Monitors = state
	}
	if s.desk.get().Monitors.Pending {
		now.Monitors = "pending"
	}
	if data, err := s.askFrames("bereit", nil); err == nil {
		var v struct{ Monitors, Say string }
		if json.Unmarshal(data, &v) == nil && v.Monitors != "" {
			if now.Monitors = v.Monitors; v.Monitors == "undone" {
				now.Say = v.Say
			}
		}
	}
	now.Devices = s.hub.others()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(now)
}

// others counts the devices apart from this PC.
func (h *hub) others() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	hosts := map[string]bool{}
	for c := range h.tablets {
		if !c.local {
			hosts[c.host] = true
		}
	}
	return len(hosts)
}

// goLineup sets the active lineup and says whether that included the view. except is the device that asks.
func (s *server) goLineup(except string) (seen bool) {
	c := s.desk.get().Start
	l := c.active()
	if l == nil {
		return false
	}
	if l.Look != nil && !c.NoCamera {
		if _, err := s.askFrames("look", l.Look); err != nil {
			log.Printf("Aufbau, Blick: %v", err)
		} else {
			seen = true
		}
	}
	if !c.NoPages {
		s.hub.turn(l.Devices, except)
	}
	return seen
}

// undoing is how things were before the pilot saved, deleted or set a lineup.
type undoing struct {
	start   startSettings
	set     bool // a lineup was set, only then more than the list has changed
	windows []window
	nextID  int // windows with a higher number came later
	look    json.RawMessage
	devices []device
}

// snapshot is the present state for the button that undoes the next change, with set for one that sets a lineup.
func (s *server) snapshot(set bool) *undoing {
	now := s.desk.get()
	b := &undoing{start: now.Start, nextID: now.NextID, set: set}
	if set {
		for _, w := range now.Windows {
			b.windows = append(b.windows, *w)
		}
		b.look, b.devices = s.look(), s.hub.open()
	}
	return b
}

// note keeps it, once the change is made. A change that failed leaves the older one.
func (s *server) note(b *undoing) {
	s.mu.Lock()
	s.before = b
	s.mu.Unlock()
}

// undo takes back the last change of the lineups, and nothing else that was changed since. The device that asks stays
// where it is.
func (s *server) undo(asks string) error {
	s.mu.Lock()
	b := s.before
	s.mu.Unlock()
	if b == nil {
		return errors.New("Es gibt nichts mehr rückgängig zu machen.")
	}
	var again []int
	if err := s.desk.change(func(v *settings) error {
		v.Start.Lineups, v.Start.Active, v.Start.Camera, v.Start.Weather = b.start.Lineups, b.start.Active, b.start.Camera, b.start.Weather
		if b.set && !v.Start.NoWindows {
			again = v.lay(b.windows, func(id int) bool { return id > b.nextID })
		}
		return nil
	}); err != nil {
		return err
	}
	s.note(nil)
	c := s.desk.get().Start
	if !b.set {
		s.hub.begin(c.plan(), false)
		return nil
	}
	s.redraw(again)
	if !c.NoWindows {
		key, _ := s.secrets()
		s.desk.openAll(s.base(), key)
	}
	if b.look != nil && !c.NoCamera {
		if _, err := s.askFrames("look", b.look); err != nil {
			log.Printf("Rückgängig, Blick: %v", err)
		} else {
			c.NoCamera = true // that has moved it already, see goStart
		}
	}
	if !c.NoPages {
		s.hub.turn(b.devices, asks)
	}
	// Without a lineup before, nobody knows what the weather was.
	s.hub.begin(c.plan(), c.Active != "")
	return nil
}

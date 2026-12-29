package main

// Has flyPad Remote set up the simulator: It knows where the settings are, keeps a copy of them, and can undo it.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const setupName = "Cockpitfenster"

type flyScreen struct {
	Inch  float64
	Shape string
	On    string
	Fine  float64
}

type flySetup struct {
	Name                string
	Count               int
	Side                string
	Left, Middle, Right flyScreen
	FarLeft, FarRight   *flyScreen `json:",omitempty"`
	Distance            float64
	Wider               bool
	Closer              float64
}

type flyState struct {
	Setups []flySetup
	Active int
	Plan   struct {
		Left, Right  struct{ Angle float64 }
		FarLeft      struct{ Angle float64 }
		FarRight     struct{ Angle float64 }
		Base, Height float64
	}
	Running, Config, Done, Same, Pending bool
	Changed, Bad                         bool
	Failed, Say, Zoom, MainOn            string // MainOn has the simulator's main window, empty if that is not known
	Written                              map[string]float64
}

type flypad struct{ base, dir string }

var errNoFlypad = errors.New("HomePit läuft nicht. Starte es, dann trägt der Assistent alles ein.")

// monitors asks flyPad Remote, or has it do something.
func (f flypad) monitors(what any) (s flyState, err error) {
	key, err := os.ReadFile(filepath.Join(f.dir, "key.txt"))
	if err != nil {
		return s, errNoFlypad
	}
	method, body := http.MethodGet, []byte(nil)
	if what != nil {
		method = http.MethodPost
		body, _ = json.Marshal(what)
	}
	r, err := http.NewRequest(method, f.base+"/monitors", bytes.NewReader(body))
	if err != nil {
		return s, err
	}
	r.Header.Set("Origin", f.base)
	r.Header.Set("Cookie", "flypad="+strings.TrimSpace(string(key)))
	direct := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	got, err := direct.Do(r)
	if err != nil {
		return s, errNoFlypad
	}
	defer got.Body.Close()
	if got.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(got.Body, 1<<20)).Decode(&s) != nil {
		return s, errors.New("Diese Fassung von HomePit kennt mehrere Monitore noch nicht. Es muss 0.24 oder neuer sein.")
	}
	if s.Bad {
		return s, errors.New(s.Say)
	}
	return s, nil
}

// menu has HomePit open its own menu on this monitor. An older HomePit does not know how.
func (f flypad) menu(view string, on display) error {
	key, err := os.ReadFile(filepath.Join(f.dir, "key.txt"))
	if err != nil {
		return errNoFlypad
	}
	body, _ := json.Marshal(map[string]any{"View": view, "On": on})
	r, err := http.NewRequest(http.MethodPost, f.base+"/setup/menu", bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("X-FlyPad-Key", strings.TrimSpace(string(key)))
	got, err := (&http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(r)
	if err != nil {
		return errNoFlypad
	}
	got.Body.Close()
	if got.StatusCode != http.StatusOK {
		return errors.New(got.Status)
	}
	return nil
}

func flyShape(aspect float64) string {
	switch {
	case aspect > 3:
		return "32:9"
	case aspect > 2.05:
		return "21:9"
	}
	return "16:9"
}

func (s screen) fly() flyScreen {
	if s.Name == "" {
		return flyScreen{Inch: 24, Shape: "16:9"}
	}
	return flyScreen{Inch: s.Inch, Shape: flyShape(s.aspect()), On: s.Name}
}

func (d desk) fly() flySetup {
	c := flySetup{Name: setupName, Count: 1, Side: "right", Left: d.Left.fly(), Middle: d.Middle.fly(), Right: d.Right.fly(), Distance: d.Distance}
	if d.Left.Name != "" {
		c.Count++
		c.Side = "left"
	}
	if d.Right.Name != "" {
		c.Count++
		c.Side = "right"
	}
	for to, s := range map[**flyScreen]screen{&c.FarLeft: d.FarLeft, &c.FarRight: d.FarRight} {
		if s.Name != "" {
			f := s.fly()
			*to = &f
		}
	}
	return c
}

// setUp hands the plan to flyPad Remote. There an angle is what it works out itself plus a correction by hand, so ask first.
func (f flypad) setUp(d desk) (flyState, error) {
	s, err := f.monitors(nil)
	if err != nil {
		return s, err
	}
	p, c := d.plan(), d.fly()
	before, was := slices.Clone(s.Setups), s.Active
	at := slices.IndexFunc(s.Setups, func(c flySetup) bool { return c.Name == setupName })
	if at < 0 {
		if len(s.Setups) >= 12 {
			return s, errors.New("In HomePit sind schon zwölf Aufbauten gespeichert. Lösche dort einen.")
		}
		at = len(s.Setups)
		s.Setups = append(s.Setups, c)
	}
	save := func() error {
		s.Setups[at] = c
		all := s.Setups
		s, err = f.monitors(map[string]any{"Do": "save", "Setups": all, "Active": at})
		return err
	}
	if err := save(); err != nil {
		return s, err
	}
	// An older one leaves out what it does not know.
	if got := s.Setups[at]; c.FarLeft != nil && got.FarLeft == nil || c.FarRight != nil && got.FarRight == nil {
		f.monitors(map[string]any{"Do": "save", "Setups": before, "Active": was})
		return s, errors.New("Diese Fassung von HomePit kennt nur drei Monitore. Hol dir zuerst eine neuere.")
	}
	half := func(v float64) float64 { return math.Tan(v * math.Pi / 360) }
	c.Closer = min(max(100*(1-half(p.Zoom*140)/half(s.Plan.Base)), -70), 70)
	c.Closer = math.Round(c.Closer*10) / 10
	if err := save(); err != nil {
		return s, err
	}
	fine := func(want, has float64) float64 { return min(max(math.Round((want-has)*10)/10, -120), 120) }
	if d.Left.Name != "" {
		c.Left.Fine = fine(p.SetLeft, s.Plan.Left.Angle)
	}
	if d.Right.Name != "" {
		c.Right.Fine = fine(p.SetRight, s.Plan.Right.Angle)
	}
	if c.FarLeft != nil {
		c.FarLeft.Fine = fine(p.SetFarLeft, s.Plan.FarLeft.Angle)
	}
	if c.FarRight != nil {
		c.FarRight.Fine = fine(p.SetFarRight, s.Plan.FarRight.Angle)
	}
	if err := save(); err != nil {
		return s, err
	}
	if !s.Pending { // asking again would call it off
		if s, err = f.monitors(map[string]any{"Do": "apply"}); err != nil {
			return s, err
		}
	}
	return s, nil
}

// takeBack undoes what setUp has done to the simulator, also what is only waiting for its end.
func (f flypad) takeBack() (flyState, error) {
	s, err := f.monitors(nil)
	if err == nil && s.Pending {
		s, err = f.monitors(map[string]any{"Do": "apply"}) // calls it off
	}
	if err != nil || !s.Done {
		s.Say = "Die Fenster sind wieder wie vorher."
		return s, err
	}
	return f.monitors(map[string]any{"Do": "remove"})
}

// step says in one sentence what is left to do.
func (s flyState) step(d desk) (text string, done bool) {
	p := d.plan()
	near := func(place string, want float64) bool {
		v, ok := s.Written[place]
		return want == 0 || ok && math.Abs(v-want) < 6 // flyPad Remote stops a few degrees early, see Clipped
	}
	mine := s.Active >= 0 && s.Active < len(s.Setups) && s.Setups[s.Active].Name == setupName
	switch {
	case s.Failed != "":
		return "Das Eintragen hat nicht geklappt: " + s.Failed, false
	case s.Pending:
		return "Vorgemerkt. Beende den Simulator einmal ganz und starte ihn neu, dann gilt die neue Ansicht.", false
	case mine && s.Same && near("Left", p.SetLeft) && near("Right", p.SetRight) && near("FarLeft", p.SetFarLeft) && near("FarRight", p.SetFarRight):
		if s.MainOn != "" && d.Middle.Name != "" && s.MainOn != d.Middle.Name {
			if d.Left.Name == "" && d.Right.Name == "" { // with one there is no middle
				return "Das Hauptfenster vom Simulator liegt noch auf einem anderen Monitor. Hol es mit Umschalt+Windows+Pfeiltaste auf den Monitor, den du hier eingerichtet hast, und beende den Simulator danach einmal.", false
			}
			return "Das Hauptfenster vom Simulator liegt noch auf einem anderen Monitor. Hol es mit Umschalt+Windows+Pfeiltaste auf den mittleren Monitor und beende den Simulator danach einmal.", false
		}
		return "Eingetragen. Lief der Simulator noch, starte ihn einmal neu.", true
	}
	return "Noch nicht eingetragen.", false
}

package main

// The cockpit start: view, weather, monitors and windows the way the pilot has saved them, with one tap. The view and the
// weather also come by themselves on a new flight. sim/agent.js notices the flight and carries out its part.

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"slices"
)

// Weather as the weather page worked it out. sim/agent.js keeps every number within its limits.
type startWeather struct {
	Live   bool        `json:"live"`
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Level  string      `json:"level"`
	Rel    float64     `json:"rel"` // degrees between the wind and Ref
	Ref    string      `json:"ref"` // auto, from, to: a runway in the FMS. nose: the aircraft
	Clouds [][]float64 `json:"clouds"`
	Wind   float64     `json:"wind"`
	Gust   float64     `json:"gust"`
	Aloft  float64     `json:"aloft"`
	Temp   float64     `json:"temp"`
	Rain   float64     `json:"rain"`
	Snow   float64     `json:"snow"`
	Storm  float64     `json:"storm"`
	Haze   float64     `json:"haze"`
}

type startSettings struct {
	Camera  string // an id from camera.go or "cockpit", "" as long as none is saved
	Weather *startWeather
	Auto    bool // by itself on every new flight
	// Parts that are left out.
	NoCamera, NoWeather, NoMonitors, NoWindows bool
	NoPages                                    bool     `json:",omitempty"`
	Lineups                                    []lineup `json:",omitempty"` // see lineup.go
	Active                                     string   `json:",omitempty"`
}

func (c startSettings) check() error {
	known := c.Camera == "" || c.Camera == "cockpit"
	for _, e := range extraCameras {
		known = known || e.id == c.Camera
	}
	if !known {
		return errors.New("Diesen Blick gibt es nicht.")
	}
	w := c.Weather
	if w == nil || w.Live {
		return nil
	}
	if w.ID == "" || w.Name == "" || len(w.ID) > 40 || len(w.Name) > 200 || len(w.Level) > 60 || len(w.Clouds) > 3 || !slices.Contains([]string{"auto", "from", "to", "nose"}, w.Ref) {
		return errors.New("Dieses Wetter lässt sich nicht merken.")
	}
	for _, layer := range w.Clouds {
		if len(layer) != 5 {
			return errors.New("Dieses Wetter lässt sich nicht merken.")
		}
	}
	return nil
}

// plan is the simulator's part.
func (c startSettings) plan() any {
	p := map[string]any{"auto": c.Auto}
	if c.Camera != "" && !c.NoCamera {
		p["camera"] = c.Camera
	}
	if c.Weather != nil && !c.NoWeather {
		p["weather"] = c.Weather
	}
	return p
}

// monitorState tells whether the simulator's windows fit the chosen setup: "" without a setup, "ok" or "missing".
// The simulator writes its list of windows anew when it ends, and a window that was closed is gone then.
func (s *server) monitorState() (state, name string) {
	m := s.desk.get().Monitors
	if m.Done == nil {
		return "", ""
	}
	c := m.current()
	want := 0
	left, right := c.used()
	for _, on := range []bool{left, right} {
		if on {
			want++
		}
	}
	s.mu.Lock()
	folder := s.folder
	s.mu.Unlock()
	if *m.Done == c && (want == 0 || extraWindows(folder) == want) {
		return "ok", c.Name
	}
	return "missing", c.Name
}

// start serves the page of the cockpit start.
func (s *server) start(w http.ResponseWriter, r *http.Request) {
	say, bad := "", false
	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var m struct {
			Do, Part string
			On       bool
			Camera   string
			Weather  *startWeather
			Name     string // of a lineup
			Device   string // that asks
		}
		if json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&m) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		var err error
		switch m.Do {
		case "undo":
			err = s.undo(m.Device)
			say = "Rückgängig gemacht."
		case "save":
			before := s.snapshot(false)
			// What is not known right now stays as it was saved before.
			err = s.desk.change(func(v *settings) error {
				next := v.Start
				if m.Camera != "" {
					next.Camera = m.Camera
				}
				if m.Weather != nil {
					next.Weather = m.Weather
				}
				if err := next.check(); err != nil {
					return err
				}
				if m.Name != "" {
					if err := next.room(lineupName(m.Name)); err != nil {
						return err
					}
				}
				v.Start = next
				return nil
			})
			if err == nil && m.Name != "" {
				err = s.keep(m.Name, m.Device)
			}
			if err == nil {
				s.note(before)
			}
			say = "Gemerkt."
		case "drop":
			before := s.snapshot(false)
			if err = s.forget(m.Name); err == nil {
				s.note(before)
			}
			say = "Gelöscht."
		case "set":
			err = s.desk.change(func(v *settings) error {
				switch m.Part {
				case "auto":
					v.Start.Auto = m.On
				case "camera":
					v.Start.NoCamera = !m.On
				case "weather":
					v.Start.NoWeather = !m.On
				case "monitors":
					v.Start.NoMonitors = !m.On
				case "windows":
					v.Start.NoWindows = !m.On
				case "pages":
					v.Start.NoPages = !m.On
				default:
					return errors.New("Unbekannte Einstellung.")
				}
				return nil
			})
		case "go":
			if m.Name != "" {
				before := s.snapshot(true)
				if err = s.take(m.Name); err == nil {
					s.note(before)
				}
			}
			if err == nil {
				say, err = s.goStart(s.goLineup(m.Device))
			}
		default:
			err = errors.New("Unbekannte Einstellung.")
		}
		if err != nil {
			log.Printf("Cockpit-Start %q: %v", m.Do, err)
			say, bad = err.Error(), true
		} else if m.Do != "go" && m.Do != "undo" {
			s.hub.begin(s.desk.get().Start.plan(), false)
		}
	}
	set := s.desk.get()
	c := set.Start
	state, name := s.monitorState()
	type entry struct {
		Name, Camera, Look string
		HasLook            bool // its text may be in another language
		Weather            *startWeather
		Windows            int
		Devices            []device
	}
	lineups := []entry{}
	s.mu.Lock()
	undo := s.before != nil
	s.mu.Unlock()
	for _, l := range c.Lineups {
		lineups = append(lineups, entry{l.Name, l.Camera, l.text(s.lang()), len(l.Look) > 0, l.Weather, len(l.Windows), l.Devices})
	}
	var now struct{ Text string } // with or without frames, the camera is the same
	json.Unmarshal(s.look(), &now)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]any{
		"Look": now.Text, "Camera": c.Camera, "Weather": c.Weather, "Auto": c.Auto, "Windows": len(set.Windows), "Monitors": state, "Setup": name, "Running": simRunning(),
		"Undo": undo, "Lineups": lineups, "Active": c.Active, "Devices": s.hub.open(),
		"On": map[string]bool{"camera": !c.NoCamera, "weather": !c.NoWeather, "monitors": !c.NoMonitors, "windows": !c.NoWindows, "pages": !c.NoPages}, "Say": say, "Bad": bad,
	})
}

// goStart sets everything. With seen, Cockpitfenster has already moved the camera, and a second command would make it jump.
func (s *server) goStart(seen bool) (string, error) {
	set := s.desk.get()
	if !set.Start.NoWindows {
		key, _ := s.secrets()
		s.desk.openAll(s.base(), key)
	}
	state, _ := s.monitorState()
	if state == "missing" && !set.Start.NoMonitors && !simRunning() {
		s.monitorsMu.Lock()
		_, err := s.setUp()
		s.monitorsMu.Unlock()
		if err != nil {
			return "", err
		}
	}
	set.Start.NoCamera = set.Start.NoCamera || seen
	s.hub.begin(set.Start.plan(), true)
	return "", nil
}

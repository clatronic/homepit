package main

// The preview of the views on the pilot's own monitors, for planning without the simulator.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

type preview struct {
	view string    // "" while there is none
	seen time.Time // the last sign of life of its windows
}

var (
	previewView = regexp.MustCompile(`^(free|glass|cockpit)(mid)?$`)
	notInName   = regexp.MustCompile(`[^A-Za-z0-9]+`)
	errPreview  = errors.New("Der Simulator läuft schon. Dort siehst du das echte Bild.")
)

// previewing returns the view that is being shown. A preview whose windows were all closed has ended.
func (s *server) previewing() string {
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	if s.preview.view != "" && time.Since(s.preview.seen) > 20*time.Second {
		s.preview.view = ""
	}
	return s.preview.view
}

func (s *server) setPreview(view string) {
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	s.preview = preview{view, time.Now()}
}

// spots returns the monitors of the setup that are plugged in: which part of the view each display shows.
func (c setup) spots(all []display) map[string]string {
	left, right := c.used()
	farLeft, farRight := c.far()
	out := map[string]string{}
	for _, v := range []struct {
		place string
		used  bool
		on    string
	}{{"Middle", true, c.Middle.On}, {"Left", left, c.Left.On}, {"Right", right, c.Right.On}, {"FarLeft", farLeft, c.FarLeft.On}, {"FarRight", farRight, c.FarRight.On}} {
		if v.used && slices.ContainsFunc(all, func(d display) bool { return d.Name == v.on }) {
			out[v.on] = v.place
		}
	}
	return out
}

// browserPlaces converts the monitors' corners to the units in which the browser counts: it divides each monitor by its
// scaling and puts them side by side again, beginning with the main one.
func browserPlaces(all []display) [][2]float64 {
	out := make([][2]float64, len(all))
	scale := func(d display) float64 { return max(d.Scale, 1) }
	var todo []int
	done := make([]bool, len(all))
	for i, d := range all {
		out[i] = [2]float64{float64(d.X) / scale(d), float64(d.Y) / scale(d)}
		if d.Main {
			todo, done[i] = append(todo, i), true
		}
	}
	for len(todo) > 0 {
		p := todo[0]
		todo = todo[1:]
		a, k := all[p], scale(all[p])
		for i, b := range all {
			beside := b.Y < a.Y+a.H && b.Y+b.H > a.Y
			above := b.X < a.X+a.W && b.X+b.W > a.X
			x, y := out[p][0]+float64(b.X-a.X)/k, out[p][1]+float64(b.Y-a.Y)/k
			switch {
			case done[i]:
				continue
			case beside && b.X == a.X+a.W, above && b.Y == a.Y+a.H:
			case beside && b.X+b.W == a.X:
				x = out[p][0] - float64(b.W)/scale(b)
			case above && b.Y+b.H == a.Y:
				y = out[p][1] - float64(b.H)/scale(b)
			default:
				continue
			}
			out[i], done[i] = [2]float64{x, y}, true
			todo = append(todo, i)
		}
	}
	return out
}

func (d *desk) previewProfile(name string) string {
	return filepath.Join(filepath.Dir(d.profile(0)), "vorschau"+notInName.ReplaceAllString(name, "-"))
}

// showPreview opens a window on each monitor of the current setup that has none yet.
func (s *server) showPreview(view string) error {
	if !previewView.MatchString(view) {
		return errors.New("Diese Sicht gibt es nicht.")
	}
	if simRunning() {
		return errPreview
	}
	all, c := displays(), s.desk.get().Monitors.current()
	spots := c.spots(all)
	left, right := c.used()
	farLeft, farRight := c.far()
	need := 1
	for _, v := range []bool{left, right, farLeft, farRight} {
		if v {
			need++
		}
	}
	if len(spots) < need {
		return errors.New("Wähle zuerst für jeden Monitor aus, welcher am PC das ist.")
	}
	browser := s.desk.browser
	if browser == "" {
		browser = findBrowser()
	}
	if browser == "" {
		return errors.New("Weder Edge noch Chrome gefunden.")
	}
	key, _ := s.secrets()
	places := browserPlaces(all)
	for i, d := range all {
		profile := s.desk.previewProfile(d.Name)
		if spots[d.Name] == "" || profileInUse(profile) {
			continue
		}
		if err := os.MkdirAll(profile, 0o755); err != nil {
			return err
		}
		// Well inside its monitor, from there it goes to full screen.
		w, h := float64(d.W)/max(d.Scale, 1), float64(d.H)/max(d.Scale, 1)
		args := browserArgs(&window{X: int(places[i][0] + w/4), Y: int(places[i][1] + h/4), W: int(w / 2), H: int(h / 2), Full: true}, profile, s.base(), key)
		args[0] = fmt.Sprintf("--app=%s/_app/preview.html?k=%s&on=%s", s.base(), key, url.QueryEscape(d.Name))
		cmd := exec.Command(browser, args...)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("Der Browser startet nicht: %w", err)
		}
		go cmd.Wait()
	}
	s.setPreview(view)
	return nil
}

// followSetup keeps a running preview in step with a changed setup.
func (s *server) followSetup() {
	if view := s.previewing(); view != "" {
		if err := s.showPreview(view); err != nil {
			log.Printf("Vorschau: %v", err)
			s.setPreview("")
		}
	}
}

// previewState tells the window on one monitor what it shows. Without a place it closes.
func (s *server) previewState(w http.ResponseWriter, r *http.Request) {
	var out struct {
		Place, View  string
		Turn, Height float64
	}
	view := s.previewing()
	if view != "" && simRunning() {
		s.setPreview("")
		view = ""
	}
	if view != "" {
		all, c := displays(), s.desk.get().Monitors.current()
		if out.Place = c.spots(all)[r.URL.Query().Get("on")]; out.Place != "" {
			p := c.plan(all)
			out.View, out.Height = view, p.Height
			out.Turn = map[string]float64{"Left": -p.Left.Angle, "Right": p.Right.Angle, "FarLeft": -p.FarLeft.Angle, "FarRight": p.FarRight.Angle}[out.Place]
			s.previewMu.Lock()
			s.preview.seen = time.Now()
			s.previewMu.Unlock()
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(out)
}

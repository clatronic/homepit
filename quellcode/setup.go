package main

// What the settings page on the PC can change, and what the windows on the PC report.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type row struct {
	ID        int
	Label     string
	Bar, Full bool
	Open      bool
}

// viewRows are the views to choose from, in the language of the pilot.
func (s *server) viewRows() []struct{ ID, Label string } {
	out := slices.Clone(views)
	for i := range out {
		out[i].Label = viewLabelIn(s.lang(), out[i].ID)
	}
	return out
}

func (s *server) rows() []row {
	var out []row
	l := s.lang()
	for _, w := range s.desk.get().Windows {
		out = append(out, row{w.ID, viewLabelIn(l, w.View), !strings.HasSuffix(w.View, "-pur"), w.Full, time.Since(w.seen) < 70*time.Second})
	}
	return out
}

// window takes the place and the view of a window on this PC. The page asks this every few seconds.
func (s *server) window(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !isLoopback(r) || !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var m struct {
		ID         int
		Gone       bool
		View       string
		Changed    bool
		X, Y, W, H int
		Full       bool
	}
	if json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&m) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if m.Gone {
		s.desk.gone(m.ID)
		return
	}
	known, placed := s.desk.seen(m.ID)
	if !known {
		http.Error(w, "removed", http.StatusGone) // the page closes itself
		return
	}
	if !m.Changed {
		if !placed {
			w.WriteHeader(http.StatusAccepted) // asks the page for its place
		}
		return
	}
	limit := func(v int) bool { return v > -100000 && v < 100000 }
	if viewLabel(m.View) == "" || !limit(m.X) || !limit(m.Y) || !limit(m.W) || !limit(m.H) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	err := s.desk.edit(m.ID, func(o *window) {
		o.View, o.X, o.Y, o.Full = m.View, m.X, m.Y, m.Full
		if m.W > 0 && m.H > 0 {
			o.W, o.H = m.W, m.H
		}
	})
	if err != nil {
		log.Printf("Fenster merken: %v", err)
		http.Error(w, "not saved", http.StatusInternalServerError) // the page tries again
	}
}

func (s *server) writeSecret(name, value string) error {
	return saveError(writeFile(filepath.Join(s.dir, name), []byte(value)))
}

// do carries out one change from the settings page and answers with a sentence for the pilot.
// onlyHere is what another device may not do, although it knows the PIN: shut others out, or have files changed in any folder.
var onlyHere = map[string]bool{"pin": true, "signout": true, "folder": true}

func (s *server) do(w http.ResponseWriter, r *http.Request, here bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	on := r.FormValue("on") == "1"
	id, _ := strconv.Atoi(r.FormValue("id"))
	key, _ := s.secrets()
	done := "Gespeichert."
	var err error
	if !here && onlyHere[r.FormValue("do")] {
		http.Error(w, "Das geht nur am PC.", http.StatusForbidden)
		return
	}
	switch r.FormValue("do") {
	case "autostart":
		err = setAutostart(on)
	case "desktop":
		err = setDesktop(on)
	case "windows":
		err = s.desk.change(func(c *settings) error { c.Manual = !on; return nil })
	case "frames":
		if err = s.desk.change(func(c *settings) error { c.NoFrames = !on; return nil }); err == nil && on {
			err = startFrames()
		}
	case "bare":
		if err = s.desk.change(func(c *settings) error { c.NoSeat = !on; return nil }); err != nil {
			break
		}
		s.mu.Lock()
		pkgs := s.pkgs
		s.mu.Unlock()
		s.use(pkgs)
		s.mu.Lock()
		seat := s.seat
		s.mu.Unlock()
		if done = seat + "."; strings.HasPrefix(seat, seatFailed) {
			err = errors.New(done)
		} else if seat == "Eingerichtet" {
			done += " Du kannst den Simulator starten."
		}
	case "updates":
		if err = s.desk.change(func(c *settings) error { c.NoUpdates = !on; return nil }); err == nil && on {
			go s.checkUpdate()
		}
	case "update":
		done, err = "HomePit wird aktualisiert und startet gleich neu.", s.installUpdate()
	case "back": // a window that was removed
		done, err = "Das Fenster steht wieder in der Liste.", s.desk.back()
	case "lang":
		if err = setLanguage(s.dir, r.FormValue("value")); err == nil {
			s.hub.publish(langTopic, s.lang())
		}
	case "callouts":
		err = s.desk.change(func(c *settings) error { c.Silent = !on; return nil })
	case "headset":
		err = s.desk.change(func(c *settings) error { c.Headset = on; return nil })
	case "hear":
		s.speak("v-one")
		s.speak("rotate")
		done = "Du solltest jetzt „V one“ und „Rotate“ hören."
	case "wingman":
		done, err = s.assistant.connectWingman()
	case "add":
		view := r.FormValue("view")
		if viewLabel(view) == "" {
			err = errors.New("Diese Ansicht gibt es nicht.")
			break
		}
		if id, err = s.desk.add(view + "-pur"); err == nil {
			if err = s.desk.open(id, s.base(), key); err != nil {
				s.desk.remove(id)
			}
			done = "Das Fenster geht auf. Zieh es dorthin, wo es liegen soll."
		}
	case "open":
		err = s.desk.open(id, s.base(), key)
		done = "Das Fenster geht auf."
	case "remove":
		err = s.desk.remove(id)
		done = "Entfernt."
	case "bar", "full":
		err = s.desk.edit(id, func(o *window) {
			if r.FormValue("do") == "full" {
				o.Full = on
			} else if o.View = strings.TrimSuffix(o.View, "-pur"); !on {
				o.View += "-pur"
			}
		})
		for _, o := range s.rows() {
			if err == nil && o.ID == id && o.Open {
				go s.desk.reopen(id, s.base(), key)
				done = "Gespeichert. Das Fenster geht neu auf."
			}
		}
	case "pin":
		pin := strings.ReplaceAll(r.FormValue("pin"), " ", "")
		if !regexp.MustCompile(`^\d{6}$`).MatchString(pin) {
			err = errors.New("Die PIN braucht genau sechs Ziffern.")
			break
		}
		if err = s.writeSecret("pin.txt", pin); err == nil {
			s.mu.Lock()
			s.pin = pin
			s.mu.Unlock()
			done = "Neue PIN gespeichert. Angemeldete Geräte bleiben angemeldet."
		}
	case "signout":
		if key, err = newKey(); err != nil {
			break
		}
		if err = s.writeSecret("key.txt", key); err != nil {
			break
		}
		s.mu.Lock()
		s.key = key
		s.mu.Unlock()
		http.SetCookie(w, accessCookie(key)) // this PC stays signed in
		time.AfterFunc(500*time.Millisecond, func() {
			s.hub.drop()
			if s.coach != nil {
				s.coach.drop()
			}
		})
		for _, o := range s.rows() {
			if o.Open {
				go s.desk.reopen(o.ID, s.base(), key)
			}
		}
		done = "Alle Geräte sind abgemeldet. Sie brauchen beim nächsten Öffnen wieder die PIN."
	case "folder":
		var folder string
		if folder, err = folderOf(r.FormValue("folder")); err != nil {
			break
		}
		if err = s.desk.change(func(c *settings) error { c.Folder = folder; return nil }); err != nil {
			break
		}
		pkgs := findPackages()
		if folder != "" {
			pkgs = []string{folder}
		}
		s.use(pkgs)
	default:
		err = errors.New("Unbekannte Einstellung.")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err != nil {
		log.Printf("Einstellung %q: %v", r.FormValue("do"), err)
		w.WriteHeader(http.StatusBadRequest)
		if errors.Is(err, os.ErrPermission) {
			err = fmt.Errorf("Windows erlaubt das nicht: %w", err)
		}
		done = err.Error()
	}
	io.WriteString(w, done)
}

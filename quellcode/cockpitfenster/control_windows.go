package main

// The page with the sliders. Only this PC can reach it, and only with the secret in its address.

import (
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"io"
	"net"
	"net/http"

	"golang.org/x/sys/windows"

	"cockpitfenster/cockpit"
)

//go:embed page.html
var page []byte

type state struct {
	options
	Visible  bool
	Aligning bool // see align.go
	Rain     bool
	Sim      flight
	Height   float64
	Most     cockpit.Adjust
	Page     int
	Features []feature
	Plane    string
	Notes    map[string]string // how a feature is doing, by its key
	Missing  bool              // other monitors than those that were set up
	Shape    string            // changes with the monitors, then the page needs new pictures
	Pictures []string          `json:",omitempty"` // see previews
	Places   []string          // that have a monitor
	Cabin    bool              // there are cameras at the passengers' windows
	Track    trackState        // instead of the one in options, see track_windows.go
	Nose     bool              // the view outside stands in front of the nose, because flyPad Remote has none on the seat
}

// A wish changes what it names.
type wish struct {
	Choice   map[string]int
	Level    map[string]float64
	Own      map[string]own  // for single monitors
	Press    string          // the button of a feature
	Track    json.RawMessage // what changes in Headtracking, see track.go
	Outside  *bool
	Lang     string // see sprache.go
	Cabin    string // the window to look out of, see cabinCameras
	Pictures bool   // the page needs those of the views
	All      *cockpit.Adjust
	Each     map[string]cockpit.Adjust
	Of       string // the aircraft that All and Each were set for, empty if the page does not say
}

// control starts the page. run does something in the thread of the windows and returns the state after it.
func control(run func(wish) state, setup setupper) (address string, err error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	host, key := l.Addr().String(), rand.Text()
	mux := http.NewServeMux()
	for name, page := range map[string][]byte{"{$}": page, "aufbau": setupPage, "beamer": beamerPage, "planer": plannerPage} {
		mux.HandleFunc("GET /"+key+"/"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Write(inWords(page, language(setup.fly.dir, windowsLanguage())))
		})
	}
	mux.HandleFunc("/"+key+"/monitore", setup.serve(host))
	mux.HandleFunc("GET /"+key+"/kopfkamera", serveHeadCamera)
	mux.HandleFunc("/"+key+"/look", setup.serveLook(host))
	mux.HandleFunc("GET /"+key+"/bereit", setup.serveReady)
	mux.HandleFunc("GET /"+key+"/kopf", func(w http.ResponseWriter, r *http.Request) { // several times a second
		head, view := tracker.turned()
		answer(w, struct{ Head, View float64 }{head, view})
	})
	mux.HandleFunc("/"+key+"/state", func(w http.ResponseWriter, r *http.Request) {
		var v wish
		if r.Method == http.MethodPost {
			if r.Header.Get("Origin") != "http://"+host || json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&v) != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(run(v))
	})
	go http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	return "http://" + host + "/" + key + "/", nil
}

// windowsLanguage is the one that Windows shows its own menus in, such as de-DE.
func windowsLanguage() string {
	if l, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil && len(l) > 0 {
		return l[0]
	}
	return ""
}

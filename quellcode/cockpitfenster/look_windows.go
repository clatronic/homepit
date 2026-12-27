package main

// The two addresses for flyPad Remote, see look.go.

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
)

func answer(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func (u setupper) serveLook(host string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var a appearance
		if r.Method == http.MethodPost {
			if r.Header.Get("Origin") != "http://"+host || json.NewDecoder(io.LimitReader(r.Body, 32768)).Decode(&a) != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			u.ask(func(o *overlay) { o.wear(a) })
		}
		u.ask(func(o *overlay) { a = o.opt.appearance(o.sim, language(o.dir, windowsLanguage())) })
		answer(w, a)
	}
}

// wear brings an appearance back. The simulator gets at most one command for its camera.
func (o *overlay) wear(a appearance) {
	o.opt.take(a)
	v := wish{Choice: a.Choice, Own: map[string]own{}}
	cabin := slices.Contains(cabinCameras, o.sim.Camera)
	switch {
	case !o.sim.Sim || a.Outside == nil && a.Cabin == "":
	case a.Cabin != "":
		if v.Cabin = a.Cabin; a.Cabin == o.sim.Camera {
			v.Cabin = ""
		}
	case *a.Outside != o.sim.Outside, !*a.Outside && (cabin || !o.sim.Usual):
		v.Outside = a.Outside
	}
	o.wish(v)
	o.look(false)
}

func (u setupper) serveReady(w http.ResponseWriter, r *http.Request) {
	var d *desk
	var missing bool
	u.ask(func(o *overlay) { d, missing = o.opt.copy().Desk, o.missing })
	var f flyState
	var err error
	var plain desk
	if d != nil {
		if plain, _ = d.smaller(); !missing {
			f, err = u.fly.monitors(nil)
		}
	}
	state, text := ready(d != nil, missing, f, err, plain)
	l := language(u.fly.dir, windowsLanguage())
	answer(w, map[string]string{"Monitors": state, "Say": sayAll(l, text)})
}

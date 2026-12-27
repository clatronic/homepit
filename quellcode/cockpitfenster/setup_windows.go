package main

// The assistant that sets up the monitors: what the page asks for and what it gets.

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
)

//go:embed setup.html
var setupPage []byte

//go:embed beamer.html
var beamerPage []byte

//go:embed planer.html
var plannerPage []byte

type setupState struct {
	Displays []display
	Desk     desk
	Plan     plan
	Saved    bool // the pilot has set it up
	Missing  bool // but with other monitors
	Fly      string
	Done     bool
	Error    string
	Undo     bool // something is there to take back
	Say      string
	Swap     bool // left and right can change places
	Clipped  bool // flyPad Remote cannot turn a window that far
}

type setupper struct {
	fly flypad
	run func(func(*overlay)) // in the thread of the windows
}

func (u setupper) ask(f func(*overlay)) {
	done := make(chan bool)
	u.run(func(o *overlay) { f(o); close(done) })
	<-done
}

func (u setupper) serve(host string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Do   string
			Desk desk
		}
		if r.Method == http.MethodPost {
			if r.Header.Get("Origin") != "http://"+host || json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&v) != nil {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
		}
		var s setupState
		var old *desk // the desk to keep when swapping its sides fails
		u.ask(func(o *overlay) {
			s.Displays = o.displays()
			names, _ := chosen(o.dir)
			s.Saved, s.Desk = o.opt.Desk != nil, suggest(s.Displays, names, o.opt.Desk)
			s.Missing = s.Saved && !o.opt.Desk.fits(s.Displays)
			if s.Swap = s.Saved && (o.opt.Desk.Left.Name != "" || o.opt.Desk.Right.Name != ""); v.Do == "swap" && s.Swap {
				old = o.opt.Desk
				v.Do, v.Desk = "save", old.swapped()
			}
			switch {
			case v.Do == "numbers":
				o.numbers()
			case v.Do == "test" && v.Desk.check() == nil:
				o.testPicture(v.Desk)
			case v.Do == "test" || v.Do == "untest":
				o.clearNumbers()
			}
		})
		var err error
		var f flyState
		switch v.Do {
		case "plan", "save", "test":
			s.Desk = v.Desk
			if err = v.Desk.check(); err != nil {
				break
			}
			if v.Do == "save" {
				small, _ := v.Desk.smaller() // check has asked for it, too
				if f, err = u.fly.setUp(small); err == nil || err == errNoFlypad && old == nil {
					d := v.Desk
					u.ask(func(o *overlay) { o.opt.Desk, o.opt.Swap, o.shown = &d, false, nil; o.arrange(); o.cover(); o.follow() })
					s.Saved, s.Missing = true, false
				} else if old != nil {
					s.Desk = *old
				}
			}
		}
		if s.Desk.check() == nil {
			s.Plan = s.Desk.plan()
		}
		if v.Do == "undo" {
			f, err = u.fly.takeBack()
			s.Say = f.Say
		}
		if v.Do != "plan" && v.Do != "test" && err == nil {
			if v.Do != "save" {
				f, err = u.fly.monitors(nil)
			}
			if err == nil {
				s.Fly, s.Done = f.step(s.Desk)
				s.Undo = f.Done || f.Pending
				s.Clipped = v.Do == "save" && (s.Plan.SetRight-f.Plan.Right.Angle > .3 || s.Plan.SetLeft-f.Plan.Left.Angle > .3)
			}
		}
		if err != nil {
			s.Error = err.Error()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(s)
	}
}

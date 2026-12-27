package main

// Which aircraft the pilot flies, and its frames. They are made on this PC from the model that is installed here, nothing of an
// aircraft comes with the program. flyPad Remote looks after the view of FlyByWire's A320, this program after all others.

import (
	"errors"
	"io"
	"log"
	"strings"
	"sync"
	"time"

	"cockpitfenster/cockpit"
	"cockpitfenster/effekte"
	"cockpitfenster/flugzeug"
	"cockpitfenster/simconnect"
)

// A craft is the loaded aircraft.
type craft struct {
	Folder, Name string // empty as long as none is known
	A320         bool   // FlyByWire's
	Busy         bool   // its frames are being made
	Plane        *cockpit.Plane
	Like         bool  // its windows lie like those of the A320
	Err          error // why there are no frames
	Place        int   // of the camera outside among the instrument views, -1 without one
	Restart      bool  // the simulator does not know that camera yet
	cameras      string
	seat         string // whose settings of the view are used, liveries share them
}

// other tells whether something else than FlyByWire's A320 is flown.
func (c craft) other() bool { return c.Folder != "" && !c.A320 }

func (c craft) outside() bool { return c.Place >= 0 && !c.Restart }

// says tells the pilot how things stand.
func (c craft) says() string {
	switch {
	case c.Busy:
		return c.Name + ": Die Rahmen entstehen gerade aus dem 3D-Modell. Beim ersten Mal dauert das bis zu einer Minute."
	case c.Folder == "" && c.Plane == nil:
		return "Die Rahmen kommen von dem Flugzeug, das du gerade fliegst."
	case c.Folder == "":
		return c.Name + ": Seine Rahmen sind bereit. Lädst du ein anderes Flugzeug, wechseln sie."
	}
	s := c.Name + ": "
	switch {
	case errors.Is(c.Err, flugzeug.ErrLocked):
		s += "Das 3D-Modell ist verschlüsselt, deshalb siehst du neutrale Rahmen."
	case errors.Is(c.Err, flugzeug.ErrNoView):
		s += "Dieses Flugzeug hat kein Cockpit, deshalb siehst du neutrale Rahmen."
	case c.Err != nil:
		s += "Die Rahmen ließen sich nicht erzeugen, deshalb siehst du neutrale."
	case !c.Like:
		s += "Die Rahmen kommen aus dem 3D-Modell, gesehen vom Platz des Piloten."
	default:
		s += "Die Rahmen kommen aus dem 3D-Modell."
	}
	switch {
	case c.A320: // flyPad Remote has its camera
	case c.Restart:
		s += " Den Blick nach draußen gibt es, sobald du den Simulator neu gestartet hast."
	case c.Place < 0 && !errors.Is(c.Err, flugzeug.ErrLocked):
		s += " Für den Blick nach draußen braucht es noch eine Kamera. Dafür legt der Knopf ein kleines Paket in den Community-Ordner."
	}
	return s
}

// button is empty when there is nothing to set up.
func (c craft) button() string {
	if !c.other() || c.Busy || c.Place >= 0 || errors.Is(c.Err, flugzeug.ErrLocked) || errors.Is(c.Err, flugzeug.ErrGone) {
		return ""
	}
	return "Blick nach draußen für dieses Flugzeug einrichten"
}

// moreVars are those that the effects need and every aircraft has.
var moreVars = [][2]string{{"WINDSHIELD DEICE SWITCH", "Bool"}, {"TOTAL AIR TEMPERATURE", "celsius"}, {"STRUCTURAL ICE PCT", "percent over 100"},
	{"AMBIENT IN CLOUD", "Bool"}, {"AMBIENT VISIBILITY", "meters"}, {"SIM ON GROUND", "Bool"}, {"G FORCE", "GForce"},
	{"PLANE TOUCHDOWN NORMAL VELOCITY", "feet per second"}, {strobe, "Bool"}}

const strobe = "LIGHT STROBE"

// effects are what the simulator says about the glass, the air and the lights. Those inside the cockpit are the A32NX's.
func (s *spotter) effects() effekte.Sim {
	if s.link == nil || s.state.More == ([12]float64{}) {
		return effekte.Sim{}
	}
	v := map[string]float64{}
	for i, one := range moreVars {
		v[one[0]] = s.state.More[i]
	}
	v["L:LIGHTING_STROBE_0"] = 2 - 2*min(v[strobe], 1) // the A32NX's switch: 0 on, 2 off
	return effekte.Read(true, v, rainOf([2]float64{s.state.Water, s.state.WaterBy}))
}

func (s *spotter) latest() effekte.Sim {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.effects()
}

// A spotter watches which aircraft is loaded.
type spotter struct {
	roots []string // of the simulator's packages, Community first
	cache string
	dial  func() (io.ReadWriteCloser, error)
	bake  func(folder, title string, d cockpit.Desk) error // makes the frames and leaves them in the cache
	news  func(craft, flight)                              // each time something changes
	calm  time.Duration                                    // title and folder do not arrive together

	mu     sync.Mutex
	link   *simconnect.Link
	state  simconnect.State
	now    craft
	desk   cockpit.Desk
	fresh  map[string]bool // cameras that the running simulator has not read
	hangar *flugzeug.Hangar
	wake   chan bool
}

func newSpotter(s *spotter) *spotter {
	s.now, s.desk, s.fresh, s.wake = craft{Place: -1}, cockpit.Usual, map[string]bool{}, make(chan bool, 1)
	return s
}

func (s *spotter) run() {
	go s.follow()
	simconnect.Keep(s.dial, "Cockpitfenster", moreVars, func(l *simconnect.Link, n simconnect.State) {
		s.mu.Lock()
		if s.link != l {
			log.Printf("Simulator: verbunden %v", l != nil)
		}
		if s.link = l; l == nil { // it reads the cameras when it starts
			clear(s.fresh)
			s.hangar = nil
		}
		was := s.state
		if n.Folder == "" { // in the menu, the last one stays
			n.Folder, n.Title = was.Folder, was.Title
		}
		s.state = n
		s.mu.Unlock()
		if n.Folder != was.Folder || n.Title != was.Title || l == nil {
			s.again()
		}
		s.tell()
	})
}

func (s *spotter) again() {
	select {
	case s.wake <- true:
	default:
	}
}

// monitors have changed.
func (s *spotter) monitors(d cockpit.Desk) {
	s.mu.Lock()
	same := s.desk == d
	s.desk = d
	s.mu.Unlock()
	if !same {
		s.again()
	}
}

func (s *spotter) tell() {
	s.mu.Lock()
	c, f := s.now, s.flight()
	s.mu.Unlock()
	s.news(c, f)
}

// flight is what the simulator says. Once it has ended the frames go, too.
func (s *spotter) flight() flight {
	f := flight{Linked: true, Sim: s.link != nil && s.state.Camera != 0}
	if !f.Sim {
		return f
	}
	f.Outside = s.now.outside() && s.now.Folder == s.state.Folder && s.state.Camera == 2 && s.state.View == 2 && s.state.Index == s.now.Place
	f.Speed, f.Water = s.state.Speed, [2]float64{s.state.Water, s.state.WaterBy}
	f.Rain = rainOf(f.Water)
	f.Fx = s.effects()
	f.Fx.G = 0 // it changes all the time, see latest
	return f
}

// packages looks through them once per start of the simulator. It reads the disk, so never with the lock.
func (s *spotter) packages() *flugzeug.Hangar {
	s.mu.Lock()
	h := s.hangar
	s.mu.Unlock()
	if h == nil {
		h = flugzeug.Open(s.roots)
		s.mu.Lock()
		s.hangar = h
		s.mu.Unlock()
	}
	return h
}

func (s *spotter) follow() {
	type wanted struct {
		folder, title string
		desk          cockpit.Desk
	}
	get := func() wanted {
		s.mu.Lock()
		defer s.mu.Unlock()
		return wanted{s.state.Folder, s.state.Title, s.desk}
	}
	select { // nothing is loaded yet: make those of the A32NX, so that they are there for its first flight
	case <-s.wake:
		s.again()
	case <-time.After(3 * s.calm):
		s.prepare()
	}
	var last wanted
	for range s.wake {
		w := get()
		for { // until it stays the same
			time.Sleep(s.calm)
			n := get()
			if n == w {
				break
			}
			w = n
		}
		if w.folder == "" {
			continue
		}
		s.mu.Lock()
		known := s.now.Folder != "" && w == last && !s.now.Busy && s.now.Err == nil
		if known { // but the simulator may have started anew and have read the camera
			s.now.Restart = s.fresh[s.now.cameras]
		}
		s.mu.Unlock()
		if known {
			s.tell()
			continue
		}
		last = w
		s.load(w.folder, w.title, w.desk, func() bool { return get() == w })
	}
}

func (s *spotter) load(folder, title string, d cockpit.Desk, still func() bool) {
	a, err := s.packages().Find(folder, title)
	if err != nil {
		log.Printf("%s: %v", folder, err)
		s.set(craft{Folder: folder, Name: or(title, folder), A320: flugzeug.IsA32NX(folder), Plane: cockpit.Plain, Err: err, Place: -1, seat: strings.ToLower(folder)})
		return
	}
	c := craft{Folder: folder, Name: a.Name, Place: -1, cameras: a.CameraFolder(), seat: a.Base, A320: flugzeug.IsA32NX(a.Base)}
	if len(s.roots) > 0 && !c.A320 {
		if n, ok := a.Place(s.roots[0]); ok {
			c.Place = n
		}
	}
	s.frames(a, c, title, d, still)
}

// prepare makes the frames of the A32NX if it is installed, without waiting for the simulator.
func (s *spotter) prepare() {
	h := s.packages()
	for _, f := range h.Folders() {
		a, err := h.Find(f, "")
		if err != nil || a.Livery || !flugzeug.IsA32NX(f) {
			continue
		}
		s.mu.Lock()
		d := s.desk
		s.mu.Unlock()
		s.frames(a, craft{Name: a.Name, Place: -1, seat: a.Base}, "", d, func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.state.Folder == ""
		})
		return
	}
}

// frames completes c with those of a, from the cache or new ones.
func (s *spotter) frames(a *flugzeug.Aircraft, c craft, title string, d cockpit.Desk, still func() bool) {
	p, like, err := a.Kept(s.cache, d)
	if err != nil {
		c.Busy = true
		s.set(c)
		began := time.Now()
		if err = s.bake(a.Folder, title, d); err == nil {
			p, like, err = a.Kept(s.cache, d)
		}
		log.Printf("%s: Rahmen nach %.0f s, %v", a.Name, time.Since(began).Seconds(), err)
		c.Busy = false
	}
	if !still() { // another one by now
		return
	}
	if c.Plane, c.Like, c.Err = p, like, err; err != nil {
		c.Plane = cockpit.Plain
	}
	s.set(c)
}

func or(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

func (s *spotter) set(c craft) {
	s.mu.Lock()
	c.Restart = s.fresh[c.cameras]
	s.now = c
	s.mu.Unlock()
	s.tell()
}

func (s *spotter) other() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now.other()
}

// view has the simulator show the view outside, or the pilot's.
func (s *spotter) view(outside bool) {
	s.mu.Lock()
	l, c := s.link, s.now
	s.mu.Unlock()
	switch {
	case l == nil:
	case !outside:
		l.Show(1, 0)
	case c.outside():
		l.Show(2, c.Place)
	}
}

// setUp puts the camera for the loaded aircraft into the simulator's Community folder, only when the pilot asks for it.
func (s *spotter) setUp(height float64) error {
	s.mu.Lock()
	c, st := s.now, s.state
	roots := s.roots
	s.mu.Unlock()
	if c.button() == "" {
		return nil
	}
	if len(roots) == 0 {
		return errors.New("kein Community-Ordner gefunden")
	}
	h := flugzeug.Open(roots)
	a, err := h.Find(st.Folder, st.Title)
	if err != nil {
		return err
	}
	list := []*flugzeug.Aircraft{a}
	for _, f := range flugzeug.WithOutside(roots[0]) { // those that have one already keep it
		if b, err := h.Find(f, ""); err == nil {
			list = append(list, b)
		}
	}
	if _, err = flugzeug.Outside(roots[0], list, height/140); err != nil {
		return err
	}
	n, ok := a.Place(roots[0])
	if !ok {
		return errors.New("kein freier Blick nach draußen gefunden")
	}
	s.mu.Lock()
	s.fresh[c.cameras] = s.link != nil
	if s.now.Folder == c.Folder {
		s.now.Place, s.now.Restart = n, s.fresh[c.cameras]
	}
	s.mu.Unlock()
	s.tell()
	return nil
}

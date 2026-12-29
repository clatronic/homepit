package main

// The simulator takes the head over its input for TrackIR. Its library is the one from opentrack, which reads the memory that
// is filled here. The simulator looks for it only when it starts.

import (
	_ "embed"
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"cockpitfenster/blick"
	"cockpitfenster/kopf"
)

//go:embed blick/trackir/LICENSE-opentrack.txt
var trackLicence []byte

var (
	winmm      = windows.NewLazySystemDLL("winmm.dll")
	fineTimer  = winmm.NewProc("timeBeginPeriod")
	roughTimer = winmm.NewProc("timeEndPeriod")
)

// memory is what freetrackclient/fttypes.h of opentrack describes.
type memory struct {
	id, width, height         uint32
	yaw, pitch, roll, x, y, z uint32
	raw                       [6]uint32
	points                    [8]uint32
	game                      uint32
	table                     [2]uint32
	game2                     uint32
}

func (m *memory) give(v blick.View) {
	yaw, pitch, roll, x, y, z := v.Freetrack()
	for i, p := range [6]*uint32{&m.yaw, &m.pitch, &m.roll, &m.x, &m.y, &m.z} {
		f := math.Float32bits([6]float32{yaw, pitch, roll, x, y, z}[i])
		atomic.StoreUint32(p, f)
		atomic.StoreUint32(&m.raw[i], f)
	}
	// The table is for games that want their data scrambled. The simulator is none of them.
	atomic.StoreUint32(&m.game2, atomic.LoadUint32(&m.game))
	atomic.AddUint32(&m.id, 1)
}

// empty says that there is no tracker.
func (m *memory) empty() {
	for _, p := range [6]*uint32{&m.yaw, &m.pitch, &m.roll, &m.x, &m.y, &m.z} {
		atomic.StoreUint32(p, 0)
	}
	atomic.AddUint32(&m.id, 1)
}

func shareMemory() (*memory, error) {
	name, _ := windows.UTF16PtrFromString("FT_SharedMem")
	h, err := windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READWRITE, 0, uint32(unsafe.Sizeof(memory{})), name)
	if h == 0 {
		return nil, err
	}
	p, err := windows.MapViewOfFile(h, windows.FILE_MAP_WRITE, 0, 0, unsafe.Sizeof(memory{}))
	if p == 0 {
		return nil, err
	}
	return *(**memory)(unsafe.Pointer(&p)), nil // stays until the program ends
}

const trackPlace = `Software\NaturalPoint\NATURALPOINT\NPClient Location`

// before keeps the entry of another tracker, so that it gets its place back when Headtracking is switched off.
const before = "vorher.txt"

func announceTrack(dir string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, trackPlace, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	was, _, err := k.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	now := filepath.ToSlash(dir) + "/"
	if was == now {
		return nil
	}
	if was != "" && exists(filepath.Join(was, "NPClient64.dll")) { // otherwise left behind by a program that is gone
		if err := os.WriteFile(filepath.Join(dir, before), []byte(was), 0o600); err != nil {
			return err
		}
	}
	return k.SetStringValue("Path", now)
}

// withdrawTrack puts another tracker back. Without one our own entry stays: the simulator then finds a tracker that is not
// there, and Headtracking works at once when it is switched on again.
func withdrawTrack(dir string) {
	name := filepath.Join(dir, before)
	was, err := os.ReadFile(name)
	if err != nil {
		return
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, trackPlace, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if now, _, _ := k.GetStringValue("Path"); now != filepath.ToSlash(dir)+"/" || k.SetStringValue("Path", string(was)) == nil {
		os.Remove(name)
	}
}

// forgetTrack is for the uninstaller: another tracker gets its place back, and nothing points to files that are gone.
func forgetTrack(dir string) {
	withdrawTrack(dir)
	if k, err := registry.OpenKey(registry.CURRENT_USER, trackPlace, registry.QUERY_VALUE|registry.SET_VALUE); err == nil {
		if now, _, _ := k.GetStringValue("Path"); now == filepath.ToSlash(dir)+"/" {
			k.DeleteValue("Path")
		}
		k.Close()
	}
	os.RemoveAll(dir)
}

// readyTrack looks whether the simulator can be given its library.
func readyTrack(dir string) error {
	os.Remove(filepath.Join(dir, "TrackIR.exe")) // 0.42 had it, the simulator does without it
	if !hasPlugin(dir, pluginSum) {
		return errNoPlugin
	}
	return os.WriteFile(filepath.Join(dir, "LICENSE-opentrack.txt"), trackLicence, 0o644)
}

var errNoPlugin = errors.New("die Datei von opentrack fehlt")

// fetch gets it, connect goes on by itself then.
func (t *tracking) fetch() {
	t.mu.Lock()
	dir, busy := t.dir, t.busy
	if dir != "" {
		t.busy, t.fault = true, ""
	}
	t.mu.Unlock()
	if busy || dir == "" {
		return
	}
	err := fetchPlugin(dir, pluginFrom, pluginSum)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.busy = false; err != nil {
		t.fault = err.Error()
		log.Printf("Headtracking: %v", err)
		return
	}
	t.need = false
	log.Print("Headtracking: Datei von opentrack geladen")
}

// A tracking runs from the first time that Headtracking is switched on until the program ends.
type tracking struct {
	mu    sync.Mutex
	set   track
	rests bool
	steer blick.Steer
	view  blick.View
	stop  func() // of what sees the head
	eye   int
	sees  func(time.Time) (found, face bool)
	note  func() string
	born  bool
	run   bool // the simulator can be reached
	late  bool // the simulator had started before
	sim   bool
	mem   *memory
	dir   string
	film  string
	need  bool // the library is missing
	busy  bool // it is being fetched
	fault string
}

var tracker tracking

// trackState is what the page shows.
type trackState struct {
	track
	Found, Face bool
	Plug        string // to the simulator: ok, late when it has started too early, off
	Note        string `json:",omitempty"` // why the webcam does not run
	Need, Busy  bool   // the library is not there yet, it is on its way
	Fault       string `json:",omitempty"` // why it did not come
}

// follow takes the settings and whether the simulator shows its cockpit now.
func (t *tracking) follow(set track, rests bool, dir, film string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.set, t.rests, t.dir, t.film = set, rests, filepath.Join(dir, "trackir"), film
	t.steer.Set, t.steer.Rests, t.steer.Paused = set.settings(), rests, !set.On
	if !t.born && set.On {
		t.born = true
		go t.connect()
		go t.feed()
	}
	eye := 0
	if set.On {
		eye = set.Eye
	}
	if eye == t.eye {
		return
	}
	if t.stop != nil {
		t.stop()
		t.stop, t.sees, t.note = nil, nil, nil
	}
	if t.eye = eye; eye == 0 {
		return
	}
	log.Printf("Headtracking: Weg %d", eye)
	t.steer.Center()
	if eye == 1 {
		t.phone()
	} else {
		t.webcam()
	}
}

func (t *tracking) take(live *atomic.Bool, p blick.Pose) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if live.Load() { // not from a way that has been left
		t.steer.Take(p)
	}
}

func (t *tracking) phone() { // t.mu is held
	live := &atomic.Bool{}
	live.Store(true)
	f, err := blick.Find(func(p blick.Pose, face bool) {
		if face {
			t.take(live, p)
		}
	}, t.center)
	if err != nil {
		log.Printf("Headtracking: %v", err)
		t.eye = 0 // the next call tries again
		return
	}
	t.sees, t.stop = f.Sees, func() { live.Store(false); f.Close() }
}

func (t *tracking) webcam() { // t.mu is held
	live, stop, k := &atomic.Bool{}, make(chan struct{}), &kopf.Tracker{}
	live.Store(true)
	var seen atomic.Int64
	go k.Watch("", t.film, stop, func(_ kopf.Picture, p kopf.Pose) {
		if p.OK {
			seen.Store(time.Now().UnixNano())
			t.take(live, blick.At(p.Values()))
		}
	})
	t.stop = func() { live.Store(false); close(stop) }
	t.note = func() string { return k.State().Fault }
	t.sees = func(now time.Time) (bool, bool) {
		found := k.State().Camera != ""
		return found, found && now.UnixNano()-seen.Load() < int64(2*time.Second)
	}
}

func (t *tracking) center() {
	t.mu.Lock()
	t.steer.Center()
	t.mu.Unlock()
}

// connect has the simulator find the tracker, and gives the place back while Headtracking is off.
func (t *tracking) connect() {
	ready := false
	said := ""
	for ; ; time.Sleep(time.Second) {
		sim := simRunning()
		t.mu.Lock()
		on, dir := t.set.On, t.dir
		if t.sim = sim; !sim {
			t.late = false
			if t.mem != nil {
				atomic.StoreUint32(&t.mem.game, 0) // the next one registers anew
			}
		} else if !ready {
			t.late = true
		}
		t.mu.Unlock()
		if on == ready {
			continue
		}
		if !on {
			ready = false
			withdrawTrack(dir)
			continue
		}
		if !sharedOnce() {
			if said != "zwei" {
				said = "zwei"
				log.Print("Headtracking: Das eigene Programm „HomePit Headtracking“ läuft noch, darum wartet HomePit.")
			}
			continue
		}
		mem, err := t.memory()
		if err == nil {
			err = readyTrack(dir)
			t.mu.Lock()
			t.need = err == errNoPlugin
			t.mu.Unlock()
		}
		if err == nil {
			err = announceTrack(dir)
		}
		if err != nil {
			if err.Error() != said {
				said = err.Error()
				log.Printf("Headtracking: %v", err)
			}
			continue
		}
		ready = true
		t.mu.Lock()
		t.mem = mem
		t.mu.Unlock()
		log.Print("Headtracking: bereit für den Simulator")
	}
}

func (t *tracking) memory() (*memory, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.mem != nil {
		return t.mem, nil
	}
	return shareMemory()
}

var trackMutex windows.Handle

// sharedOnce keeps the program out that did the same before HomePit could.
func sharedOnce() bool {
	if trackMutex != 0 {
		return true
	}
	name, _ := windows.UTF16PtrFromString("HomePitHeadtracking")
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(h)
		return false
	}
	trackMutex = h
	return true
}

// feed gives the simulator the view at an even pace.
func (t *tracking) feed() {
	const pace = 6 * time.Millisecond
	last, fine, still := time.Now(), false, false
	for {
		now := time.Now()
		dt := min(now.Sub(last).Seconds(), .1)
		last = now
		t.mu.Lock()
		on := t.set.On
		t.view = t.steer.Step(dt)
		home := !on && t.view.Small()
		if home {
			t.view = blick.View{}
		}
		if t.mem != nil {
			if !home {
				t.mem.give(t.view)
			} else if !still {
				t.mem.empty()
			}
		}
		t.mu.Unlock()
		still = home
		if fine != !home { // a finer clock costs a little power
			if fine = !home; fine {
				fineTimer.Call(1)
			} else {
				roughTimer.Call(1)
			}
		}
		if home {
			time.Sleep(200 * time.Millisecond)
		} else {
			time.Sleep(pace)
		}
	}
}

// quit leaves the simulator without a tracker. Otherwise the view would stay where the head has been last.
func (t *tracking) quit() {
	t.mu.Lock() // for good
	if t.mem != nil {
		t.mem.empty()
	}
}

func (t *tracking) state(set track) trackState {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := trackState{track: set, Plug: "off", Need: t.need || t.busy, Busy: t.busy, Fault: t.fault}
	if t.sees != nil {
		s.Found, s.Face = t.sees(time.Now())
	}
	if t.note != nil {
		s.Note = t.note()
	}
	switch {
	case t.mem != nil && t.sim && atomic.LoadUint32(&t.mem.game) != 0:
		s.Plug = "ok"
	case t.late:
		s.Plug = "late"
	}
	return s
}

// turned is what the picture on the page shows, in degrees to the right.
func (t *tracking) turned() (head, view float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.steer.Head(), t.view.YawRight
}

// followTrack passes on what the pilot has set and what the simulator shows. Only one of the two may listen to the camera.
func (o *overlay) followTrack() {
	set := o.opt.track()
	if set.On && o.opt.on("head") {
		set.On = false
		o.opt.Track = &set
	}
	tracker.follow(set, !steers(o.sim, o.simCockpit(), slices.Contains(cabinCameras, o.sim.Camera)), o.dir, o.head.film)
}

func (o *overlay) changeTrack(change func(*track)) {
	set := o.opt.track()
	was := set.On
	change(&set)
	set = set.sound()
	if o.opt.Track = &set; set.On && !was {
		o.opt.set("head", 0)
		o.followHead()
	}
	o.followTrack()
}

package main

// The connection to flyPad Remote on this PC, which is connected to the simulator. The frames come and go with the view
// outside, and the rain falls when it falls there.

import (
	"encoding/json"
	"errors"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"cockpitfenster/effekte"
)

const cameraTopic = "FLYPAD_CAMERA"
const clock = "E:ABSOLUTE TIME" // it stands still while the simulator is paused

const zoomVar = "COCKPIT CAMERA ZOOM"
const zoomKept = 50. // of flyPad Remote's cameras for several monitors. The pictures only join at this one.

var simVars = [][2]string{{"CAMERA STATE", "Enum"}, {"CAMERA VIEW TYPE AND INDEX:0", "Enum"}, {"CAMERA VIEW TYPE AND INDEX:1", "Number"},
	{"AMBIENT PRECIP STATE", "mask"}, {"AMBIENT PRECIP RATE", "millimeters of water"}, {"AIRSPEED INDICATED", "knots"},
	{"CIRCUIT ON:77", "Bool"}, {"CIRCUIT POWER SETTING:77", "percent"}, {"CIRCUIT ON:80", "Bool"}, {"CIRCUIT POWER SETTING:80", "percent"}, {clock, "Seconds"}, {zoomVar, "Percentage"}}

func init() { simVars = append(simVars, effekte.Vars...) }

type flight struct {
	Linked   bool        // to flyPad Remote
	Sim      bool        // and that to the simulator
	Original string      // the camera, if it shows its own cockpit there
	Camera   string      // the one of flyPad Remote that is on
	Seat     bool        // it has a camera on the pilot's seat that shows nothing of the aircraft
	Outside  bool        // the simulator shows the view that the frames are made for
	Usual    bool        // the simulator shows the pilot's own view, not the aircraft from outside or an instrument
	Rain     float64     // 0 dry, 1 a good shower
	Speed    float64     // knots
	Wipers   [2]int      // left and right as the A32NX has them: 0 off, 1 slow, 2 fast
	Fx       effekte.Sim // for the effects
	Water    [2]float64  // state and rate of the rain as the simulator gives them
}

type simulator struct {
	base, dir string
	news      func(flight)

	mu    sync.Mutex
	ws    *websocket.Conn
	vals  map[string]float64
	sim   bool
	first float64
	ids   []string
	fx    effekte.Sim // with the newest load factor
	said  flight      // what news has told last
	calls int
	tick  time.Time // when the clock went on last
	ticks int       // how often it did, a clock that never ran says nothing about a pause
	zoom  zoomKeeper
	free  bool // the pilot may zoom with the wheel
}

func (s *simulator) run() {
	for said := ""; ; time.Sleep(5 * time.Second) {
		err := s.connect()
		s.mu.Lock()
		s.ws, s.sim, s.said, s.fx = nil, false, flight{}, effekte.Sim{}
		s.tick, s.ticks = time.Time{}, 0
		s.mu.Unlock()
		s.news(flight{})
		if text := err.Error(); text != said { // once is enough
			said = text
			log.Printf("flyPad Remote: %v", err)
		}
	}
}

func (s *simulator) connect() error {
	key, err := os.ReadFile(filepath.Join(s.dir, "key.txt"))
	if err != nil {
		return errors.New("nicht installiert")
	}
	head := http.Header{"Origin": {s.base}, "Cookie": {"flypad=" + strings.TrimSpace(string(key))}, "X-FlyPad-Own": {"1"}}
	dialer := websocket.Dialer{HandshakeTimeout: 3 * time.Second} // no proxy, it is this PC
	ws, _, err := dialer.Dial(strings.Replace(s.base, "http", "ws", 1)+"/ws", head)
	if err != nil {
		return errors.New("läuft nicht")
	}
	defer ws.Close()
	log.Print("flyPad Remote: verbunden")
	s.mu.Lock()
	s.ws, s.vals, s.first, s.ids = ws, map[string]float64{}, -1, nil
	s.mu.Unlock()
	var subs []any
	for _, v := range simVars {
		subs = append(subs, map[string]any{"id": "S|" + v[0] + "|" + v[1], "k": "S", "n": v[0], "u": v[1]})
	}
	s.send(map[string]any{"t": "sub", "v": subs})
	s.send(map[string]any{"t": "gd", "e": cameraTopic})
	for {
		ws.SetReadDeadline(time.Now().Add(40 * time.Second))
		ws.SetPingHandler(func(data string) error {
			ws.SetReadDeadline(time.Now().Add(40 * time.Second))
			return ws.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(3*time.Second))
		})
		_, data, err := ws.ReadMessage()
		if err != nil {
			return errors.New("Verbindung getrennt")
		}
		s.take(data)
	}
}

func (s *simulator) take(data []byte) {
	var m struct {
		T, E string
		On   bool
		OK   bool
		V, D json.RawMessage
	}
	if json.Unmarshal(data, &m) != nil {
		return
	}
	s.mu.Lock()
	switch m.T {
	case "sim":
		if s.sim = m.On; !m.On {
			s.ticks = 0
			clear(s.vals)
		}
	case "v":
		var list [][2]any
		json.Unmarshal(m.V, &list)
		for _, p := range list {
			id, _ := p[0].(string)
			if part := strings.Split(id, "|"); len(part) == 3 {
				v, _ := p[1].(float64)
				if part[1] == clock && v != s.vals[clock] {
					s.tick = time.Now()
					s.ticks++
				}
				s.vals[part[1]] = v
			}
		}
	case "gd":
		var d struct {
			First float64
			IDs   []string
		}
		if m.E == cameraTopic && json.Unmarshal(m.D, &d) == nil {
			s.first, s.ids = d.First, d.IDs
		}
	case "r":
		if !m.OK {
			log.Printf("Außensicht: %s", m.V)
		}
	default:
		s.mu.Unlock()
		return
	}
	now := s.now()
	s.fx = now.Fx
	now.Fx.G = 0 // it changes all the time, see latest
	same := now == s.said
	s.said = now
	z, known := s.vals[zoomVar]
	back := s.zoom.off(known && now.Outside && !s.free, z, time.Now())
	s.mu.Unlock()
	if back {
		s.zoomBack()
	}
	if !same {
		s.news(now)
	}
}

func (s *simulator) zoomBack() {
	s.mu.Lock()
	own := s.vals[simVars[2][0]]
	near := neighbour(s.ids, int(own-s.first))
	first := s.first
	s.mu.Unlock()
	if near < 0 {
		return
	}
	// Setting the zoom only changes the number, not the picture. Another camera for a moment brings its own zoom back.
	turn := func(to float64) {
		s.send(map[string]any{"t": "set", "n": "A:" + simVars[2][0], "u": simVars[2][1], "v": to})
	}
	turn(first + float64(near))
	time.AfterFunc(200*time.Millisecond, func() { turn(own) })
}

// neighbour is a camera that shows nearly the same as this one, or -1.
func neighbour(ids []string, i int) int {
	if i < 0 || i >= len(ids) {
		return -1
	}
	for _, kind := range [][]string{seatCameras, noseCameras, glassCameras, panelCameras, cabinCameras} {
		if !slices.Contains(kind, ids[i]) {
			continue
		}
		for _, id := range kind {
			if n := slices.Index(ids, id); n >= 0 && n != i {
				return n
			}
		}
	}
	return -1
}

func (s *simulator) freeZoom(free bool) {
	s.mu.Lock()
	s.free = free
	s.mu.Unlock()
}

// zoomKeeper brings the zoom back when the wheel of the mouse has changed it. The simulator reads the wheel past all windows,
// also while the pilot puts the frames right with it.
type zoomKeeper struct {
	seen  float64
	since time.Time // the wheel stands still
	last  time.Time
	tries int
}

func (k *zoomKeeper) off(outside bool, zoom float64, now time.Time) bool {
	if !outside || math.Abs(zoom-zoomKept) < .5 {
		k.tries = 0
		return false
	}
	if zoom != k.seen {
		k.seen, k.since = zoom, now
	}
	if now.Sub(k.since) < 250*time.Millisecond {
		return false
	}
	wait := time.Second
	if k.tries > 5 { // the simulator does not take it
		wait = 10 * time.Second
	}
	if now.Sub(k.last) < wait {
		return false
	}
	k.last = now
	k.tries++
	return true
}

// paused tells whether the simulator's clock stands still, as it does in its main menu for a pause.
func (s *simulator) paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sim && s.ticks > 3 && time.Since(s.tick) > clockStops
}

// latest is what the simulator said last, with the load factor.
func (s *simulator) latest() effekte.Sim {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fx
}

func (s *simulator) now() flight {
	f := flight{Linked: true, Sim: s.sim, Speed: math.Round(s.vals[simVars[5][0]])}
	if !s.sim {
		return f
	}
	f.Seat = slices.Contains(s.ids, seatCameras[0])
	f.Usual = s.vals[simVars[0][0]] == 2 && s.vals[simVars[1][0]] == 1
	if i := int(s.vals[simVars[2][0]] - s.first); s.first >= 0 && s.vals[simVars[0][0]] == 2 && s.vals[simVars[1][0]] == 2 && i >= 0 && i < len(s.ids) {
		f.Camera = s.ids[i]
		if slices.Contains(glassCameras, f.Camera) || slices.Contains(panelCameras, f.Camera) {
			f.Original = f.Camera
		}
		f.Outside = f.Original != "" || slices.Contains(seatCameras, f.Camera) || slices.Contains(noseCameras, f.Camera)
	}
	for i := range f.Wipers {
		if s.vals[simVars[6+2*i][0]] != 0 {
			if f.Wipers[i] = 1; s.vals[simVars[7+2*i][0]] > 87 { // slow is 75, fast 100
				f.Wipers[i] = 2
			}
		}
	}
	f.Water = [2]float64{s.vals[simVars[3][0]], s.vals[simVars[4][0]]}
	f.Rain = rainOf(f.Water)
	f.Fx = effekte.Read(true, s.vals, f.Rain)
	return f
}

func rainOf(water [2]float64) float64 {
	if int(water[0])&4 != 0 || int(water[0])&8 == 0 && water[1] > 0 {
		return min(max(water[1]/4, .3), 1.4)
	}
	return 0
}

func (s *simulator) send(m any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws != nil {
		s.ws.SetWriteDeadline(time.Now().Add(3 * time.Second))
		s.ws.WriteJSON(m)
	}
}

// The cameras for the three places in the cockpit. The first ones look from the seat, flyPad Remote only names them if it
// could make the aircraft vanish for them; without them the next ones stand in front of the nose.
var (
	seatCameras  = []string{"seat-free", "seatmid-free", "seatfo-free"}
	noseCameras  = []string{"free-multi", "freemid-multi", "freefo-multi"}
	glassCameras = []string{"glass-multi", "glassmid-multi", "glassfo-multi"}                                  // the simulator's own cockpit without the instruments
	cabinCameras = []string{"front-left", "wing-left", "tail-left", "front-right", "wing-right", "tail-right"} // the passengers' windows
	panelCameras = []string{"cockpit-multi", "cockpitmid-multi", "cockpitfo-multi"}
)

// view has the simulator show the view outside with that camera, or the cockpit.
func (s *simulator) view(outside bool, camera string) {
	name := "cockpit"
	if outside {
		name = camera
	}
	s.mu.Lock()
	s.calls++
	n := s.calls
	s.mu.Unlock()
	s.send(map[string]any{"t": "call", "id": n, "n": cameraTopic, "a": []string{name}})
}

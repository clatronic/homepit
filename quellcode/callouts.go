package main

// The calls of the pilot monitoring ("V one", "Rotate"), spoken by this program itself. They come at the right moment even
// when no page is open, no browser has been tapped and a voice assistant is still thinking.
// The conditions are the ones of FLOW.calls in web/copilot-flow.js, which stays silent for these calls while this is on.

import (
	"embed"
	"encoding/binary"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"time"
)

//go:embed callouts/*.wav callouts/headset/*.wav
var calloutFiles embed.FS

type calloutState struct {
	phase, tla, n1, limit, cas, v1, vr, vs, agl, target, alt float64
	ground, spoilers, reverse, decel                         bool
}

type callout struct {
	file string
	test func(v calloutState) bool
}

func rolling(v calloutState) bool { return (v.phase == 3 || v.phase == 4) && v.ground }

// The order matters if two become true at the same moment.
var callouts = []callout{
	{"thrust-set", func(v calloutState) bool { return v.phase == 3 && v.tla > 33.3 && v.limit > 0 && v.n1 > v.limit-1.5 }},
	{"one-hundred", func(v calloutState) bool { return rolling(v) && v.cas >= 100 }},
	{"v-one", func(v calloutState) bool {
		// V1 and VR are often the same. "V one" starts early enough to be over when it is time to rotate.
		at := v.v1 - 2
		if v.vr > 0 {
			at = min(at, v.vr-5)
		}
		return rolling(v) && v.v1 > 0 && v.cas >= at
	}},
	{"rotate", func(v calloutState) bool { return rolling(v) && v.vr > 0 && v.cas >= v.vr-1 }},
	{"positive-climb", func(v calloutState) bool { return v.phase == 5 && !v.ground && v.vs > 300 && v.agl > 40 }},
	{"one-thousand-to-go", func(v calloutState) bool {
		gap := v.target - v.alt
		return v.phase == 6 && v.target > 0 && math.Abs(v.vs) > 300 && math.Abs(gap) < 1000 && math.Abs(gap) > 700 && (gap > 0) == (v.vs > 0)
	}},
	{"spoilers", func(v calloutState) bool { return v.phase == 8 && v.spoilers }},
	{"reverse-green", func(v calloutState) bool { return v.phase == 8 && v.reverse }},
	{"decel", func(v calloutState) bool { return v.phase == 8 && v.decel }},
	{"seventy-knots", func(v calloutState) bool {
		return (v.phase == 8 || v.phase == 9) && v.ground && v.cas < 70 && v.cas > 50
	}},
}

var calloutVars = map[string]string{
	"L:A32NX_FWC_FLIGHT_PHASE": "number", airborne: "bool", airspeed: "number", adr + "ALTITUDE": "number", adr + "BARO_CORRECTED_ALTITUDE_1": "number",
	"L:A32NX_AUTOTHRUST_TLA:1": "number", "L:A32NX_AUTOTHRUST_TLA:2": "number", "L:A32NX_ENGINE_N1:1": "number", "L:A32NX_ENGINE_N1:2": "number", "L:A32NX_AUTOTHRUST_THRUST_LIMIT": "number",
	"L:AIRLINER_V1_SPEED": "knots", "L:AIRLINER_VR_SPEED": "knots", "VERTICAL SPEED": "feet per minute", "PLANE ALT ABOVE GROUND MINUS CG": "feet",
	fcu + "ALT_VALUE": "number", "L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE": "number", "L:A32NX_FCDC_1_DISCRETE_WORD_4": "number",
	"L:A32NX_REVERSER_1_DEPLOYED": "bool", "L:A32NX_REVERSER_2_DEPLOYED": "bool", "L:A32NX_AUTOBRAKES_DECEL_LIGHT": "bool",
}

func calloutValues(get reading) calloutState {
	alt := word(get(adr + "BARO_CORRECTED_ALTITUDE_1"))
	if get("L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE") == 0 {
		alt = word(get(adr + "ALTITUDE"))
	}
	out := 0
	if w := word(get("L:A32NX_FCDC_1_DISCRETE_WORD_4")); !math.IsNaN(w) {
		out = int(w) >> 10 & 3 // spoilers out, left and right
	}
	return calloutState{
		phase: get("L:A32NX_FWC_FLIGHT_PHASE"), tla: max(get("L:A32NX_AUTOTHRUST_TLA:1"), get("L:A32NX_AUTOTHRUST_TLA:2")),
		n1: min(get("L:A32NX_ENGINE_N1:1"), get("L:A32NX_ENGINE_N1:2")), limit: get("L:A32NX_AUTOTHRUST_THRUST_LIMIT"),
		cas: word(get(airspeed)), v1: get("L:AIRLINER_V1_SPEED"), vr: get("L:AIRLINER_VR_SPEED"), vs: get("VERTICAL SPEED"), agl: get("PLANE ALT ABOVE GROUND MINUS CG"),
		target: get(fcu + "ALT_VALUE"), alt: alt, ground: get(airborne) == 1, spoilers: out == 3,
		reverse: get("L:A32NX_REVERSER_1_DEPLOYED") > 0.5 && get("L:A32NX_REVERSER_2_DEPLOYED") > 0.5, decel: get("L:A32NX_AUTOBRAKES_DECEL_LIGHT") > 0.5,
	}
}

// caller decides what to say. Each call comes once when its condition becomes true.
type caller struct {
	before []bool
	said   map[int]time.Time
}

func (c *caller) next(v calloutState, now time.Time) []string {
	var out []string
	state := make([]bool, len(callouts))
	for i, o := range callouts {
		state[i] = o.test(v)
		if at, ok := c.said[i]; !state[i] || c.before == nil || c.before[i] || ok && now.Sub(at) < time.Minute {
			continue
		}
		c.said[i] = now
		out = append(out, o.file)
	}
	c.before = state
	return out
}

// onlySound leaves out everything in a WAV file but the format and the sound. File stores add notes of their own to it, and
// Windows need not know them.
func onlySound(wav []byte) []byte {
	out := []byte("RIFF\x00\x00\x00\x00WAVE")
	for at := 12; at+8 <= len(wav); {
		size := int(binary.LittleEndian.Uint32(wav[at+4:]))
		end := min(at+8+size+size%2, len(wav))
		if id := string(wav[at : at+4]); id == "fmt " || id == "data" {
			out = append(out, wav[at:end]...)
		}
		at = end
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out
}

// callouts listens to the flight as long as the pilot wants the calls.
func (s *server) callouts() {
	go func() {
		for name := range s.voice {
			dir := "callouts/"
			if s.desk.get().Headset {
				dir = "callouts/headset/"
			}
			sound, err := calloutFiles.ReadFile(dir + name + ".wav")
			if err == nil {
				log.Printf("Ansage: %s", name)
				err = playSound(onlySound(sound))
			}
			if err != nil {
				log.Printf("Ansage %s: %v", name, err)
			}
		}
	}()
	for ; ; time.Sleep(2 * time.Second) {
		if s.desk.get().Silent {
			continue
		}
		l, err := s.link()
		if err != nil {
			continue
		}
		if l.want(calloutVars) == nil {
			s.follow(l)
		}
		l.close()
	}
}

func (s *server) follow(l *simLink) {
	c := caller{said: map[int]time.Time{}}
	checked := time.Now()
	for {
		l.mu.Lock()
		next, broken, complete := l.change, l.broken, l.sim && len(l.vals) >= len(calloutVars)
		l.mu.Unlock()
		if broken {
			return
		}
		if complete {
			for _, name := range c.next(calloutValues(l.get), time.Now()) {
				s.speak(name)
			}
		} else {
			c.before = nil // a new flight must not begin with calls of the last one
		}
		select {
		case <-next:
		case <-time.After(2 * time.Second):
		}
		if time.Since(checked) > time.Second {
			if checked = time.Now(); s.desk.get().Silent {
				return
			}
		}
	}
}

// speak says it as soon as the call before is over.
func (s *server) speak(name string) {
	select {
	case s.voice <- name:
	default:
	}
}

// calloutsOn tells the copilot page whether this program speaks the calls and how the copilot sounds. The page may change the sound.
func (s *server) calloutsOn(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		on := r.FormValue("headset") == "1"
		if err := s.desk.change(func(c *settings) error { c.Headset = on; return nil }); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(map[string]bool{"on": !s.desk.get().Silent, "headset": s.desk.get().Headset})
}

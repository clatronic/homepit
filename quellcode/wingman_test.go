package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// plane is a pretend A320 behind /agent. It knows what the events do, everything else is a plain variable.
type plane struct {
	mu   sync.Mutex
	ws   *websocket.Conn
	vars map[string]any
	subs map[string]string
	sent []string
	dead map[string]bool // events that the aircraft ignores
}

func ssm(v float64) float64 { return float64(math.Float32bits(float32(v))) + 3*(1<<32) }

func num(v any) float64 { f, _ := v.(float64); return f }

func (p *plane) put(n string, v any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.store(n, v)
}

func (p *plane) store(n string, v any) {
	p.vars[n] = v
	for id, name := range p.subs {
		if name == n {
			p.ws.WriteJSON(msg{"t": "v", "v": []any{[]any{id, v}}})
		}
	}
}

func (p *plane) flip(n string) { p.store(n, 1-num(p.vars[n])) }

func (p *plane) event(n string, a, b float64) {
	if p.dead[n] {
		return
	}
	lights := map[string]map[float64]string{"WING_LIGHTS_SET": {0: "LIGHT WING:0"}}
	if l := lights[n]; l != nil {
		if l[b] != "" {
			p.store(l[b], a)
		}
		return
	}
	switch n {
	case "GEAR_UP", "GEAR_DOWN":
		p.store("L:A32NX_GEAR_HANDLE_POSITION", map[string]float64{"GEAR_UP": 0, "GEAR_DOWN": 1}[n])
	case "FLAPS_UP", "FLAPS_1", "FLAPS_2", "FLAPS_3", "FLAPS_DOWN":
		p.store("L:A32NX_FLAPS_HANDLE_INDEX", float64(slices.Index([]string{"FLAPS_UP", "FLAPS_1", "FLAPS_2", "FLAPS_3", "FLAPS_DOWN"}, n)))
	case "SPOILERS_SET":
		p.store("L:A32NX_SPOILERS_HANDLE_POSITION", a/16384)
	case "SPOILERS_ARM_SET":
		p.store("L:A32NX_SPOILERS_ARMED", a)
	case "PARKING_BRAKE_SET":
		p.store("L:A32NX_PARK_BRAKE_LEVER_POS", a)
	case "TURBINE_IGNITION_SWITCH_SET1":
		p.store("TURB ENG IGNITION SWITCH EX1:1", a)
	case "FUELSYSTEM_VALVE_OPEN", "FUELSYSTEM_VALVE_CLOSE":
		p.store(fmt.Sprintf("FUELSYSTEM VALVE SWITCH:%.0f", a), map[string]float64{"FUELSYSTEM_VALVE_OPEN": 1, "FUELSYSTEM_VALVE_CLOSE": 0}[n])
	case "FUELSYSTEM_PUMP_ON", "FUELSYSTEM_PUMP_OFF":
		p.store(fmt.Sprintf("FUELSYSTEM PUMP SWITCH:%.0f", a), map[string]float64{"FUELSYSTEM_PUMP_ON": 1, "FUELSYSTEM_PUMP_OFF": 0}[n])
	case "BEACON_LIGHTS_SET":
		p.store("LIGHT BEACON", a)
	case "STROBES_OFF":
		p.store("L:LIGHTING_STROBE_0", 2.0)
	case "STROBES_ON":
		p.store("L:LIGHTING_STROBE_0", num(p.vars["L:STROBE_0_AUTO"]))
	case "CABIN_SEATBELTS_ALERT_SWITCH_TOGGLE":
		p.flip("CABIN SEATBELTS ALERT SWITCH")
	case "TOGGLE_ALTERNATOR1":
		p.flip("GENERAL ENG MASTER ALTERNATOR:1")
	case "TOGGLE_ALTERNATOR2":
		p.flip("GENERAL ENG MASTER ALTERNATOR:2")
	case "APU_GENERATOR_SWITCH_TOGGLE":
		p.flip("APU GENERATOR SWITCH:1")
	case "XPNDR_SET":
		p.store("TRANSPONDER CODE:1", a)
	}
	name, ok := strings.CutPrefix(n, "A32NX.FCU_")
	if !ok {
		return
	}
	fma := "L:A32NX_FMA_VERTICAL_MODE"
	switch name {
	case "AP_1_PUSH", "AP_2_PUSH", "ATHR_PUSH", "LOC_PUSH", "APPR_PUSH", "EXPED_PUSH":
		p.flip("L:A32NX_FCU_" + strings.TrimSuffix(name, "_PUSH") + "_LIGHT_ON")
	case "TRK_FPA_TOGGLE_PUSH":
		p.flip(fcu + "TRK_FPA_MODE")
	case "SPD_MACH_TOGGLE_PUSH":
		p.flip(fcu + "MACH_MODE")
	case "SPD_PULL", "HDG_PULL", "VS_PULL", "SPD_PUSH", "HDG_PUSH":
		knob := map[string]string{"SPD": "SPD_MACH", "HDG": "HDG_TRK", "VS_": "VS_FPA"}[name[:3]]
		managed := map[bool]float64{true: 1, false: 0}[strings.HasSuffix(name, "PUSH")]
		p.store(fcu+knob+"_MANAGED", managed)
		p.store(fcu+knob+"_DASHES", managed)
		if knob == "VS_FPA" {
			p.store(fma, 14.0)
		}
	case "VS_PUSH":
		p.store(fcu+"VS_FPA_VALUE", 0.0)
	case "SPD_SET":
		if num(p.vars[fcu+"MACH_MODE"]) == 1 {
			a /= 100
		}
		p.store(fcu+"SPD_MACH_VALUE", a)
	case "HDG_SET":
		p.store(fcu+"HDG_TRK_VALUE", a)
	case "ALT_SET":
		p.store(fcu+"ALT_VALUE", a)
	case "ALT_PULL":
		p.store(fma, 12.0)
	case "ALT_PUSH":
		p.store(fma, 22.0)
	case "VS_SET":
		if num(p.vars[fcu+"TRK_FPA_MODE"]) == 1 {
			a /= 10
		}
		p.store(fcu+"VS_FPA_VALUE", a)
	default:
		if side := strings.TrimPrefix(name, "EFIS_"); side != name {
			display := "L:A32NX_FCU_EFIS_" + side[:1] + "_DISPLAY_BARO_"
			switch side[2:] {
			case "BARO_PUSH":
				p.store(display+"MODE", 1.0)
			case "BARO_PULL":
				p.store(display+"MODE", 0.0)
			case "BARO_SET":
				p.store(display+"VALUE", a/16)
			default:
				p.flip("L:A32NX_FCU_EFIS_" + side[:1] + "_" + strings.TrimSuffix(side[2:], "_PUSH") + "_LIGHT_ON")
			}
		}
	}
}

func (p *plane) listen() {
	for {
		var m struct {
			T, N string
			ID   any
			V    json.RawMessage
			A    json.RawMessage
		}
		if p.ws.ReadJSON(&m) != nil {
			return
		}
		p.mu.Lock()
		switch m.T {
		case "sub":
			var list []struct{ ID, N string }
			json.Unmarshal(m.V, &list)
			for _, s := range list {
				p.subs[s.ID] = s.N
				if p.vars[s.N] == nil {
					p.vars[s.N] = 0.0
				}
				p.store(s.N, p.vars[s.N])
			}
		case "unsub":
			var list []string
			json.Unmarshal(m.V, &list)
			for _, id := range list {
				delete(p.subs, id)
			}
		case "set":
			var v float64
			json.Unmarshal(m.V, &v)
			p.sent = append(p.sent, fmt.Sprintf("%s %g", m.N, v))
			if e, ok := strings.CutPrefix(m.N, "K:"); ok {
				p.event(e, v, 0)
			} else if e, ok := strings.CutPrefix(m.N, "H:A32NX_ECP_"); ok {
				if e, ok := strings.CutSuffix(e, "_PRESSED"); ok {
					p.store("L:A32NX_ECP_LIGHT_"+e, 1.0)
				}
			} else if e, ok := strings.CutPrefix(m.N, "B:LIGHTING_LANDING_"); ok {
				p.store("L:LIGHTING_LANDING_"+strings.TrimSuffix(e, "_Set"), v)
			} else {
				p.store(strings.TrimPrefix(m.N, "A:"), v)
				switch m.N {
				case "L:A32NX_AUTOBRAKES_ARMED_MODE_SET":
					p.store("L:A32NX_AUTOBRAKES_ARMED_MODE", v)
				case "L:A32NX_BUTTON_OVHD_ANTI_ICE_WING_POSITION":
					p.store("L:A32NX_PNEU_WING_ANTI_ICE_SYSTEM_SELECTED", v)
				}
			}
		case "call":
			p.ws.WriteJSON(msg{"t": "r", "id": m.ID, "ok": m.N == "TRIGGER_KEY_EVENT", "v": nil})
			var a []any
			json.Unmarshal(m.A, &a)
			if m.N != "TRIGGER_KEY_EVENT" {
				break
			}
			p.sent = append(p.sent, fmt.Sprintf("%v %v/%v", a[0], a[2], a[3]))
			p.event(a[0].(string), num(a[2]), num(a[3]))
		}
		p.mu.Unlock()
	}
}

func (p *plane) log() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := strings.Join(p.sent, ", ")
	p.sent = nil
	return out
}

func newPlane(t *testing.T) (*server, *plane) {
	t.Helper()
	log.SetOutput(io.Discard)
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	dir := t.TempDir()
	s := &server{hub: newHub(), desk: newDesk(dir, ""), dir: dir, port: ln.Addr().(*net.TCPAddr).Port, key: "0123456789abcdef", pin: "123456", voice: make(chan string, 20)}
	s.assistant = &assistant{s: s, asked: map[string]time.Time{}}
	h, err := s.handler()
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(ln, h)
	ws, _, err := websocket.DefaultDialer.Dial(fmt.Sprintf("ws://localhost:%d/agent", s.port), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	p := &plane{ws: ws, subs: map[string]string{}, dead: map[string]bool{}, vars: map[string]any{airborne: 1.0, airspeed: ssm(30)}}
	ws.WriteJSON(msg{"t": "store", "all": map[string]any{}})
	go p.listen()
	return s, p
}

func post(t *testing.T, s *server, body string, header ...string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest("POST", s.base()+"/mcp", strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		if header[i] == "Host" {
			req.Host = header[i+1]
		}
		req.Header.Set(header[i], header[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func use(t *testing.T, s *server, name string, args any) (string, bool) {
	t.Helper()
	data, _ := json.Marshal(msg{"jsonrpc": "2.0", "id": 7, "method": "tools/call", "params": msg{"name": name, "arguments": args}})
	_, out := post(t, s, string(data))
	res, _ := out["result"].(map[string]any)
	if res == nil {
		t.Fatalf("%s: %v", name, out)
	}
	return res["content"].([]any)[0].(map[string]any)["text"].(string), res["isError"] == true
}

func setOne(t *testing.T, s *server, control, value string, yes bool) (string, bool) {
	return use(t, s, "set_controls", msg{"changes": []msg{{"control": control, "value": value}}, "confirmed": yes})
}

func TestOnlyThisPC(t *testing.T) {
	s, _ := newPlane(t)
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	if code, _ := post(t, s, ping); code != 200 {
		t.Error("ping:", code)
	}
	for _, h := range [][]string{{"Origin", "http://evil.example"}, {"Origin", s.base()}, {"Origin", "null"}, {"Host", "evil.example:8390"}} {
		if code, _ := post(t, s, ping, h...); code != 403 {
			t.Error(h, code)
		}
	}
	h, _ := s.handler()
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(ping))
	r.Host, r.RemoteAddr = fmt.Sprintf("localhost:%d", s.port), "192.168.1.50:4000"
	w := httptest.NewRecorder()
	if h.ServeHTTP(w, r); w.Code != 403 {
		t.Error("other device:", w.Code)
	}
	if code, _ := post(t, s, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Error("notification:", code)
	}
}

// Every position of every control has to arrive, and a second time nothing may move.
func TestEveryControl(t *testing.T) {
	s, p := newPlane(t)
	p.put("L:A32NX_EXT_PWR_AVAIL:1", 1.0)
	seen := map[string]bool{}
	for _, g := range controlGroups {
		for _, c := range g.list {
			if seen[c.id] || c.label == "" {
				t.Error("twice or without a name:", c.id)
			}
			seen[c.id] = true
			if c.pos == nil {
				if out, bad := setOne(t, s, c.id, "50", false); bad || !strings.Contains(out, "now 50%") {
					t.Error(out)
				}
				continue
			}
			p.put(airborne, map[bool]float64{true: 0, false: 1}[c.id == "gear"])
			if c.id == "apu_start" {
				p.put("L:A32NX_OVHD_APU_MASTER_SW_PB_IS_ON", 0.0)
				if out, bad := setOne(t, s, c.id, "press", false); !bad {
					t.Error("APU master is off:", out)
				}
				p.put("L:A32NX_OVHD_APU_MASTER_SW_PB_IS_ON", 1.0)
			}
			for _, pos := range append(slices.Clone(c.pos), c.pos[0]) {
				if pos.lamp != "" {
					p.put(pos.lamp, 0.0)
				}
				out, bad := setOne(t, s, c.id, pos.name, false)
				if bad {
					t.Errorf("%s %s: %s", c.id, pos.name, out)
				}
				if c.n == "" {
					continue
				}
				p.log()
				if out, _ = setOne(t, s, c.id, pos.name, false); !strings.Contains(out, "already") || p.log() != "" {
					t.Errorf("%s %s again: %s", c.id, pos.name, out)
				}
				if out, _ = use(t, s, "read_controls", msg{"controls": []string{c.id}}); out != c.id+": "+pos.name {
					t.Errorf("read: %s, want %s", out, pos.name)
				}
			}
		}
	}
}

func TestSafety(t *testing.T) {
	s, p := newPlane(t)
	p.put("L:A32NX_GEAR_HANDLE_POSITION", 1.0)
	p.log()
	if out, bad := setOne(t, s, "gear", "up", true); !bad || p.log() != "" {
		t.Error("gear up on the ground:", out)
	}
	p.put(airborne, 0.0)
	p.put(airspeed, ssm(240))
	p.put("L:A32NX_ENGINE_STATE:1", 1.0)
	p.put("FUELSYSTEM VALVE SWITCH:1", 1.0)
	for _, x := range [][2]string{{"flaps", "1"}, {"gear", "up"}, {"engine_1_master", "off"}, {"parking_brake", "on"}, {"battery_1", "off"}, {"fuel_pump_left_1", "off"}} {
		if x[0] == "battery_1" {
			p.put("L:A32NX_OVHD_ELEC_BAT_1_PB_IS_AUTO", 1.0)
			p.put("FUELSYSTEM PUMP SWITCH:2", 1.0)
		}
		// A yes that nobody asked for does not count.
		if out, bad := setOne(t, s, x[0], x[1], true); !bad || !strings.Contains(out, "confirm") {
			t.Error(x, out)
		}
		if sent := p.log(); sent != "" {
			t.Error(x, "moved without a yes:", sent)
		}
		if out, bad := setOne(t, s, x[0], x[1], true); bad {
			t.Error(x, "after the yes:", out)
		}
		p.log()
	}
	// The next time the question comes again.
	setOne(t, s, "engine_1_master", "on", false)
	if out, bad := setOne(t, s, "engine_1_master", "off", true); !bad {
		t.Error("a yes counts once:", out)
	}
}

func TestRefusedByAircraft(t *testing.T) {
	s, p := newPlane(t)
	p.dead["FLAPS_2"] = true
	out, bad := use(t, s, "set_controls", msg{"changes": []msg{{"control": "flaps", "value": "CONF 2"}, {"control": "Seat_Belts", "value": "true"}}})
	if bad || out != "flaps: the aircraft did NOT take it, still 0. Probably a real lever or switch connected to the PC holds it there. Tell the pilot to move that one. Do not guess another reason.\nseat_belts: now on" {
		t.Error(out)
	}
	for _, wrong := range []msg{{"control": "thrust", "value": "50"}, {"control": "flaps", "value": "7"}, {"control": "speedbrake", "value": "NaN"}} {
		p.log()
		if out, bad := use(t, s, "set_controls", msg{"changes": []msg{{"control": "beacon", "value": "on"}, wrong}}); !bad || p.log() != "" {
			t.Error(out)
		}
	}
	if _, bad := use(t, s, "set_controls", msg{}); !bad {
		t.Error("no changes")
	}
}

func TestTargets(t *testing.T) {
	s, p := newPlane(t)
	p.put(airborne, 0.0)
	for _, x := range []struct {
		args msg
		want string
		sent string
	}{
		{msg{"heading": "270"}, "heading 270: set", "K:A32NX.FCU_HDG_PULL 0, K:A32NX.FCU_HDG_SET 270"},
		{msg{"heading": 360}, "heading 000: set", "K:A32NX.FCU_HDG_PULL 0, K:A32NX.FCU_HDG_SET 0"},
		{msg{"heading": "managed"}, "heading managed: set", "K:A32NX.FCU_HDG_PUSH 0"},
		{msg{"speed": "250 kt"}, "speed 250: set", "K:A32NX.FCU_SPD_PULL 0, K:A32NX.FCU_SPD_SET 250"},
		{msg{"speed": "0.78"}, "speed 0.78: set", "K:A32NX.FCU_SPD_PULL 0, K:A32NX.FCU_SPD_MACH_TOGGLE_PUSH 0, K:A32NX.FCU_SPD_SET 78"},
		{msg{"speed": 280}, "speed 280: set", "K:A32NX.FCU_SPD_PULL 0, K:A32NX.FCU_SPD_MACH_TOGGLE_PUSH 0, K:A32NX.FCU_SPD_SET 280"},
		{msg{"altitude": "5,000 ft"}, "altitude 5000: set", "K:A32NX.FCU_ALT_SET 5000"},
		{msg{"altitude": "FL380", "altitude_mode": "managed"}, "altitude 38000, knob pushed: set", "K:A32NX.FCU_ALT_SET 38000, K:A32NX.FCU_ALT_PUSH 0"},
		{msg{"altitude_mode": "selected"}, "knob pulled: set", "K:A32NX.FCU_ALT_PULL 0"},
		{msg{"vertical_speed": "-1500"}, "vertical speed -1500: set", "K:A32NX.FCU_VS_PULL 0, K:A32NX.FCU_VS_SET -1500"},
		{msg{"vertical_speed": "-3"}, "vertical speed -3: set", "K:A32NX.FCU_TRK_FPA_TOGGLE_PUSH 0, K:A32NX.FCU_VS_PULL 0, K:A32NX.FCU_VS_SET -30"},
		{msg{"vertical_speed": "level"}, "level off: set", "K:A32NX.FCU_VS_PUSH 0"},
		{msg{"qnh": "1018"}, "QNH 1018: set", "K:A32NX.FCU_EFIS_L_BARO_PUSH 0, K:A32NX.FCU_EFIS_L_BARO_SET 16288, K:A32NX.FCU_EFIS_R_BARO_PUSH 0, K:A32NX.FCU_EFIS_R_BARO_SET 16288"},
		{msg{"qnh": "29.92"}, "QNH 29.92: set", "K:A32NX.FCU_EFIS_L_BARO_SET 16211, K:A32NX.FCU_EFIS_R_BARO_SET 16211"},
		{msg{"qnh": "standard"}, "QNH standard: set", "K:A32NX.FCU_EFIS_L_BARO_PULL 0, K:A32NX.FCU_EFIS_R_BARO_PULL 0"},
		{msg{"squawk": 27}, "squawk 0027: set", "K:XPNDR_SET 39"},
		{msg{"squawk": "7000"}, "squawk 7000: set", "K:XPNDR_SET 28672"},
	} {
		p.log()
		out, bad := use(t, s, "set_flight_targets", x.args)
		if sent := p.log(); bad || out != x.want || sent != x.sent {
			t.Errorf("%v: %s\n got %s\nwant %s", x.args, out, sent, x.sent)
		}
	}
	for _, x := range []msg{{"heading": "400"}, {"speed": "50"}, {"altitude": "90000"}, {"vertical_speed": "50"}, {"qnh": "500"}, {"squawk": "7800"}, {"squawk": "70000"}, {"speed": "fast"}, {}} {
		if out, bad := use(t, s, "set_flight_targets", x); !bad || p.log() != "" {
			t.Error(x, out)
		}
	}
	p.dead["A32NX.FCU_HDG_SET"] = true
	if out, bad := use(t, s, "set_flight_targets", msg{"heading": "90"}); !bad || !strings.Contains(out, "did NOT take it, it shows heading") {
		t.Error(out)
	}
}

func TestFlightState(t *testing.T) {
	s, p := newPlane(t)
	for n, v := range map[string]float64{airborne: 0, airspeed: ssm(251), adr + "BARO_CORRECTED_ALTITUDE_1": ssm(6020), "L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE": 1, "L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE": 1018,
		"L:A32NX_FWC_FLIGHT_PHASE": 6, "L:A32NX_FMA_VERTICAL_MODE": 22, "L:A32NX_FMA_LATERAL_MODE": 20, "L:A32NX_ENGINE_STATE:1": 1, "TRANSPONDER CODE:1": 0x2000, "PLANE HEADING DEGREES MAGNETIC": 359.8, warningLines[0]: 700027001} {
		p.put(n, v)
	}
	s.assistant.texts = map[string]string{"700027001": "\x1b<2m\x1b4mENG 1 \x1bmFIRE"}
	out, _ := use(t, s, "get_flight_state", msg{})
	for _, want := range []string{"Phase: in flight", "Altitude: 6020 ft", "Airspeed: 251 kt", "heading 000", "vertical CLB, lateral NAV", "QNH 1018", "Engine 1: running", "Engine 2: off", "Squawk: 2000", "ECAM WARNINGS (red): ENG 1 FIRE"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing in\n%s", want, out)
		}
	}
	if sent := p.log(); sent != "" {
		t.Error("reading moved something:", sent)
	}
	p.ws.Close()
	time.Sleep(50 * time.Millisecond)
	if out, bad := use(t, s, "get_flight_state", msg{}); !bad || !strings.Contains(out, "not connected") {
		t.Error(out)
	}
}

// One takeoff and one landing through the whole way, from the aircraft to the voice.
func TestCallouts(t *testing.T) {
	s, p := newPlane(t)
	p.put("L:AIRLINER_V1_SPEED", 140.0)
	p.put("L:AIRLINER_VR_SPEED", 140.0)
	p.put("L:A32NX_AUTOTHRUST_THRUST_LIMIT", 85.0)
	p.put("L:A32NX_FWC_FLIGHT_PHASE", 2.0)
	l, err := s.link()
	if err != nil {
		t.Fatal(err)
	}
	l.want(calloutVars)
	go s.follow(l)
	time.Sleep(100 * time.Millisecond)
	if _, devices := s.hub.status(); devices != 0 {
		t.Error("the program counts itself as a device")
	}
	expect := func(when string, want ...string) {
		t.Helper()
		var got []string
		for end := time.After(120 * time.Millisecond); ; {
			select {
			case name := <-s.voice:
				got = append(got, name)
				continue
			case <-end:
			}
			break
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", when, got, want)
		}
	}
	expect("taxi")
	p.put("L:A32NX_FWC_FLIGHT_PHASE", 3.0)
	p.put("L:A32NX_AUTOTHRUST_TLA:1", 45.0)
	p.put("L:A32NX_ENGINE_N1:1", 85.0)
	expect("one engine")
	p.put("L:A32NX_ENGINE_N1:2", 84.5)
	expect("thrust", "thrust-set")
	p.put(airspeed, ssm(101))
	expect("100", "one-hundred")
	p.put("L:A32NX_FWC_FLIGHT_PHASE", 4.0)
	p.put(airspeed, ssm(134))
	expect("134")
	p.put(airspeed, ssm(135))
	expect("V1", "v-one")
	p.put(airspeed, ssm(138.5))
	expect("just before VR")
	p.put(airspeed, ssm(139))
	expect("VR", "rotate")
	p.put("L:A32NX_FWC_FLIGHT_PHASE", 5.0)
	p.put(airborne, 0.0)
	p.put("PLANE ALT ABOVE GROUND MINUS CG", 60.0)
	p.put("VERTICAL SPEED", 1500.0)
	expect("airborne", "positive-climb")
	p.put(adr+"ALTITUDE", ssm(4000))
	p.put(fcu+"ALT_VALUE", 5000.0)
	p.put("L:A32NX_FWC_FLIGHT_PHASE", 6.0)
	expect("climb")
	p.put(adr+"ALTITUDE", ssm(4050))
	expect("near the altitude", "one-thousand-to-go")
	p.put("VERTICAL SPEED", -700.0)
	p.put(airspeed, ssm(135))
	p.put("L:A32NX_FWC_FLIGHT_PHASE", 7.0)
	expect("approach")
	p.put(airborne, 1.0)
	p.put("L:A32NX_FWC_FLIGHT_PHASE", 8.0)
	p.put("L:A32NX_FCDC_1_DISCRETE_WORD_4", ssm(3<<10))
	expect("touchdown", "spoilers")
	p.put("L:A32NX_REVERSER_1_DEPLOYED", 1.0)
	p.put("L:A32NX_REVERSER_2_DEPLOYED", 1.0)
	p.put("L:A32NX_AUTOBRAKES_DECEL_LIGHT", 1.0)
	expect("reversers", "reverse-green", "decel")
	p.put(airspeed, ssm(69))
	expect("slow", "seventy-knots")
	s.desk.change(func(c *settings) error { c.Silent = true; return nil })
	time.Sleep(1100 * time.Millisecond)
	p.put(airspeed, ssm(30))
	if !l.until(4*time.Second, func() bool { return true }) {
		t.Error("link")
	}
	l.close()
	for _, c := range callouts {
		for _, dir := range []string{"callouts/", "callouts/headset/"} {
			if data, err := calloutFiles.ReadFile(dir + c.file + ".wav"); err != nil || !bytes.HasPrefix(data, []byte("RIFF")) {
				t.Error(dir+c.file, err)
			}
		}
	}
}

func TestOnlySound(t *testing.T) {
	clean, _ := calloutFiles.ReadFile("callouts/rotate.wav")
	clean = onlySound(clean)
	note := "C2PA\x03\x00\x00\x00abc\x00"
	for name, wav := range map[string]string{"front": string(clean[:12]) + note + string(clean[12:]), "end": string(clean) + note, "clean": string(clean)} {
		if !bytes.Equal(onlySound([]byte(wav)), clean) {
			t.Error(name)
		}
	}
	if len(clean) < 20000 || int(binary.LittleEndian.Uint32(clean[4:])) != len(clean)-8 {
		t.Error("size", len(clean))
	}
}

func TestConnectWingman(t *testing.T) {
	s, _ := newPlane(t)
	var got []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.String()+" "+string(body))
		switch r.URL.Path {
		case "/configs":
			io.WriteString(w, `{"config_dirs":[],"current_config_dir":{"name":"Flight Sim","directory":"Flight Sim","is_default":true,"is_deleted":false}}`)
		case "/config/wingmen":
			io.WriteString(w, `[{"name":"Copilot","file":"Copilot.yaml","is_deleted":false,"avatar":"abc"}]`)
		default:
			io.WriteString(w, "null")
		}
	}))
	s.assistant.wingman = fake.URL
	out, err := s.assistant.connectWingman()
	if err != nil || !strings.Contains(out, "Verbunden mit Copilot im Profil „Flight Sim“") {
		t.Error(out, err)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{fmt.Sprintf(`"url":"http://localhost:%d/mcp"`, s.port), "POST /wingman-mcps/toggle?enabled=true&mcp_name=flypad_remote", `"wingman_file":{"name":"Copilot"`, "config_name=Flight+Sim"} {
		if !strings.Contains(all, want) {
			t.Errorf("%q is missing in\n%s", want, all)
		}
	}
	fake.Close()
	if _, err := s.assistant.connectWingman(); err == nil || !strings.Contains(err.Error(), "Starte es zuerst") {
		t.Error(err)
	}
}

// What the assistant may tell the pilot when the aircraft does something else than asked.
func TestHonestAnswers(t *testing.T) {
	s, p := newPlane(t)
	for _, x := range [][2]string{{"heading", "270"}, {"speed", "250"}} {
		if out, bad := use(t, s, "set_flight_targets", msg{x[0]: x[1]}); bad || !strings.Contains(out, "on the ground it does not stay") {
			t.Error(out)
		}
	}
	for _, x := range [][2]string{{"altitude", "5000"}, {"heading", "managed"}, {"qnh", "1018"}} {
		if out, _ := use(t, s, "set_flight_targets", msg{x[0]: x[1]}); strings.Contains(out, "does not stay") {
			t.Error(out)
		}
	}
	for _, id := range hardware {
		if findControl(id) == nil {
			t.Error("no control ", id)
		}
	}
	p.put(airborne, 0.0)
	p.put(airspeed, ssm(150))
	p.put("L:A32NX_GEAR_HANDLE_POSITION", 1.0)
	p.dead["GEAR_UP"] = true
	if out, bad := setOne(t, s, "gear", "up", true); !bad || !strings.Contains(out, "real lever") {
		t.Error(out)
	}
	// After a restart the settings page still knows that the assistant is set up.
	if !strings.HasPrefix(s.assistant.state(), "Verbunden") {
		t.Error(s.assistant.state())
	}
	again := &assistant{s: &server{desk: newDesk(s.dir, "")}}
	if !strings.HasPrefix(again.state(), "Eingerichtet, zuletzt benutzt am ") {
		t.Error(again.state())
	}
}

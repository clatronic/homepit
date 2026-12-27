package main

// The way for a voice assistant such as Wingman AI to work the cockpit: an MCP server (Model Context Protocol) at /mcp.
// Each call opens its own connection to the simulator, so nothing is read while nobody asks.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type assistant struct {
	s       *server
	wingman string     // address of Wingman AI on this PC
	turn    sync.Mutex // one request at a time changes something
	mu      sync.Mutex
	asked   map[string]time.Time // what the pilot has been asked to confirm
	last    time.Time            // when an assistant called last
	client  string
	texts   map[string]string // warnings of the aircraft
	from    string            // the aircraft they come from
}

const mcpInstructions = `Works the switches of the FlyByWire A320 in Microsoft Flight Simulator and reads its state. Act on a request at once and answer in one short sentence in the pilot's language, like a first officer.`

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
	run         func(a *assistant, args map[string]any) (string, error)
}

func object(props map[string]any, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func text(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

// controlList goes into a tool description, so the assistant knows every switch without asking first.
func controlList() string {
	var b strings.Builder
	for _, g := range controlGroups {
		fmt.Fprintf(&b, "\n%s:\n", g.name)
		for _, c := range g.list {
			fmt.Fprintf(&b, "%s (%s)", c.id, c.values())
			if !strings.EqualFold(strings.ReplaceAll(c.id, "_", " "), c.label) {
				fmt.Fprintf(&b, " = %s", c.label)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

var tools = []tool{
	{Name: "set_controls", Description: `Moves switches, levers and buttons in the cockpit of the FlyByWire A320. Several changes go into one call, they are done in order. ` +
		`The answer tells whether the aircraft really took each one. If a change needs the pilot's confirmation, ask the pilot, and only after a clear yes call again with confirmed = true. ` +
		`Not available on purpose: thrust levers, sidestick, fire handles and other guarded switches. Heading, speed, altitude, QNH and squawk are set with set_flight_targets.` + "\nControls and their values:\n" + controlList(),
		InputSchema: object(map[string]any{
			"changes": map[string]any{"type": "array", "description": "What to set, in this order.", "items": object(map[string]any{
				"control": text("Name of the control from the list, for example gear"), "value": text("One of its values, for example down. Buttons take press."),
			}, "control", "value")},
			"confirmed": map[string]any{"type": "boolean", "description": "Only true after the pilot was asked about exactly this change and said yes."},
		}, "changes"), run: (*assistant).setControls},
	{Name: "set_flight_targets", Description: `Sets speed, heading, altitude and vertical speed on the autopilot panel (FCU) of the FlyByWire A320, and QNH and squawk code. Give only what the pilot asked for. ` +
		`"managed" lets the aircraft follow the flight plan (knob pushed), a number is selected by the pilot (knob pulled).`,
		InputSchema: object(map[string]any{
			"speed":          text(`Knots such as "250", Mach such as "0.78", or "managed"`),
			"heading":        text(`Degrees such as "270", or "managed"`),
			"altitude":       text(`Feet such as "5000" or "38000" for flight level 380. Only turns the knob, unless altitude_mode says more.`),
			"altitude_mode":  map[string]any{"type": "string", "enum": []string{"set", "selected", "managed"}, "description": `set: only show the altitude (default). selected: climb or descend there now, open climb or descent (knob pulled). managed: climb or descend with the flight plan's constraints (knob pushed). Works without altitude too.`},
			"vertical_speed": text(`Feet per minute such as "-1500", or "level" to level off. If the panel shows TRK/FPA: flight path angle in degrees such as "-3".`),
			"qnh":            text(`"1013" hPa, "29.92" inHg or "standard". Sets both sides.`),
			"squawk":         text(`Four digits 0 to 7, for example "2000"`),
		}), run: (*assistant).setTargets},
	{Name: "get_flight_state", Description: `Where the FlyByWire A320 is and what it does right now: phase of flight, altitude, speed, heading, autopilot modes and targets, takeoff speeds, configuration, engines, fuel, wind, and the warnings on the ECAM. Use it for any question about the current flight. ` +
		`The calls "thrust set", "one hundred", "V one", "rotate", "positive climb" and so on are spoken by HomePit itself, never repeat them.`,
		InputSchema: object(map[string]any{}), Annotations: map[string]any{"readOnlyHint": true}, run: (*assistant).flightState},
	{Name: "read_controls", Description: `Reads the current position of switches and levers of the FlyByWire A320, with the names from set_controls. Without names it reads all of them, for example to check the cockpit setup.`,
		InputSchema: object(map[string]any{"controls": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": `Names, for example ["gear", "flaps"]. Leave out for all.`}}),
		Annotations: map[string]any{"readOnlyHint": true}, run: (*assistant).readControls},
}

// serve answers one JSON-RPC message. There are no sessions and no streams, so nothing has to be kept or ended.
func (a *assistant) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	local := r.Host == fmt.Sprintf("localhost:%d", a.s.port) || r.Host == fmt.Sprintf("127.0.0.1:%d", a.s.port)
	// Programs on this PC only. Every web page sends its origin with a POST, and none of them may work the cockpit.
	if !isLoopback(r) || !local || r.Header.Get("Origin") != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "only POST", http.StatusMethodNotAllowed)
		return
	}
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct{ Name string }
			Name            string         `json:"name"`
			Arguments       map[string]any `json:"arguments"`
		} `json:"params"`
	}
	reply := func(key string, value any) {
		id := m.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, key: value})
	}
	fault := func(code int, message string) { reply("error", map[string]any{"code": code, "message": message}) }
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<18)).Decode(&m); err != nil {
		m.ID = nil
		fault(-32700, "not a JSON-RPC message")
		return
	}
	if len(m.ID) == 0 || string(m.ID) == "null" { // a notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch m.Method {
	case "initialize":
		protocol := "2025-06-18"
		if slices.Contains([]string{"2025-11-25", "2025-03-26", "2024-11-05"}, m.Params.ProtocolVersion) {
			protocol = m.Params.ProtocolVersion
		}
		a.mu.Lock()
		if a.last.IsZero() {
			log.Printf("Sprachassistent angemeldet (%.40q)", m.Params.ClientInfo.Name)
		}
		a.last = time.Now()
		a.mu.Unlock()
		a.remember()
		reply("result", map[string]any{"protocolVersion": protocol, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": "flypad-remote", "title": "HomePit", "version": version}, "instructions": mcpInstructions})
	case "ping":
		reply("result", map[string]any{})
	case "tools/list":
		reply("result", map[string]any{"tools": tools})
	case "tools/call":
		i := slices.IndexFunc(tools, func(t tool) bool { return t.Name == m.Params.Name })
		if i < 0 {
			fault(-32602, "unknown tool "+m.Params.Name)
			return
		}
		a.mu.Lock()
		a.last = time.Now()
		a.mu.Unlock()
		a.remember()
		out, err := tools[i].run(a, m.Params.Arguments)
		if err != nil {
			out = err.Error()
		}
		if tools[i].Annotations == nil {
			log.Printf("Sprachassistent: %s", strings.ReplaceAll(out, "\n", " | "))
		}
		reply("result", map[string]any{"content": []any{map[string]any{"type": "text", "text": out}}, "isError": err != nil})
	default:
		fault(-32601, "unknown method")
	}
}

// Tools

func (c *control) vars() map[string]string {
	out := map[string]string{}
	if c.n != "" {
		out[c.n] = c.u
	}
	for _, p := range c.pos {
		if p.lamp != "" {
			out[p.lamp] = "number"
		}
	}
	for _, n := range c.also {
		out[n] = unitOf(n)
	}
	return out
}

func (a *assistant) open(vars map[string]string) (*simLink, error) {
	l, err := a.s.link()
	if err != nil {
		return nil, errNoFlight
	}
	if err := l.read(vars); err != nil {
		l.close()
		return nil, err
	}
	return l, nil
}

// confirmed tells whether the pilot may be meant to have said yes. A yes only counts for something that was asked before.
func (a *assistant) confirmed(what string, yes bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if at, ok := a.asked[what]; yes && ok && time.Since(at) < 2*time.Minute {
		delete(a.asked, what)
		return true
	}
	a.asked[what] = time.Now()
	return false
}

type change struct {
	c      *control
	target float64
	pos    *position
	name   string
}

func parseChanges(args map[string]any) ([]change, error) {
	list, _ := args["changes"].([]any)
	if len(list) == 0 {
		return nil, fmt.Errorf("changes is missing, for example [{\"control\": \"gear\", \"value\": \"down\"}]")
	}
	var out []change
	for _, e := range list {
		m, _ := e.(map[string]any)
		id, value := fmt.Sprint(m["control"]), fmt.Sprint(m["value"])
		c := findControl(id)
		if c == nil {
			return nil, fmt.Errorf("there is no control %q, nothing was changed. See the list in the tool description", id)
		}
		if c.pos == nil {
			v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(value), "%"), 64)
			if err != nil || !(v >= c.low && v <= c.high) {
				return nil, fmt.Errorf("%s takes %s, not %q. Nothing was changed", c.id, c.values(), value)
			}
			out = append(out, change{c: c, target: v, name: fmt.Sprintf("%g%s", v, c.unit)})
			continue
		}
		p := c.find(value)
		if p == nil {
			return nil, fmt.Errorf("%s takes %s, not %q. Nothing was changed", c.id, c.values(), value)
		}
		out = append(out, change{c, p.value, p, p.name})
	}
	return out, nil
}

func (a *assistant) setControls(args map[string]any) (string, error) {
	changes, err := parseChanges(args)
	if err != nil {
		return "", err
	}
	vars := map[string]string{}
	for _, ch := range changes {
		for n, u := range ch.c.vars() {
			vars[n] = u
		}
	}
	a.turn.Lock()
	defer a.turn.Unlock()
	l, err := a.open(vars)
	if err != nil {
		return "", err
	}
	defer l.close()
	var out []string
	bad := false
	for _, ch := range changes {
		line, ok := a.apply(l, ch, args["confirmed"] == true)
		bad = bad || !ok
		out = append(out, line)
	}
	if bad && len(changes) == 1 {
		return "", fmt.Errorf("%s", out[0])
	}
	return strings.Join(out, "\n"), nil
}

// hardware lists what home cockpits often have as a real lever or switch. Those send their place again and again.
var hardware = []string{"gear", "flaps", "speedbrake", "ground_spoilers", "parking_brake", "engine_mode", "engine_1_master", "engine_2_master"}

const noReason = "The reason is not known. Say so and do not guess one."

func (a *assistant) apply(l *simLink, ch change, yes bool) (string, bool) {
	c := ch.c
	now := func() float64 {
		v := l.get(c.n)
		if c.norm != nil {
			v = c.norm(v)
		}
		return v
	}
	there := func() bool {
		if c.pos == nil {
			return math.Abs(now()-ch.target) < 2
		}
		return math.Abs(now()-ch.target) < 0.05
	}
	lit := func() bool { return ch.pos != nil && ch.pos.lamp != "" && l.get(ch.pos.lamp) > 0.5 }
	if c.n != "" && there() || lit() {
		return fmt.Sprintf("%s: already %s", c.id, ch.name), true
	}
	if c.no != nil {
		if why := c.no(ch.target, l.get); why != "" {
			return fmt.Sprintf("%s: NOT done, %s", c.id, why), false
		}
	}
	if c.ask != nil {
		if why := c.ask(ch.target, l.get); why != "" && !a.confirmed(c.id+" "+ch.name, yes) {
			return fmt.Sprintf("%s: NOT done yet. Ask the pilot to confirm %s, because %s", c.id, ch.name, why), false
		}
	}
	steps := []step{set(c.n, c.u, ch.target)}
	if ch.pos != nil && ch.pos.press != nil {
		steps = ch.pos.press
	} else if c.put != nil {
		steps = c.put(ch.target, l.get)
	}
	if err := l.run(steps); err != nil {
		return fmt.Sprintf("%s: NOT done, %v", c.id, err), false
	}
	if c.n == "" {
		if ch.pos.lamp != "" && ch.pos.name != "press" && !l.until(2*time.Second, lit) {
			return fmt.Sprintf("%s: pressed %s, but the aircraft does not show it", c.id, ch.name), false
		}
		return fmt.Sprintf("%s: pressed%s", c.id, strings.TrimSuffix(" "+ch.name, " press")), true
	}
	if !l.until(max(c.slow, 2*time.Second), there) {
		why := noReason
		if slices.Contains(hardware, c.id) {
			why = "Probably a real lever or switch connected to the PC holds it there. Tell the pilot to move that one. Do not guess another reason."
		}
		return fmt.Sprintf("%s: the aircraft did NOT take it, still %s. %s", c.id, c.say(l.get(c.n)), why), false
	}
	return fmt.Sprintf("%s: now %s", c.id, ch.name), true
}

func (a *assistant) readControls(args map[string]any) (string, error) {
	var list []*control
	names, _ := args["controls"].([]any)
	for _, n := range names {
		c := findControl(fmt.Sprint(n))
		if c == nil {
			return "", fmt.Errorf("there is no control %q", n)
		}
		list = append(list, c)
	}
	if len(list) == 0 {
		for g := range controlGroups {
			for i := range controlGroups[g].list {
				list = append(list, &controlGroups[g].list[i])
			}
		}
	}
	vars := map[string]string{}
	for _, c := range list {
		for n, u := range c.vars() {
			vars[n] = u
		}
	}
	l, err := a.open(vars)
	if err != nil {
		return "", err
	}
	defer l.close()
	var out []string
	for _, c := range list {
		if c.n != "" {
			out = append(out, c.id+": "+c.say(l.get(c.n)))
			continue
		}
		for _, p := range c.pos {
			if p.lamp != "" && l.get(p.lamp) > 0.5 {
				out = append(out, c.id+": "+p.name)
			}
		}
	}
	if len(out) == 0 {
		return "This button has no position to read.", nil
	}
	return strings.Join(out, "\n"), nil
}

const fcu = "L:A32NX_FCU_AFS_DISPLAY_"

var targetVars = map[string]string{
	fcu + "SPD_MACH_VALUE": "number", fcu + "SPD_MACH_MANAGED": "bool", fcu + "SPD_MACH_DASHES": "bool", fcu + "MACH_MODE": "bool",
	fcu + "HDG_TRK_VALUE": "number", fcu + "HDG_TRK_MANAGED": "bool", fcu + "HDG_TRK_DASHES": "bool", fcu + "TRK_FPA_MODE": "bool",
	fcu + "ALT_VALUE": "number", fcu + "LVL_CH_MANAGED": "bool", fcu + "VS_FPA_VALUE": "number", fcu + "VS_FPA_DASHES": "bool",
	"L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE": "number", "L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE": "number", "L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE_MODE": "number",
	"L:A32NX_FCU_EFIS_R_DISPLAY_BARO_MODE": "number", "TRANSPONDER CODE:1": "Bco16",
	"L:A32NX_FMA_VERTICAL_MODE": "number", "L:A32NX_FMA_LATERAL_MODE": "number", airborne: "bool",
}

// plain takes numbers and texts alike, because assistants send both.
func plain(args map[string]any, name string) string {
	switch v := args[name].(type) {
	case string:
		return strings.ToLower(strings.TrimSpace(v))
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

var amount = regexp.MustCompile(`^(m|mach|fl)?\s*([+-]?[0-9][0-9.,]*)\s*(kt|kts|knots|ft|feet|fpm|ft/min|hpa|inhg|mb|degrees|°)?$`)

// numberIn reads "5,000 ft", "FL380" and "0.78".
func numberIn(text string) (float64, bool) {
	m := amount.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	digits := m[2]
	if regexp.MustCompile(`^[+-]?\d{1,3}(,\d{3})+$`).MatchString(digits) {
		digits = strings.ReplaceAll(digits, ",", "")
	}
	v, err := strconv.ParseFloat(strings.Replace(digits, ",", ".", 1), 64)
	if m[1] == "fl" {
		v *= 100
	}
	return v, err == nil
}

// target is one value that the pilot wants, checked before anything moves.
type target struct {
	name  string
	steps func(l *simLink) []step
	there func(l *simLink) bool
	now   func(l *simLink) string
}

func near(l *simLink, n string, v, within float64) bool { return math.Abs(l.get(n)-v) <= within }

func parseTargets(args map[string]any) ([]target, error) {
	var out []target
	wrong := func(name, value, want string) error {
		return fmt.Errorf("%s takes %s, not %q. Nothing was changed", name, want, value)
	}
	turn := step{wait: 200 * time.Millisecond} // the panel needs a moment between two moves of a knob
	push := func(knob, move string) step {
		s := key("A32NX.FCU_"+knob+"_"+move, 0)
		s.wait = turn.wait
		return s
	}

	if v := plain(args, "qnh"); v != "" {
		if v == "standard" || v == "std" {
			out = append(out, target{"QNH standard", func(*simLink) []step {
				return []step{key("A32NX.FCU_EFIS_L_BARO_PULL", 0), key("A32NX.FCU_EFIS_R_BARO_PULL", 0)}
			}, func(l *simLink) bool { return near(l, "L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE", 0, 0.1) }, sayBaro})
		} else {
			q, ok := numberIn(v)
			if ok && q >= 2200 && q <= 3250 { // 2992 without the point
				q /= 100
			}
			hpa := q
			if q < 50 {
				hpa = q * 33.8639
			}
			if !ok || hpa < 745 || hpa > 1100 {
				return nil, wrong("qnh", v, "745 to 1100 hPa, 22 to 32.48 inHg or standard")
			}
			out = append(out, target{"QNH " + v, func(l *simLink) []step {
				var steps []step
				for _, side := range []string{"L", "R"} {
					if near(l, "L:A32NX_FCU_EFIS_"+side+"_DISPLAY_BARO_MODE", 0, 0.1) {
						steps = append(steps, push("EFIS_"+side+"_BARO", "PUSH"))
					}
					steps = append(steps, key("A32NX.FCU_EFIS_"+side+"_BARO_SET", math.Round(hpa*16)))
				}
				return steps
			}, func(l *simLink) bool {
				shown := l.get("L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE")
				if shown < 50 {
					shown *= 33.8639
				}
				return l.get("L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE") > 0.5 && math.Abs(shown-hpa) < 1.1
			}, sayBaro})
		}
	}

	if v := plain(args, "squawk"); v != "" {
		if len(v) < 4 {
			v = strings.Repeat("0", 4-len(v)) + v // a number loses its zeros on the way
		}
		if !regexp.MustCompile(`^[0-7]{4}$`).MatchString(v) {
			return nil, wrong("squawk", v, "four digits from 0 to 7")
		}
		code, _ := strconv.ParseInt(v, 16, 32) // each digit takes four bits
		out = append(out, target{"squawk " + v, func(*simLink) []step { return []step{key("XPNDR_SET", float64(code))} },
			func(l *simLink) bool { return near(l, "TRANSPONDER CODE:1", float64(code), 0.1) },
			func(l *simLink) string { return fmt.Sprintf("%04x", int(l.get("TRANSPONDER CODE:1"))) }})
	}

	altitude, mode := plain(args, "altitude"), plain(args, "altitude_mode")
	if altitude != "" || mode == "selected" || mode == "managed" {
		var feet float64
		if altitude != "" {
			v, ok := numberIn(altitude)
			if feet = math.Round(v/100) * 100; !ok || feet < 100 || feet > 49000 {
				return nil, wrong("altitude", altitude, "100 to 49000 feet")
			}
		}
		move, name := map[string]string{"selected": "PULL", "managed": "PUSH"}[mode], ""
		if altitude != "" {
			name = fmt.Sprintf("altitude %.0f", feet)
		}
		if move != "" {
			name = strings.TrimSpace(name + ", knob " + strings.ToLower(move) + "ed")
			name = strings.TrimPrefix(name, ", ")
		}
		var before [2]float64
		out = append(out, target{name, func(l *simLink) []step {
			var steps []step
			before = [2]float64{l.get("L:A32NX_FMA_VERTICAL_MODE"), l.get(fcu + "ALT_VALUE")}
			if altitude != "" {
				s := key("A32NX.FCU_ALT_SET", feet)
				s.wait = turn.wait
				steps = append(steps, s)
			}
			if move != "" {
				steps = append(steps, push("ALT", move))
			}
			return steps
		}, func(l *simLink) bool {
			if altitude != "" && !near(l, fcu+"ALT_VALUE", feet, 1) {
				return false
			}
			// Pulled or pushed, the mode changes, unless it is the right one already or the aircraft is still on the ground.
			return move == "" || !inAir(l.get) || l.get("L:A32NX_FMA_VERTICAL_MODE") != before[0] || climbMode(before[0], move)
		}, func(l *simLink) string {
			return fmt.Sprintf("altitude %.0f, mode %s", l.get(fcu+"ALT_VALUE"), modeName(verticalModes, l.get("L:A32NX_FMA_VERTICAL_MODE")))
		}})
	}

	if v := plain(args, "heading"); v != "" {
		say := func(l *simLink) string {
			if l.get(fcu+"HDG_TRK_DASHES") > 0.5 {
				return "heading managed"
			}
			return fmt.Sprintf("heading %03.0f", l.get(fcu+"HDG_TRK_VALUE"))
		}
		if v == "managed" {
			out = append(out, target{"heading managed", func(*simLink) []step { return []step{push("HDG", "PUSH")} },
				func(l *simLink) bool { return l.get(fcu+"HDG_TRK_MANAGED") > 0.5 }, say})
		} else {
			d, ok := numberIn(v)
			if !ok || d < 0 || d > 360 {
				return nil, wrong("heading", v, "0 to 360 or managed")
			}
			d = math.Mod(math.Round(d), 360)
			out = append(out, target{fmt.Sprintf("heading %03.0f", d), func(*simLink) []step { return []step{push("HDG", "PULL"), key("A32NX.FCU_HDG_SET", d)} },
				func(l *simLink) bool {
					return near(l, fcu+"HDG_TRK_VALUE", d, 0.6) && l.get(fcu+"HDG_TRK_DASHES") < 0.5
				}, say})
		}
	}

	if v := plain(args, "speed"); v != "" {
		say := func(l *simLink) string {
			if l.get(fcu+"SPD_MACH_DASHES") > 0.5 {
				return "speed managed"
			}
			return fmt.Sprintf("speed %g", math.Round(l.get(fcu+"SPD_MACH_VALUE")*100)/100)
		}
		if v == "managed" {
			out = append(out, target{"speed managed", func(*simLink) []step { return []step{push("SPD", "PUSH")} },
				func(l *simLink) bool { return l.get(fcu+"SPD_MACH_MANAGED") > 0.5 }, say})
		} else {
			x, ok := numberIn(v)
			mach := x < 1
			if !ok || mach && x < 0.1 || !mach && (x < 100 || x > 399) {
				return nil, wrong("speed", v, "100 to 399 knots, Mach 0.10 to 0.99 or managed")
			}
			x = map[bool]float64{true: math.Round(x*100) / 100, false: math.Round(x)}[mach]
			out = append(out, target{"speed " + strconv.FormatFloat(x, 'f', -1, 64), func(l *simLink) []step {
				steps := []step{push("SPD", "PULL")}
				if (l.get(fcu+"MACH_MODE") > 0.5) != mach {
					steps = append(steps, push("SPD_MACH_TOGGLE", "PUSH"))
				}
				if mach {
					return append(steps, key("A32NX.FCU_SPD_SET", math.Round(x*100)))
				}
				return append(steps, key("A32NX.FCU_SPD_SET", x))
			}, func(l *simLink) bool {
				shown := l.get(fcu + "SPD_MACH_VALUE")
				return l.get(fcu+"SPD_MACH_DASHES") < 0.5 && (math.Abs(shown-x) < 0.006 || !mach && math.Abs(shown-x) < 0.6 || mach && math.Abs(shown/100-x) < 0.006)
			}, say})
		}
	}

	if v := plain(args, "vertical_speed"); v != "" {
		say := func(l *simLink) string { return fmt.Sprintf("vertical speed %g", l.get(fcu+"VS_FPA_VALUE")) }
		if v == "level" || v == "0" {
			out = append(out, target{"level off", func(*simLink) []step { return []step{push("VS", "PUSH")} }, func(l *simLink) bool { return near(l, fcu+"VS_FPA_VALUE", 0, 1) }, say})
		} else {
			x, ok := numberIn(v)
			angle := math.Abs(x) < 10
			if !ok || !angle && (math.Abs(x) < 100 || math.Abs(x) > 6000) {
				return nil, wrong("vertical_speed", v, "-6000 to 6000 feet per minute, an angle up to 9.9 degrees or level")
			}
			if !angle {
				x = math.Round(x/100) * 100
			}
			out = append(out, target{"vertical speed " + strconv.FormatFloat(x, 'f', -1, 64), func(l *simLink) []step {
				var steps []step
				if (l.get(fcu+"TRK_FPA_MODE") > 0.5) != angle {
					steps = append(steps, push("TRK_FPA_TOGGLE", "PUSH"))
				}
				steps = append(steps, push("VS", "PULL"))
				if angle {
					return append(steps, key("A32NX.FCU_VS_SET", math.Round(x*10)))
				}
				return append(steps, key("A32NX.FCU_VS_SET", x))
			}, func(l *simLink) bool {
				return l.get(fcu+"VS_FPA_DASHES") < 0.5 && (near(l, fcu+"VS_FPA_VALUE", x, 0.06) || angle && near(l, fcu+"VS_FPA_VALUE", x*10, 0.6))
			}, say})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nothing to set. Give at least one of speed, heading, altitude, vertical_speed, qnh, squawk")
	}
	return out, nil
}

func sayBaro(l *simLink) string {
	if l.get("L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE") < 0.5 {
		return "QNH standard"
	}
	return fmt.Sprintf("QNH %g", math.Round(l.get("L:A32NX_FCU_EFIS_L_DISPLAY_BARO_VALUE")*100)/100)
}

// climbMode tells whether the aircraft already follows the knob the way it was moved.
func climbMode(mode float64, move string) bool {
	if move == "PULL" {
		return mode == 12 || mode == 13
	}
	return mode == 22 || mode == 23
}

// fallsBack matches the targets that the flight control unit forgets before takeoff, seen in the real simulator.
var fallsBack = regexp.MustCompile(`^(speed|heading) [\d.]+$`)

func (a *assistant) setTargets(args map[string]any) (string, error) {
	list, err := parseTargets(args)
	if err != nil {
		return "", err
	}
	a.turn.Lock()
	defer a.turn.Unlock()
	l, err := a.open(targetVars)
	if err != nil {
		return "", err
	}
	defer l.close()
	var out []string
	good := 0
	for _, t := range list {
		if err := l.run(t.steps(l)); err != nil {
			return "", err
		}
		if l.until(2*time.Second, func() bool { return t.there(l) }) {
			good++
			line := t.name + ": set"
			if !inAir(l.get) && fallsBack.MatchString(t.name) {
				line += ", but on the ground it does not stay. The window goes back to dashes after about 10 seconds. Tell the pilot that, and offer to set it again after takeoff"
			}
			out = append(out, line)
		} else {
			out = append(out, fmt.Sprintf("%s: the aircraft did NOT take it, it shows %s. %s", t.name, t.now(l), noReason))
		}
	}
	if good == 0 {
		return "", fmt.Errorf("%s", strings.Join(out, "\n"))
	}
	return strings.Join(out, "\n"), nil
}

// The state of the flight

var verticalModes = map[int]string{0: "none", 10: "ALT", 11: "ALT*", 12: "OP CLB", 13: "OP DES", 14: "V/S", 15: "FPA", 20: "ALT CST", 21: "ALT CST*", 22: "CLB", 23: "DES", 24: "FINAL",
	30: "G/S*", 31: "G/S", 32: "LAND", 33: "FLARE", 34: "ROLL OUT", 40: "SRS", 41: "SRS GA", 50: "TCAS"}
var lateralModes = map[int]string{0: "none", 10: "HDG", 11: "TRACK", 20: "NAV", 30: "LOC*", 31: "LOC", 32: "LAND", 33: "FLARE", 34: "ROLL OUT", 40: "RWY", 41: "RWY TRK", 50: "GA TRK"}

func modeName(modes map[int]string, v float64) string {
	if n := modes[int(v)]; n != "" && !math.IsNaN(v) {
		return n
	}
	return "unknown"
}

var phases = []string{"", "electrical power on, at the gate", "engines started, taxi out", "takeoff roll", "takeoff roll above 80 knots", "just lifted off", "in flight", "final approach below 800 feet", "touchdown and landing roll", "landing roll below 80 knots, taxi in", "engines shut down"}

var warningLines = []string{"L:A32NX_Ewd_LOWER_LEFT_LINE_1", "L:A32NX_Ewd_LOWER_LEFT_LINE_2", "L:A32NX_Ewd_LOWER_LEFT_LINE_3", "L:A32NX_Ewd_LOWER_LEFT_LINE_4", "L:A32NX_Ewd_LOWER_LEFT_LINE_5", "L:A32NX_Ewd_LOWER_LEFT_LINE_6", "L:A32NX_Ewd_LOWER_LEFT_LINE_7"}

const adr = "L:A32NX_ADIRS_ADR_1_"

func stateVars() map[string]string {
	vars := map[string]string{
		"L:A32NX_FWC_FLIGHT_PHASE": "number", groundSpd: "knots", "VERTICAL SPEED": "feet per minute", "PLANE ALT ABOVE GROUND MINUS CG": "feet", "PLANE HEADING DEGREES MAGNETIC": "degree",
		airspeed: "number", adr + "ALTITUDE": "number", adr + "BARO_CORRECTED_ALTITUDE_1": "number", "AMBIENT WIND DIRECTION": "degree", "AMBIENT WIND VELOCITY": "knots", "AMBIENT TEMPERATURE": "celsius",
		"L:AIRLINER_V1_SPEED": "knots", "L:AIRLINER_VR_SPEED": "knots", "L:AIRLINER_V2_SPEED": "knots", "L:A32NX_TOTAL_FUEL_QUANTITY": "number",
		"L:A32NX_ENGINE_STATE:1": "number", "L:A32NX_ENGINE_STATE:2": "number", "L:A32NX_ENGINE_N1:1": "number", "L:A32NX_ENGINE_N1:2": "number", "L:A32NX_AUTOTHRUST_STATUS": "number",
	}
	for n, u := range targetVars {
		vars[n] = u
	}
	for _, n := range warningLines {
		vars[n] = "number"
	}
	for _, id := range stateControls {
		for n, u := range findControl(id).vars() {
			vars[n] = u
		}
	}
	return vars
}

var stateControls = []string{"gear", "flaps", "ground_spoilers", "speedbrake", "autobrake", "parking_brake", "autopilot_1", "autopilot_2", "loc", "approach", "seat_belts"}

func (a *assistant) flightState(map[string]any) (string, error) {
	l, err := a.open(stateVars())
	if err != nil {
		return "", err
	}
	defer l.close()
	get := l.get
	var out []string
	add := func(format string, v ...any) { out = append(out, fmt.Sprintf(format, v...)) }
	if p := get("L:A32NX_FWC_FLIGHT_PHASE"); p >= 1 && p <= 10 {
		add("Phase: %s", phases[int(p)])
	}
	if inAir(get) {
		alt := word(get(adr + "BARO_CORRECTED_ALTITUDE_1"))
		name := "Altitude"
		if get("L:A32NX_FCU_EFIS_L_DISPLAY_BARO_MODE") < 0.5 {
			alt, name = word(get(adr+"ALTITUDE")), "Altitude (standard pressure)"
		}
		if !math.IsNaN(alt) {
			add("%s: %.0f ft", name, alt)
		}
		add("Height above ground: %.0f ft", get("PLANE ALT ABOVE GROUND MINUS CG"))
		if cas := word(get(airspeed)); !math.IsNaN(cas) {
			add("Airspeed: %.0f kt", cas)
		}
		add("Vertical speed: %.0f ft/min", get("VERTICAL SPEED"))
	} else {
		add("On the ground")
	}
	add("Ground speed: %.0f kt, magnetic heading %03.0f", get(groundSpd), math.Mod(math.Round(get("PLANE HEADING DEGREES MAGNETIC")), 360))
	add("Wind: %03.0f degrees (true) %.0f kt, temperature %.0f C", get("AMBIENT WIND DIRECTION"), get("AMBIENT WIND VELOCITY"), get("AMBIENT TEMPERATURE"))
	for _, id := range stateControls {
		c := findControl(id)
		add("%s: %s", c.label, c.say(get(c.n)))
	}
	add("Autothrust: %s", modeName(map[int]string{0: "off", 1: "armed", 2: "active"}, get("L:A32NX_AUTOTHRUST_STATUS")))
	add("Active modes: vertical %s, lateral %s", modeName(verticalModes, get("L:A32NX_FMA_VERTICAL_MODE")), modeName(lateralModes, get("L:A32NX_FMA_LATERAL_MODE")))
	speed, heading := "managed", "managed"
	if get(fcu+"SPD_MACH_DASHES") < 0.5 {
		speed = fmt.Sprintf("%g", math.Round(get(fcu+"SPD_MACH_VALUE")*100)/100)
	}
	if get(fcu+"HDG_TRK_DASHES") < 0.5 {
		heading = fmt.Sprintf("%03.0f", get(fcu+"HDG_TRK_VALUE"))
	}
	add("Autopilot panel: speed %s, heading %s, altitude %.0f, %s", speed, heading, get(fcu+"ALT_VALUE"), sayBaro(l))
	if v1, vr, v2 := get("L:AIRLINER_V1_SPEED"), get("L:AIRLINER_VR_SPEED"), get("L:AIRLINER_V2_SPEED"); v1 > 0 || vr > 0 {
		add("Takeoff speeds: V1 %.0f, VR %.0f, V2 %.0f", v1, vr, v2)
	} else if !inAir(get) {
		add("Takeoff speeds: not entered in the MCDU")
	}
	engine := map[int]string{0: "off", 1: "running", 2: "starting", 3: "restarting", 4: "shutting down"}
	for i := 1; i <= 2; i++ {
		add("Engine %d: %s, N1 %.0f %%", i, modeName(engine, get(fmt.Sprintf("L:A32NX_ENGINE_STATE:%d", i))), get(fmt.Sprintf("L:A32NX_ENGINE_N1:%d", i)))
	}
	if fuel := get("L:A32NX_TOTAL_FUEL_QUANTITY"); fuel > 0 {
		add("Fuel on board: %.0f kg", fuel)
	}
	add("Squawk: %04x", int(max(0, get("TRANSPONDER CODE:1"))))
	texts := a.warnings()
	var red, amber []string
	for _, n := range warningLines {
		raw := texts[fmt.Sprintf("%09.0f", get(n))]
		plain := strings.Join(strings.Fields(codes.ReplaceAllString(raw, "")), " ")
		if strings.HasPrefix(raw, "\x1b<2m") {
			red = append(red, plain)
		} else if strings.HasPrefix(raw, "\x1b<4m") {
			amber = append(amber, plain)
		}
	}
	if len(red) > 0 {
		add("ECAM WARNINGS (red): %s", strings.Join(red, "; "))
	}
	if len(amber) > 0 {
		add("ECAM cautions (amber): %s", strings.Join(amber, "; "))
	}
	if len(red)+len(amber) == 0 && texts != nil {
		add("ECAM: no warnings")
	}
	return strings.Join(slices.DeleteFunc(out, func(s string) bool { return strings.Contains(s, "NaN") }), "\n"), nil
}

var (
	codes  = regexp.MustCompile(`\x1b(<\d|[4)'])?m`)
	quoted = `"((?:[^"\\]|\\.)*)"`
	groupT = regexp.MustCompile(`"([^"]+\$\d+)":\s*` + quoted)
	entryT = regexp.MustCompile(`\["(\d{9})",\s*\{\s*(?:group:\s*"([^"]+)",\s*)?text:\s*` + quoted)
	plainT = regexp.MustCompile(`"(\d{9})":\s*` + quoted)
	hexT   = regexp.MustCompile(`\\x([0-9a-fA-F]{2})`)
)

// warnings reads the texts of the ECAM from the installed aircraft, like web/alerts.js does.
func (a *assistant) warnings() map[string]string {
	a.s.mu.Lock()
	folder := a.s.folder
	a.s.mu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.from == folder && a.texts != nil || folder == "" {
		return a.texts
	}
	data, err := os.ReadFile(filepath.Join(folder, "html_ui/Pages/VCockpit/Instruments/A32NX/EWD/ewd.js"))
	if err != nil {
		return nil
	}
	a.from, a.texts = folder, warningTexts(string(data))
	return a.texts
}

func warningTexts(source string) map[string]string {
	text := func(s string) string {
		var out string
		s = strings.ReplaceAll(hexT.ReplaceAllString(s, `\u00$1`), `\'`, `'`)
		if json.Unmarshal([]byte(`"`+s+`"`), &out) != nil {
			return ""
		}
		return out
	}
	groups, texts := map[string]string{}, map[string]string{}
	for _, m := range groupT.FindAllStringSubmatch(source, -1) {
		groups[m[1]] = text(m[2])
	}
	for _, m := range entryT.FindAllStringSubmatch(source, -1) {
		texts[m[1]] = groups[m[2]] + text(m[3])
	}
	for _, m := range plainT.FindAllStringSubmatch(source, -1) { // older versions of the aircraft
		if _, ok := texts[m[1]]; !ok {
			texts[m[1]] = text(m[2])
		}
	}
	return texts
}

// Connecting Wingman AI

const wingmanServer = "flypad_remote"

// connectWingman enters this program in the Wingman AI on this PC and switches it on for the wingmen of the current profile.
func (a *assistant) connectWingman() (string, error) {
	client := http.Client{Timeout: 40 * time.Second} // Wingman AI connects at once, that takes a while
	ask := func(method, path string, query url.Values, body, into any) error {
		var in io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				return err
			}
			in = bytes.NewReader(data)
		}
		req, err := http.NewRequest(method, a.wingman+path+"?"+query.Encode(), in)
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("%s antwortet mit %d", path, res.StatusCode)
		}
		if into == nil {
			return nil
		}
		return json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(into)
	}
	var profiles struct {
		Current json.RawMessage `json:"current_config_dir"`
	}
	if err := ask("GET", "/configs", nil, nil, &profiles); err != nil {
		log.Printf("Wingman AI: %v", err)
		return "", fmt.Errorf("Wingman AI antwortet nicht. Starte es zuerst auf diesem PC und drück dann noch einmal.")
	}
	var profile struct{ Name string }
	if json.Unmarshal(profiles.Current, &profile) != nil || profile.Name == "" {
		return "", fmt.Errorf("Wingman AI hat gerade kein Profil geladen. Öffne dort zuerst dein Profil.")
	}
	entry := map[string]any{"name": wingmanServer, "display_name": "HomePit (FlyByWire A320)", "type": "http", "url": fmt.Sprintf("http://localhost:%d/mcp", a.s.port), "discoverable_by_default": false,
		"description":        "Works the cockpit of the FlyByWire A320 (A32NX) in Microsoft Flight Simulator: gear, flaps, lights, autopilot, heading, speed, altitude, QNH, squawk, engines, APU, overhead panel, ECAM. Reads the state of the flight and warnings. Use this for every request about the aircraft, before any other flight simulator skill.",
		"discovery_keywords": []string{"A320", "Airbus", "FlyByWire", "cockpit", "autopilot", "gear", "flaps", "lights", "flight simulator", "copilot"}}
	if err := ask("POST", "/mcp-servers", nil, entry, nil); err != nil {
		log.Printf("Wingman AI: %v", err)
		return "", fmt.Errorf("Wingman AI nimmt die Verbindung nicht an. Es braucht dafür Version 2.0 oder neuer.")
	}
	var files []json.RawMessage
	if err := ask("GET", "/config/wingmen", url.Values{"config_name": {profile.Name}}, nil, &files); err != nil {
		return "", fmt.Errorf("Eingetragen, aber die Wingmen waren nicht lesbar: %w", err)
	}
	var done []string
	for _, file := range files {
		var wingman struct{ Name string }
		if json.Unmarshal(file, &wingman) != nil {
			continue
		}
		err := ask("POST", "/wingman-mcps/toggle", url.Values{"mcp_name": {wingmanServer}, "enabled": {"true"}}, map[string]any{"config_dir": profiles.Current, "wingman_file": file}, nil)
		if err != nil {
			log.Printf("Wingman AI, %s: %v", wingman.Name, err)
			continue
		}
		done = append(done, wingman.Name)
	}
	if len(done) == 0 {
		return "", fmt.Errorf("Eingetragen, aber kein Wingman ließ sich verbinden. Schalte HomePit bei deinem Wingman unter MCP selbst ein.")
	}
	return fmt.Sprintf("Verbunden mit %s im Profil „%s“. Sag zum Beispiel: Fahrwerk raus.", strings.Join(done, ", "), profile.Name), nil
}

// state is what the settings page says about the assistant.
func (a *assistant) state() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case a.last.IsZero():
		if used := a.s.desk.get().Assistant; !used.IsZero() {
			day := "2.1."
			if a.s.lang() != "de" {
				day = "2006-01-02"
			}
			return "Eingerichtet, zuletzt benutzt am " + used.Format(day+" um 15:04") + " Uhr"
		}
		return ""
	case time.Since(a.last) < time.Minute:
		return "Verbunden, zuletzt benutzt gerade eben"
	}
	return "Verbunden, zuletzt benutzt um " + a.last.Format("15:04") + " Uhr"
}

// remember keeps for the next start that an assistant is set up. Not every call is worth a write.
func (a *assistant) remember() {
	if a.s.desk == nil || time.Since(a.s.desk.get().Assistant) < 10*time.Minute {
		return
	}
	if err := a.s.desk.change(func(c *settings) error { c.Assistant = time.Now(); return nil }); err != nil {
		log.Printf("Einstellungen: %v", err)
	}
}

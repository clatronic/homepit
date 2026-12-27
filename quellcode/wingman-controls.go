package main

// The switches and buttons that a voice assistant may work. Variables and events follow the cockpit model and FlyByWire's
// own aircraft presets (A32NX 2020.15.0), like web/overhead.js does.

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// step is one thing done to the aircraft. With two, the event takes a and b and goes through the key event interface.
type step struct {
	n, u string
	a, b float64
	two  bool
	wait time.Duration // before the next step
}

type position struct {
	name  string
	value float64
	lamp  string // for buttons: the light that shows that it is on already
	press []step
}

// reading gives the current value of a variable that the control names in also.
type reading func(n string) float64

type control struct {
	id, label string
	n, u      string
	pos       []position
	low, high float64 // a number instead of positions
	unit      string
	also      []string // further variables that norm, put or ask need, all without unit
	norm      func(v float64) float64
	put       func(v float64, get reading) []step
	ask       func(v float64, get reading) string // why the pilot has to say yes first
	no        func(v float64, get reading) string // why this does not go at all
	slow      time.Duration                       // how long the aircraft may take
}

const (
	airborne  = "SIM ON GROUND"
	airspeed  = "L:A32NX_ADIRS_ADR_1_COMPUTED_AIRSPEED"
	groundSpd = "GROUND VELOCITY"
)

var units = map[string]string{airborne: "bool", groundSpd: "knots"}

func unitOf(n string) string {
	if u := units[n]; u != "" {
		return u
	}
	return "number"
}

// word reads an ARINC 429 word. Without a valid value it is not a number.
func word(raw float64) float64 {
	if raw < 0 || math.IsNaN(raw) {
		return math.NaN()
	}
	bits := uint64(raw)
	if ssm := bits >> 32; ssm != 3 && ssm != 2 {
		return math.NaN()
	}
	return float64(math.Float32frombits(uint32(bits)))
}

func inAir(get reading) bool { return get(airborne) == 0 }

func set(n, u string, v float64) step { return step{n: n, u: u, a: v} }
func key(n string, v float64) step    { return step{n: "K:" + n, u: "number", a: v} }
func key2(n string, a, b float64) step {
	return step{n: n, a: a, b: b, two: true}
}
func hEvent(n string) []step {
	return []step{{n: "H:A32NX_ECP_" + n + "_PRESSED", u: "number", wait: 250 * time.Millisecond}, {n: "H:A32NX_ECP_" + n + "_RELEASED", u: "number"}}
}
func hold(n string) []step {
	return []step{{n: "L:" + n, u: "number", a: 1, wait: 400 * time.Millisecond}, {n: "L:" + n, u: "number"}}
}

func onOff(on, off float64) []position {
	return []position{{name: "on", value: on}, {name: "off", value: off}}
}

func names(first float64, list ...string) []position {
	var out []position
	for i, n := range list {
		out = append(out, position{name: n, value: first + float64(i)})
	}
	return out
}

// local is a control that is nothing but one variable of the aircraft.
func local(id, label, n string, pos []position) control {
	return control{id: id, label: label, n: "L:" + n, u: "number", pos: pos}
}

// careful has the pilot confirm the given position in flight.
func careful(c control, risky float64) control {
	c.also = append(c.also, airborne)
	c.ask = func(v float64, get reading) string {
		if v == risky && inAir(get) {
			return "the aircraft is in flight"
		}
		return ""
	}
	return c
}

// event is a control whose button only knows "push". It is pushed only if the light shows the other state.
func event(id, label, lamp, event string) control {
	c := local(id, label, lamp, onOff(1, 0))
	c.norm = truth
	c.put = func(float64, reading) []step { return []step{key(event, 0)} }
	return c
}

func truth(v float64) float64 {
	if v != 0 && !math.IsNaN(v) {
		return 1
	}
	return v
}

func button(id, label string, press []step) control {
	return control{id: id, label: label, pos: []position{{name: "press", press: press}}}
}

func light(id, label, n string, put func(v float64) []step) control {
	return control{id: id, label: label, n: n, u: "bool", pos: onOff(1, 0), norm: truth, put: func(v float64, _ reading) []step { return put(v) }}
}

// How fast the A320 may fly with each flap setting.
var flapLimit = [5]float64{0, 230, 200, 185, 177}

type controlGroup struct {
	name string
	list []control
}

var controlGroups = []controlGroup{
	{"Flight controls, gear and brakes", []control{
		{id: "gear", label: "Landing gear lever", n: "L:A32NX_GEAR_HANDLE_POSITION", u: "number", pos: []position{{name: "up", value: 0}, {name: "down", value: 1}}, also: []string{airborne, airspeed},
			put: func(v float64, _ reading) []step {
				if v == 1 {
					return []step{key("GEAR_DOWN", 0)}
				}
				return []step{key("GEAR_UP", 0)}
			},
			no: func(v float64, get reading) string {
				if v == 0 && !inAir(get) {
					return "the aircraft is on the ground"
				}
				return ""
			},
			ask: func(v float64, get reading) string {
				limit := 220.0
				if v == 1 {
					limit = 250
				}
				if cas := word(get(airspeed)); inAir(get) && cas > limit {
					return fmt.Sprintf("speed %.0f knots is above the gear limit of %.0f", cas, limit)
				}
				return ""
			}, slow: 4 * time.Second},
		{id: "flaps", label: "Flaps lever", n: "L:A32NX_FLAPS_HANDLE_INDEX", u: "number", pos: names(0, "0", "1", "2", "3", "full"), also: []string{airspeed},
			put: func(v float64, _ reading) []step {
				return []step{key([]string{"FLAPS_UP", "FLAPS_1", "FLAPS_2", "FLAPS_3", "FLAPS_DOWN"}[int(v)], 0)}
			},
			ask: func(v float64, get reading) string {
				if cas := word(get(airspeed)); v > 0 && cas > flapLimit[int(v)] {
					return fmt.Sprintf("speed %.0f knots is above the limit of %.0f for this setting", cas, flapLimit[int(v)])
				}
				return ""
			}},
		{id: "speedbrake", label: "Speedbrake lever, percent extended", n: "L:A32NX_SPOILERS_HANDLE_POSITION", u: "number", high: 100, unit: "%",
			norm: func(v float64) float64 { return math.Round(v * 100) },
			put:  func(v float64, _ reading) []step { return []step{key("SPOILERS_SET", math.Round(v/100*16384))} }},
		{id: "ground_spoilers", label: "Ground spoilers", n: "L:A32NX_SPOILERS_ARMED", u: "bool", pos: []position{{name: "armed", value: 1}, {name: "disarmed", value: 0}}, norm: truth,
			put: func(v float64, _ reading) []step { return []step{key("SPOILERS_ARM_SET", v)} }},
		{id: "parking_brake", label: "Parking brake", n: "L:A32NX_PARK_BRAKE_LEVER_POS", u: "bool", pos: onOff(1, 0), norm: truth, also: []string{airborne, groundSpd},
			put: func(v float64, _ reading) []step { return []step{key("PARKING_BRAKE_SET", v)} },
			ask: func(v float64, get reading) string {
				if v == 1 && inAir(get) {
					return "the aircraft is in flight"
				}
				if v == 1 && get(groundSpd) > 5 {
					return "the aircraft is still rolling"
				}
				return ""
			}},
		{id: "autobrake", label: "Autobrake", n: "L:A32NX_AUTOBRAKES_ARMED_MODE", u: "number", pos: names(0, "off", "low", "med", "max"),
			put: func(v float64, _ reading) []step {
				return []step{set("L:A32NX_AUTOBRAKES_ARMED_MODE_SET", "number", v)}
			}},
	}},
	{"Autopilot buttons", []control{
		event("autopilot_1", "Autopilot 1", "A32NX_FCU_AP_1_LIGHT_ON", "A32NX.FCU_AP_1_PUSH"),
		event("autopilot_2", "Autopilot 2", "A32NX_FCU_AP_2_LIGHT_ON", "A32NX.FCU_AP_2_PUSH"),
		event("autothrust", "Autothrust", "A32NX_FCU_ATHR_LIGHT_ON", "A32NX.FCU_ATHR_PUSH"),
		event("loc", "LOC button", "A32NX_FCU_LOC_LIGHT_ON", "A32NX.FCU_LOC_PUSH"),
		event("approach", "APPR button", "A32NX_FCU_APPR_LIGHT_ON", "A32NX.FCU_APPR_PUSH"),
		event("expedite", "EXPED button", "A32NX_FCU_EXPED_LIGHT_ON", "A32NX.FCU_EXPED_PUSH"),
		event("track_fpa", "TRK/FPA instead of HDG/V/S", "A32NX_FCU_AFS_DISPLAY_TRK_FPA_MODE", "A32NX.FCU_TRK_FPA_TOGGLE_PUSH"),
		event("flight_director_left", "Flight director captain", "A32NX_FCU_EFIS_L_FD_LIGHT_ON", "A32NX.FCU_EFIS_L_FD_PUSH"),
		event("flight_director_right", "Flight director first officer", "A32NX_FCU_EFIS_R_FD_LIGHT_ON", "A32NX.FCU_EFIS_R_FD_PUSH"),
	}},
	{"Displays", []control{
		event("ls_left", "LS button captain", "A32NX_FCU_EFIS_L_LS_LIGHT_ON", "A32NX.FCU_EFIS_L_LS_PUSH"),
		event("ls_right", "LS button first officer", "A32NX_FCU_EFIS_R_LS_LIGHT_ON", "A32NX.FCU_EFIS_R_LS_PUSH"),
		local("nd_mode_left", "ND mode captain", "A32NX_FCU_EFIS_L_EFIS_MODE", names(0, "rose_ils", "rose_vor", "rose_nav", "arc", "plan")),
		local("nd_mode_right", "ND mode first officer", "A32NX_FCU_EFIS_R_EFIS_MODE", names(0, "rose_ils", "rose_vor", "rose_nav", "arc", "plan")),
		local("nd_range_left", "ND range captain", "A32NX_FCU_EFIS_L_EFIS_RANGE", names(0, "10", "20", "40", "80", "160", "320")),
		local("nd_range_right", "ND range first officer", "A32NX_FCU_EFIS_R_EFIS_RANGE", names(0, "10", "20", "40", "80", "160", "320")),
		event("nd_constraints_left", "ND constraints captain", "A32NX_FCU_EFIS_L_CSTR_LIGHT_ON", "A32NX.FCU_EFIS_L_CSTR_PUSH"),
		event("nd_waypoints_left", "ND waypoints captain", "A32NX_FCU_EFIS_L_WPT_LIGHT_ON", "A32NX.FCU_EFIS_L_WPT_PUSH"),
		event("nd_vor_left", "ND VOR/DME captain", "A32NX_FCU_EFIS_L_VORD_LIGHT_ON", "A32NX.FCU_EFIS_L_VORD_PUSH"),
		event("nd_ndb_left", "ND NDB captain", "A32NX_FCU_EFIS_L_NDB_LIGHT_ON", "A32NX.FCU_EFIS_L_NDB_PUSH"),
		event("nd_airports_left", "ND airports captain", "A32NX_FCU_EFIS_L_ARPT_LIGHT_ON", "A32NX.FCU_EFIS_L_ARPT_PUSH"),
		local("terrain_left", "TERR ON ND captain", "A32NX_EFIS_TERR_L_ACTIVE", onOff(1, 0)),
		local("terrain_right", "TERR ON ND first officer", "A32NX_EFIS_TERR_R_ACTIVE", onOff(1, 0)),
		{id: "weather_radar", label: "Weather radar", n: "L:XMLVAR_A320_WeatherRadar_Sys", u: "number", pos: []position{{name: "on", value: 0}, {name: "off", value: 1}}},
		local("windshear_radar", "Predictive windshear (PWS)", "A32NX_SWITCH_RADAR_PWS_Position", []position{{name: "off", value: 0}, {name: "auto", value: 1}}),
		ecamPages(),
		button("ecam_clear", "ECAM CLR", hEvent("CLR_1")),
		button("ecam_recall", "ECAM RCL", hEvent("RCL")),
		button("ecam_emergency_cancel", "ECAM EMER CANC, silences a warning", hEvent("EMER_CANCEL")),
		button("takeoff_config_test", "T.O. CONFIG test", hEvent("TO_CONF_TEST")),
		button("master_warning", "MASTER WARN, acknowledge", hold("PUSH_AUTOPILOT_MASTERAWARN_L")),
		button("master_caution", "MASTER CAUT, acknowledge", hold("PUSH_AUTOPILOT_MASTERCAUT_L")),
	}},
	{"Engines and APU", []control{
		{id: "engine_mode", label: "Engine mode selector", n: "TURB ENG IGNITION SWITCH EX1:1", u: "enum", pos: names(0, "crank", "norm", "ignition"),
			put: func(v float64, _ reading) []step {
				return []step{key("TURBINE_IGNITION_SWITCH_SET1", v), key("TURBINE_IGNITION_SWITCH_SET2", v)}
			}},
		engineMaster(1), engineMaster(2),
		local("apu_master", "APU master switch", "A32NX_OVHD_APU_MASTER_SW_PB_IS_ON", onOff(1, 0)),
		{id: "apu_start", label: "APU START", pos: []position{{name: "press", lamp: "L:A32NX_OVHD_APU_START_PB_IS_AVAILABLE", press: []step{set("L:A32NX_OVHD_APU_START_PB_IS_ON", "number", 1)}}}, also: []string{"L:A32NX_OVHD_APU_MASTER_SW_PB_IS_ON"},
			no: func(_ float64, get reading) string {
				if get("L:A32NX_OVHD_APU_MASTER_SW_PB_IS_ON") == 0 {
					return "the APU master switch is off"
				}
				return ""
			}},
		local("apu_bleed", "APU bleed", "A32NX_OVHD_PNEU_APU_BLEED_PB_IS_ON", onOff(1, 0)),
	}},
	{"Lights and signs", []control{
		light("beacon", "Beacon", "LIGHT BEACON", func(v float64) []step { return []step{key("BEACON_LIGHTS_SET", v)} }),
		{id: "strobe", label: "Strobe lights", n: "L:LIGHTING_STROBE_0", u: "number", pos: names(0, "on", "auto", "off"), put: func(v float64, _ reading) []step {
			// The cockpit switch only follows if the lights go off first. FlyByWire's own presets do the same.
			out := []step{set("L:STROBE_0_AUTO", "number", 0), {n: "K:STROBES_OFF", u: "number", wait: 200 * time.Millisecond}}
			if v == 2 {
				return out
			}
			return append(out, set("L:STROBE_0_AUTO", "number", v), key("STROBES_ON", 0))
		}},
		{id: "nav_logo_lights", label: "NAV & LOGO lights", n: "L:A32NX_LIGHTS_NAV_LOGO", u: "number", pos: []position{{name: "off", value: 0}, {name: "1", value: 1}, {name: "2", value: 2}}, put: func(v float64, _ reading) []step {
			on := func(ok bool) float64 {
				if ok {
					return 1
				}
				return 0
			}
			out := []step{set("L:A32NX_LIGHTS_NAV_LOGO", "number", v), key2("LOGO_LIGHTS_SET", on(v > 0), 0)}
			for i := 1.0; i <= 6; i++ { // lights 1 to 3 belong to system 1, 4 to 6 to system 2
				out = append(out, key2("NAV_LIGHTS_SET", on(i <= 3 && v == 1 || i > 3 && v == 2), i))
			}
			return out
		}},
		light("wing_lights", "Wing lights", "LIGHT WING:0", func(v float64) []step { return []step{key2("WING_LIGHTS_SET", v, 0), key2("WING_LIGHTS_SET", v, 1)} }),
		light("runway_turnoff_lights", "Runway turnoff lights", "LIGHT TAXI:2", func(v float64) []step {
			return []step{set("A:LIGHT TAXI:2", "bool", v), set("A:LIGHT TAXI:3", "bool", v)}
		}),
		landingLight("landing_light_left", "Landing light left", 2),
		landingLight("landing_light_right", "Landing light right", 3),
		{id: "nose_light", label: "Nose light", n: "L:LIGHTING_LANDING_1", u: "number", pos: names(0, "takeoff", "taxi", "off"), put: func(v float64, _ reading) []step {
			return []step{landingSwitch(1, v)}
		}},
		{id: "seat_belts", label: "Seat belt signs", n: "CABIN SEATBELTS ALERT SWITCH", u: "bool", pos: onOff(1, 0), norm: truth, put: func(float64, reading) []step { return []step{key("CABIN_SEATBELTS_ALERT_SWITCH_TOGGLE", 1)} }},
		local("no_smoking", "No smoking signs", "XMLVAR_SWITCH_OVHD_INTLT_NOSMOKING_Position", names(0, "on", "auto", "off")),
		local("emergency_exit_lights", "Emergency exit lights", "XMLVAR_SWITCH_OVHD_INTLT_EMEREXIT_Position", names(0, "on", "arm", "off")),
	}},
	{"Electrics", []control{
		careful(local("battery_1", "Battery 1", "A32NX_OVHD_ELEC_BAT_1_PB_IS_AUTO", onOff(1, 0)), 0),
		careful(local("battery_2", "Battery 2", "A32NX_OVHD_ELEC_BAT_2_PB_IS_AUTO", onOff(1, 0)), 0),
		{id: "external_power", label: "External power", n: "L:A32NX_OVHD_ELEC_EXT_PWR_PB_IS_ON", u: "number", pos: onOff(1, 0), also: []string{"L:A32NX_EXT_PWR_AVAIL:1"},
			no: func(v float64, get reading) string {
				if v == 1 && get("L:A32NX_EXT_PWR_AVAIL:1") == 0 {
					return "no external power is available, it has to be requested in the flyPad first"
				}
				return ""
			}},
		careful(light("generator_1", "Generator 1", "GENERAL ENG MASTER ALTERNATOR:1", func(float64) []step { return []step{key("TOGGLE_ALTERNATOR1", 0)} }), 0),
		careful(light("generator_2", "Generator 2", "GENERAL ENG MASTER ALTERNATOR:2", func(float64) []step { return []step{key("TOGGLE_ALTERNATOR2", 0)} }), 0),
		light("apu_generator", "APU generator", "APU GENERATOR SWITCH:1", func(float64) []step { return []step{key("APU_GENERATOR_SWITCH_TOGGLE", 1)} }),
	}},
	{"Air conditioning, bleed and anti-ice", []control{
		careful(local("pack_1", "Pack 1", "A32NX_OVHD_COND_PACK_1_PB_IS_ON", onOff(1, 0)), 0),
		careful(local("pack_2", "Pack 2", "A32NX_OVHD_COND_PACK_2_PB_IS_ON", onOff(1, 0)), 0),
		local("pack_flow", "Pack flow", "A32NX_KNOB_OVHD_AIRCOND_PACKFLOW_Position", names(0, "low", "norm", "high")),
		local("cross_bleed", "Cross bleed", "A32NX_KNOB_OVHD_AIRCOND_XBLEED_Position", names(0, "shut", "auto", "open")),
		careful(local("engine_1_bleed", "Engine 1 bleed", "A32NX_OVHD_PNEU_ENG_1_BLEED_PB_IS_AUTO", onOff(1, 0)), 0),
		careful(local("engine_2_bleed", "Engine 2 bleed", "A32NX_OVHD_PNEU_ENG_2_BLEED_PB_IS_AUTO", onOff(1, 0)), 0),
		local("engine_1_anti_ice", "Engine 1 anti-ice", "A32NX_BUTTON_OVHD_ANTI_ICE_ENG_1_POSITION", onOff(1, 0)),
		local("engine_2_anti_ice", "Engine 2 anti-ice", "A32NX_BUTTON_OVHD_ANTI_ICE_ENG_2_POSITION", onOff(1, 0)),
		{id: "wing_anti_ice", label: "Wing anti-ice", n: "L:A32NX_PNEU_WING_ANTI_ICE_SYSTEM_SELECTED", u: "number", pos: onOff(1, 0), also: []string{"L:A32NX_BUTTON_OVHD_ANTI_ICE_WING_POSITION"},
			put: func(_ float64, get reading) []step {
				return []step{set("L:A32NX_BUTTON_OVHD_ANTI_ICE_WING_POSITION", "number", 1-truth(get("L:A32NX_BUTTON_OVHD_ANTI_ICE_WING_POSITION")))}
			}},
		local("probe_window_heat", "Probe and window heat", "A32NX_MAN_PITOT_HEAT", []position{{name: "on", value: 1}, {name: "auto", value: 0}}),
	}},
	{"Hydraulics and fuel", []control{
		careful(local("green_engine_pump", "Green hydraulic pump, engine 1", "A32NX_OVHD_HYD_ENG_1_PUMP_PB_IS_AUTO", onOff(1, 0)), 0),
		careful(local("yellow_engine_pump", "Yellow hydraulic pump, engine 2", "A32NX_OVHD_HYD_ENG_2_PUMP_PB_IS_AUTO", onOff(1, 0)), 0),
		careful(local("blue_electric_pump", "Blue electric hydraulic pump", "A32NX_OVHD_HYD_EPUMPB_PB_IS_AUTO", onOff(1, 0)), 0),
		local("yellow_electric_pump", "Yellow electric hydraulic pump", "A32NX_OVHD_HYD_EPUMPY_PB_IS_AUTO", onOff(0, 1)),
		careful(local("ptu", "Hydraulic PTU", "A32NX_OVHD_HYD_PTU_PB_IS_AUTO", onOff(1, 0)), 0),
		fuelPump("fuel_pump_left_1", "Fuel pump left tank 1", 2), fuelPump("fuel_pump_left_2", "Fuel pump left tank 2", 5),
		fuelPump("fuel_pump_right_1", "Fuel pump right tank 1", 3), fuelPump("fuel_pump_right_2", "Fuel pump right tank 2", 6),
		careful(fuelValve("fuel_center_left", "Center tank transfer left", 9), 0), careful(fuelValve("fuel_center_right", "Center tank transfer right", 10), 0),
		fuelValve("fuel_crossfeed", "Fuel crossfeed", 3),
	}},
	{"Navigation, oxygen, radio and cabin", []control{
		careful(local("adirs_1", "ADIRS IR 1", "A32NX_OVHD_ADIRS_IR_1_MODE_SELECTOR_KNOB", names(0, "off", "nav", "att")), 0),
		careful(local("adirs_2", "ADIRS IR 2", "A32NX_OVHD_ADIRS_IR_2_MODE_SELECTOR_KNOB", names(0, "off", "nav", "att")), 0),
		careful(local("adirs_3", "ADIRS IR 3", "A32NX_OVHD_ADIRS_IR_3_MODE_SELECTOR_KNOB", names(0, "off", "nav", "att")), 0),
		local("crew_oxygen", "Crew oxygen supply", "PUSH_OVHD_OXYGEN_CREW", onOff(0, 1)), // the variable is 1 while the button shows OFF
		local("transponder", "Transponder mode", "A32NX_TRANSPONDER_MODE", names(0, "standby", "auto", "on")),
		local("altitude_reporting", "Transponder altitude reporting", "A32NX_SWITCH_ATC_ALT", onOff(1, 0)),
		local("tcas", "TCAS mode", "A32NX_SWITCH_TCAS_Position", names(0, "standby", "ta", "ta_ra")),
		local("tcas_traffic", "TCAS traffic display", "A32NX_SWITCH_TCAS_Traffic_Position", names(0, "threat", "all", "above", "below")),
		button("transponder_ident", "Transponder IDENT", []step{key("XPNDR_IDENT_ON", 0)}),
		button("call_forward_cabin", "Call the forward cabin crew", hold("PUSH_OVHD_CALLS_FWD")),
		button("call_all_cabin", "Call all cabin crew", hold("PUSH_OVHD_CALLS_ALL")),
	}},
}

func ecamPages() control {
	c := control{id: "ecam_page", label: "ECAM system page"}
	for _, p := range [][2]string{{"engine", "ENG"}, {"bleed", "BLEED"}, {"pressure", "PRESS"}, {"electric", "ELEC"}, {"hydraulic", "HYD"}, {"fuel", "FUEL"}, {"apu", "APU"},
		{"air_condition", "COND"}, {"door", "DOOR"}, {"wheel", "BRAKES"}, {"flight_control", "FLT_CTL"}, {"status", "STS"}} {
		c.pos = append(c.pos, position{name: p[0], lamp: "L:A32NX_ECP_LIGHT_" + p[1], press: hEvent(p[1])})
	}
	return c
}

func engineMaster(i int) control {
	state := fmt.Sprintf("L:A32NX_ENGINE_STATE:%d", i)
	return control{id: fmt.Sprintf("engine_%d_master", i), label: fmt.Sprintf("Engine %d master switch", i), n: fmt.Sprintf("FUELSYSTEM VALVE SWITCH:%d", i), u: "bool", pos: onOff(1, 0), norm: truth,
		also: []string{state, airborne},
		put: func(v float64, _ reading) []step {
			if v == 1 {
				return []step{key("FUELSYSTEM_VALVE_OPEN", float64(i))}
			}
			return []step{key("FUELSYSTEM_VALVE_CLOSE", float64(i))}
		},
		ask: func(v float64, get reading) string {
			if v == 0 && get(state) != 0 {
				if inAir(get) {
					return fmt.Sprintf("this SHUTS DOWN engine %d IN FLIGHT", i)
				}
				return fmt.Sprintf("this shuts down running engine %d", i)
			}
			return ""
		}}
}

// landingSwitch moves the cockpit's own switch: 1 nose, 2 left, 3 right. The key events would move all three at once.
func landingSwitch(i int, v float64) step {
	return set(fmt.Sprintf("B:LIGHTING_LANDING_%d_Set", i), "number", v)
}

func landingLight(id, label string, i int) control {
	n := fmt.Sprintf("L:LIGHTING_LANDING_%d", i)
	return control{id: id, label: label, n: n, u: "number", pos: names(0, "on", "off", "retract"), put: func(v float64, _ reading) []step {
		return []step{landingSwitch(i, v)}
	}}
}

func fuelPump(id, label string, i int) control {
	c := control{id: id, label: label, n: fmt.Sprintf("FUELSYSTEM PUMP SWITCH:%d", i), u: "enum", pos: onOff(1, 0), norm: truth, put: func(v float64, _ reading) []step {
		if v == 1 {
			return []step{key("FUELSYSTEM_PUMP_ON", float64(i))}
		}
		return []step{key("FUELSYSTEM_PUMP_OFF", float64(i))}
	}}
	return careful(c, 0)
}

func fuelValve(id, label string, i int) control {
	return control{id: id, label: label, n: fmt.Sprintf("FUELSYSTEM VALVE SWITCH:%d", i), u: "enum", pos: onOff(1, 0), norm: truth, put: func(v float64, _ reading) []step {
		if v == 1 {
			return []step{key("FUELSYSTEM_VALVE_OPEN", float64(i))}
		}
		return []step{key("FUELSYSTEM_VALVE_CLOSE", float64(i))}
	}}
}

func findControl(id string) *control {
	id = strings.ToLower(strings.TrimSpace(id))
	for g := range controlGroups {
		for i := range controlGroups[g].list {
			if controlGroups[g].list[i].id == id {
				return &controlGroups[g].list[i]
			}
		}
	}
	return nil
}

// values says what the control takes, for the assistant.
func (c *control) values() string {
	if c.pos == nil {
		return fmt.Sprintf("%g to %g", c.low, c.high)
	}
	var out []string
	for _, p := range c.pos {
		out = append(out, p.name)
	}
	return strings.Join(out, ", ")
}

var plainValue = strings.NewReplacer(" ", "", "_", "", "-", "", "/", "", "%", "", "°", "", "config", "", "conf", "", "flaps", "")

// Other words an assistant may use for the same position.
var sameValue = map[string][]string{
	"on": {"true", "yes"}, "off": {"false", "no", "0"}, "full": {"4"}, "0": {"up", "zero", "retracted", "clean"}, "press": {"on", "true", "push", "1"}, "armed": {"on", "arm", "true"}, "disarmed": {"off", "disarm", "false"},
	"med": {"medium"}, "low": {"lo"}, "ignition": {"start", "ignstart"}, "norm": {"normal"}, "takeoff": {"to"}, "standby": {"stby"}, "tara": {"on", "auto"}, "electric": {"elec"}, "hydraulic": {"hyd"},
	"engine": {"eng", "engines"}, "pressure": {"press"}, "aircondition": {"cond"}, "flightcontrol": {"fctl", "fltctl"}, "wheel": {"wheels", "brakes"}, "door": {"doors"}, "status": {"sts"}, "above": {"abv"}, "below": {"blw"}, "arm": {"armed"},
}

func (c *control) find(value string) *position {
	want := plainValue.Replace(strings.ToLower(strings.TrimSpace(value)))
	for i := range c.pos {
		if plainValue.Replace(c.pos[i].name) == want {
			return &c.pos[i]
		}
	}
	for i := range c.pos {
		for _, other := range sameValue[plainValue.Replace(c.pos[i].name)] {
			if other == want {
				return &c.pos[i]
			}
		}
	}
	return nil
}

// say names the current state.
func (c *control) say(v float64) string {
	if math.IsNaN(v) {
		return "unknown"
	}
	if c.norm != nil {
		v = c.norm(v)
	}
	for _, p := range c.pos {
		if math.Abs(p.value-v) < 0.05 {
			return p.name
		}
	}
	if c.pos != nil {
		return "in between"
	}
	return fmt.Sprintf("%.0f%s", v, c.unit)
}

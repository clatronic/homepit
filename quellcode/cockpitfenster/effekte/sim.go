// Package effekte holds what makes the glass and the frame of the cockpit windows look real: the light of the cockpit at night,
// flashes, reflections, ice and mist, dirt, and the shaking in rough air. It knows nothing of Windows and nothing of the
// connection to the simulator.
// SPDX-License-Identifier: GPL-3.0
package effekte

// Vars are the values that the effects need, as name and unit, the way simVars in sim.go lists them.
var Vars = [][2]string{
	{"WINDSHIELD DEICE SWITCH", "Bool"}, // the A32NX sets it with PROBE/WINDOW HEAT and with a running engine
	{"TOTAL AIR TEMPERATURE", "celsius"},
	{"STRUCTURAL ICE PCT", "percent over 100"},
	{"AMBIENT IN CLOUD", "Bool"},
	{"AMBIENT VISIBILITY", "meters"},
	{"SIM ON GROUND", "Bool"},
	{"G FORCE", "GForce"},
	{"PLANE TOUCHDOWN NORMAL VELOCITY", "feet per second"},
	{"L:LIGHTING_STROBE_0", "number"},              // 0 on, 1 automatic, 2 off
	{"LIGHT POTENTIOMETER:83", "percent over 100"}, // flood light of the main panel
	{"LIGHT POTENTIOMETER:85", "percent over 100"}, // its labels
	{"LIGHT POTENTIOMETER:88", "percent over 100"}, // the captain's PFD
	{"LIGHT POTENTIOMETER:89", "percent over 100"}, // and ND
	{"LIGHT CABIN:1", "Bool"},                      // dome light
	{"LIGHT POTENTIOMETER:7", "percent over 100"},
	{"L:A32NX_ELEC_AC_ESS_BUS_IS_POWERED", "Bool"},
	{"L:A32NX_ELEC_DC_ESS_BUS_IS_POWERED", "Bool"},
}

// A Sim is what the simulator says. Rain is 0 when dry and 1 in a good shower.
type Sim struct {
	On, Heat, Cloud, Ground, Strobe bool
	Air, Ice, See, G, Touch, Rain   float64
	Panel, Screens, Dome            float64 // brightness of the lights in the cockpit, 0 to 1
}

// Read takes the values by their names.
func Read(on bool, v map[string]float64, rain float64) Sim {
	if _, ok := v["TOTAL AIR TEMPERATURE"]; !ok {
		on = false
	}
	s := Sim{On: on, Heat: v["WINDSHIELD DEICE SWITCH"] != 0, Cloud: v["AMBIENT IN CLOUD"] != 0, Ground: v["SIM ON GROUND"] != 0,
		Air: v["TOTAL AIR TEMPERATURE"], Ice: v["STRUCTURAL ICE PCT"], See: v["AMBIENT VISIBILITY"], G: v["G FORCE"],
		Touch: v["PLANE TOUCHDOWN NORMAL VELOCITY"], Rain: rain}
	lever := v["L:LIGHTING_STROBE_0"]
	s.Strobe = on && (lever == 0 || lever == 1 && !s.Ground)
	if v["L:A32NX_ELEC_DC_ESS_BUS_IS_POWERED"] != 0 {
		s.Panel = part(.75*v["LIGHT POTENTIOMETER:83"] + .25*v["LIGHT POTENTIOMETER:85"])
		s.Dome = part(v["LIGHT CABIN:1"] * v["LIGHT POTENTIOMETER:7"])
	}
	if v["L:A32NX_ELEC_AC_ESS_BUS_IS_POWERED"] != 0 {
		s.Screens = part((v["LIGHT POTENTIOMETER:88"] + v["LIGHT POTENTIOMETER:89"]) / 2)
	}
	return s
}

func part(v float64) float64 { return min(max(v, 0), 1) }

// A Color is blue, green, red from 0 to 1.
type Color = [3]float64

func scale(c Color, k float64) Color { return Color{c[0] * k, c[1] * k, c[2] * k} }
func sum(a, b Color) Color           { return Color{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

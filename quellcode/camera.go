package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// More cameras for a home cockpit: ahead without the panel, and out of the cabin windows.
const cameraFile = "SimObjects/AirPlanes/FlyByWire_A320_NEO/cameras.cfg"

// The positions are metres right of, above and ahead of the eyepoint in cameras.cfg, worked out with the aircraft's model
// of v2020.15.0. "glass" sits just behind the captain's window, because the simulator draws the raindrops on the glass.
// "free" is ahead of the nose. The pilot's own eye is at -0.045, 0.77, -2.274. The passengers look from just outside the
// cabin wall, because the model has no cabin behind its windows. The right side mirrors the left one. The middle of the
// aircraft is at 0.525, where the post between the front windows is always in the picture unless the camera is ahead of it.
//
// The height of the picture follows the zoom and a wider monitor only adds to the sides. So a widescreen gets a smaller zoom
// value, which is a narrower view, or its edges would look stretched.
//
// "multi" is for two or three monitors side by side. The simulator turns the outer pictures away from the middle one, which
// only lines up when the camera looks level. monitors.go works out their zoom and the turn once the pilot has described the
// monitors. Behind the glass they stand a little further back, so that the front windows fill the middle monitor and the side
// windows fall on the outer ones, and high enough to keep the instruments out of the picture.
//
// The simulator finds a camera by its place among the instrument views, perhaps sorted by name. These names come last and
// in this order either way. sim/agent.js and web/camera.js know the cameras by their id.
var extraCameras = []struct{ id, name, position, angles, zoom string }{
	{"glass-wide", "Sicht 01 Scheibe Widescreen", "-0.045, 0.80, -1.95", "0, 0, 0", "0.32"},
	{"free-wide", "Sicht 02 Frei Widescreen", "-0.045, 0.80, 0.30", "0, 0, 0", "0.32"},
	{"glass-std", "Sicht 03 Scheibe 16zu9", "-0.045, 0.80, -1.95", "0, 0, 0", "0.37"},
	{"free-std", "Sicht 04 Frei 16zu9", "-0.045, 0.80, 0.30", "0, 0, 0", "0.37"},
	{"front-left", "Sicht 05 Links vor dem Triebwerk", "-1.505, 0.72, -5.83", "0, 0, -115", "0.37"},
	{"wing-left", "Sicht 06 Links am Triebwerk", "-1.505, 0.72, -14.83", "0, 0, -80", "0.37"},
	{"tail-left", "Sicht 07 Links hinter der Tragflaeche", "-1.505, 0.72, -22.33", "0, 0, -62", "0.37"},
	{"front-right", "Sicht 08 Rechts vor dem Triebwerk", "2.555, 0.72, -5.83", "0, 0, 115", "0.37"},
	{"wing-right", "Sicht 09 Rechts am Triebwerk", "2.555, 0.72, -14.83", "0, 0, 80", "0.37"},
	{"tail-right", "Sicht 10 Rechts hinter der Tragflaeche", "2.555, 0.72, -22.33", "0, 0, 62", "0.37"},
	{"glassmid-wide", "Sicht 11 Scheibe Mitte Widescreen", "0.525, 0.79, -1.88", "0, 0, 0", "0.32"},
	{"freemid-wide", "Sicht 12 Frei Mitte Widescreen", "0.525, 0.80, 0.30", "0, 0, 0", "0.32"},
	{"glassmid-std", "Sicht 13 Scheibe Mitte 16zu9", "0.525, 0.79, -1.88", "0, 0, 0", "0.37"},
	{"freemid-std", "Sicht 14 Frei Mitte 16zu9", "0.525, 0.80, 0.30", "0, 0, 0", "0.37"},
	{"cockpitmid", "Sicht 15 Cockpit Mitte", "0.525, 0.77, -2.60", "-8, 0, 0", "0.5"},
	{"glass-multi", "Sicht 16 Scheibe Monitore", "0.040, 0.82, -2.15", "0, 0, 0", "0.32"},
	{"free-multi", "Sicht 17 Frei Monitore", "-0.045, 0.80, 0.30", "0, 0, 0", "0.32"},
	{"cockpit-multi", "Sicht 18 Cockpit Monitore", "-0.045, 0.76, -2.22", "0, 0, 0", "0.32"},
	{"glassmid-multi", "Sicht 19 Scheibe Mitte Monitore", "0.525, 0.84, -2.13", "0, 0, 0", "0.32"},
	{"freemid-multi", "Sicht 20 Frei Mitte Monitore", "0.525, 0.80, 0.30", "0, 0, 0", "0.32"},
	{"cockpitmid-multi", "Sicht 21 Cockpit Mitte Monitore", "0.525, 0.68, -2.50", "0, 0, 0", "0.32"},
	{"freefo-multi", "Sicht 22 Frei Copilot Monitore", "1.095, 0.80, 0.30", "0, 0, 0", "0.32"},
	{"glassfo-multi", "Sicht 23 Scheibe Copilot Monitore", "1.010, 0.82, -2.15", "0, 0, 0", "0.32"},
	{"cockpitfo-multi", "Sicht 24 Cockpit Copilot Monitore", "1.095, 0.76, -2.22", "0, 0, 0", "0.32"},
	// The aircraft vanishes for these, see bare.go. They stay the last ones.
	{"seat-free", "Sicht 25 Sitz frei", "-0.045, 0.77, -2.274", "0, 0, 0", "0.32"},
	{"seatmid-free", "Sicht 26 Sitz Mitte frei", "0.525, 0.77, -2.274", "0, 0, 0", "0.32"},
	{"seatfo-free", "Sicht 27 Sitz Copilot frei", "1.095, 0.77, -2.274", "0, 0, 0", "0.32"},
}

const usualZoom = "0.32" // of the cameras for several monitors

// cameraIDs lists the cameras in the order of their places. Those on the seats, the last ones, are only named if
// the aircraft vanishes for them.
func cameraIDs(seat bool) string {
	var ids []string
	for _, c := range extraCameras {
		if !onSeat(c.id) || seat {
			ids = append(ids, c.id)
		}
	}
	return strings.Join(ids, ",")
}

const cameraEntry = `
[CAMERADEFINITION.%d]
Title = "zz flyPad Remote %02d"
Guid = "{6B0C3C1E-52C7-4B0B-9F0E-7A1D2A6E4F%02X}"
Description = ""
Origin = "Virtual Cockpit"
MomentumEffect = 1
SnapPbhAdjust = "Swivel"
SnapPbhReturn = 0
PanPbhAdjust = "Swivel"
PanPbhReturn = 0
Track = "None"
ShowAxis = "YES"
AllowZoom = 1
InitialZoom = %s
SmoothZoomTime = 2
ZoomPanScalar = 1
ShowWeather = 1
XyzAdjust = 1
ShowLensFlare = 0
Category = "Cockpit"
SubCategory = "Instrument"
SubCategoryItem = "None"
PitchPanRate = 20
HeadingPanRate = 60
InitialXyz = %s
InitialPbh = %s
NodesToHide = ""
ClipMode = "Normal"
BoundingBoxRadius = 0.1
UITitle = "%s"
TargetCategory = "None"
CycleHidden = 0
CycleHideRadius = 0
ShowPanel = 0
InstancedBased = 0
NoSortTitle = 0
Transition = 0
PanAcceleratorTime = 5
XYZRate = 0.25
XYZAcceleratorTime = 0
`

var (
	cameraNumber     = regexp.MustCompile(`(?mi)^\s*\[CAMERADEFINITION\.(\d+)\]`)
	instrumentCamera = regexp.MustCompile(`(?mi)^\s*SubCategory\s*=\s*"?Instrument"?\s*\r?$`)
)

// cameraBlock returns the entries for this cameras.cfg and the place of the first one among the instrument views.
func cameraBlock(cfg, multiZoom string) (block string, first int) {
	next := 0
	for _, m := range cameraNumber.FindAllStringSubmatch(cfg, -1) {
		n := 0
		fmt.Sscan(m[1], &n)
		next = max(next, n+1)
	}
	for i, c := range extraCameras {
		if multiZoom != "" && (strings.HasSuffix(c.id, "-multi") || onSeat(c.id)) {
			c.zoom = multiZoom
		}
		block += fmt.Sprintf(cameraEntry, next+i, i+1, i+1, c.zoom, c.position, c.angles, c.name)
	}
	if strings.Contains(cfg, "\r\n") {
		block = strings.ReplaceAll(block, "\n", "\r\n")
	}
	return block, len(instrumentCamera.FindAllString(cfg, -1))
}

// cameras prepares the extra cameras for one aircraft. Without them everything else still works, so a cameras.cfg that is
// missing or looks different only costs the view without cockpit. The place is -1 then. multiZoom replaces the zoom of the
// cameras for several monitors.
func cameras(pkg, multiZoom string) (block string, first int) {
	data, err := os.ReadFile(filepath.Join(pkg, filepath.FromSlash(cameraFile)))
	if err == nil {
		var layout []byte
		if layout, err = os.ReadFile(filepath.Join(pkg, "layout.json")); err == nil {
			_, err = setLayoutSize(layout, cameraFile, 0)
		}
	}
	if err != nil {
		log.Printf("Sicht ohne Cockpit nicht möglich: %v", err)
		return "", -1
	}
	return cameraBlock(strip(cameraFile, string(data)), multiZoom)
}

package flugzeug

// The simulator has to show the world without the aircraft, and only flyPad Remote's A320 has a camera for that. This makes
// a package of its own for the other aircraft: a copy of each cameras.cfg with one more camera, in front of the nose. The
// aircraft themselves stay untouched. Deleting the folder undoes everything.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"cockpitfenster/cockpit"
)

// OutsidePackage sorts behind other packages, so that its files win.
const OutsidePackage = "zz-cockpitfenster-aussensicht"

const outsideCamera = `
[CAMERADEFINITION.%d]
Title = "zz Cockpitfenster"
Guid = "{0E5D7E0C-3B1F-4F0B-9A59-2C7B6B1D4A%02X}"
Description = ""
Origin = "Virtual Cockpit"
MomentumEffect = 0
SnapPbhAdjust = "Swivel"
SnapPbhReturn = 0
PanPbhAdjust = "Swivel"
PanPbhReturn = 0
Track = "None"
ShowAxis = "YES"
AllowZoom = 1
InitialZoom = %.3f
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
InitialXyz = %.3f, %.3f, %.3f
InitialPbh = 0, 0, 0
NodesToHide = ""
ClipMode = "Normal"
BoundingBoxRadius = 0.1
UITitle = "Cockpitfenster"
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
	instrumentCamera = regexp.MustCompile(`(?mi)^\s*SubCategory\s*=\s*"?Instrument"?\s*(;.*)?\r?$`)
)

// Clear is the point nearest to the pilot from which nothing of the aircraft shows, to the front and to both sides.
func (a *Aircraft) Clear() ([3]float64, error) {
	pilot := vec{a.eye[0] - float32(a.pilot[0]), a.eye[1] + float32(a.pilot[1]), a.eye[2] + float32(a.pilot[2])}
	fs, err := loadModel(a.interior, pilot, 14, true, nil) // propellers and all
	if err != nil {
		return a.pilot, err
	}
	if a.exterior != "" {
		more, err := loadModel(a.exterior, pilot, 14, true, nil)
		if err != nil {
			return a.pilot, err
		}
		fs = append(fs, more...)
	}
	for i := range fs { // the outside must be seen from within, too
		f := fs[i]
		f.p[1], f.p[2] = f.p[2], f.p[1]
		fs = append(fs, f)
	}
	m := rough(fs, a.eye)
	for _, up := range []float64{0, .4, .9, 1.5, 2.5} {
		for ahead := .5; ahead <= 9; ahead += .25 {
			at := [3]float64{a.pilot[0], a.pilot[1] + up, a.pilot[2] + ahead}
			free := true
			for _, turn := range []float64{0, -70, 70} {
				v := cockpit.View{X: at[0], Y: at[1], Z: at[2], Height: 40, Turn: turn}
				for _, id := range m.Seen(v, 230, 96) {
					if id >= 0 {
						free = false
						break
					}
				}
				if !free {
					break
				}
			}
			if free {
				return at, nil
			}
		}
	}
	return a.pilot, errors.New("kein freier Blick gefunden")
}

// withCamera adds the camera and says which place it has among the instrument views.
func withCamera(cfg string, at [3]float64, zoom float64, number int) (string, int) {
	next := 0
	for _, m := range cameraNumber.FindAllStringSubmatch(cfg, -1) {
		n := 0
		fmt.Sscan(m[1], &n)
		next = max(next, n+1)
	}
	block := fmt.Sprintf(outsideCamera, next, number&255, zoom, at[0], at[1], at[2])
	if strings.Contains(cfg, "\r\n") {
		block = strings.ReplaceAll(block, "\n", "\r\n")
	}
	return strings.TrimRight(cfg, "\r\n\t ") + "\r\n" + block, len(instrumentCamera.FindAllString(cfg, -1))
}

// Outside writes the package anew for these aircraft. It returns the place of the camera for each folder with a cameras.cfg.
// The simulator reads it when it starts.
func Outside(community string, list []*Aircraft, zoom float64) (map[string]int, error) {
	type file struct {
		Path string `json:"path"`
		Size int    `json:"size"`
		Date int64  `json:"date"`
	}
	dir := filepath.Join(community, OutsidePackage)
	tmp := dir + ".neu"
	if err := os.RemoveAll(tmp); err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	layout, places := struct {
		Content []file `json:"content"`
	}{Content: []file{}}, map[string]int{}
	now := time.Now().Unix()*10000000 + 116444736000000000
	for _, a := range list {
		if _, done := places[path.Dir(a.camerasAt)]; done {
			continue
		}
		old, err := os.ReadFile(a.cameras)
		if err != nil {
			return nil, err
		}
		at, err := a.Clear()
		if err != nil {
			continue
		}
		cfg, place := withCamera(string(old), at, zoom, len(places))
		name := path.Join("SimObjects/Airplanes", filepath.Base(filepath.Dir(a.cameras)), "cameras.cfg")
		to := filepath.Join(tmp, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(to, []byte(cfg), 0o644); err != nil {
			return nil, err
		}
		layout.Content = append(layout.Content, file{name, len(cfg), now})
		places[path.Dir(a.camerasAt)] = place
	}
	manifest := map[string]any{"dependencies": []any{}, "content_type": "AIRCRAFT", "title": "Cockpitfenster Außensicht", "manufacturer": "",
		"creator": "Cockpitfenster", "package_version": "0.1.0", "minimum_game_version": "1.18.0", "release_notes": map[string]any{}}
	for name, v := range map[string]any{"layout.json": layout, "manifest.json": manifest} {
		d, _ := json.MarshalIndent(v, "", "  ")
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(tmp, name), d, 0o644); err != nil {
			return nil, err
		}
	}
	if err := RemoveOutside(community); err != nil {
		return nil, err
	}
	return places, os.Rename(tmp, dir)
}

// RemoveOutside undoes Outside.
func RemoveOutside(community string) error {
	return os.RemoveAll(filepath.Join(community, OutsidePackage))
}

// Place is where the camera lies among the instrument views, if the package has one for this aircraft.
func (a *Aircraft) Place(community string) (int, bool) {
	own := filepath.Join(community, OutsidePackage, "SimObjects", "Airplanes", filepath.Base(filepath.Dir(a.cameras)), "cameras.cfg")
	d, err := os.ReadFile(own)
	if err != nil {
		return 0, false
	}
	now, err := os.ReadFile(a.cameras) // after an update of the aircraft the copy is out of date
	ok := err == nil && bytes.HasPrefix(d, bytes.TrimRight(now, "\r\n\t "))
	return len(instrumentCamera.FindAll(d, -1)) - 1, ok
}

// CameraFolder is the aircraft folder whose cameras it uses, a livery may share them with others.
func (a *Aircraft) CameraFolder() string { return path.Dir(a.camerasAt) }

// WithOutside are the aircraft folders that have a camera in the package.
func WithOutside(community string) (out []string) {
	list, _ := os.ReadDir(filepath.Join(community, OutsidePackage, "SimObjects", "Airplanes"))
	for _, e := range list {
		out = append(out, e.Name())
	}
	return out
}

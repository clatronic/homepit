package main

import (
	"bytes"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"flypadremote/leer"
)

// The cameras on the seats see only the world, because the model of the aircraft vanishes for them. That needs a
// change in all files of the model, unless the pilot does not want it.

const (
	modelFolder = "SimObjects/AirPlanes/FlyByWire_A320_NEO/model"
)

var modelFile = regexp.MustCompile(`(?i)^A320_NEO(_INTERIOR)?(_LOD\d+\.gltf|\.xml)$`)

func onSeat(camera string) bool { return strings.HasSuffix(camera, "-free") }

// seatCameras are the numbers of the cameras on the seats, if the first of our cameras has this one.
func seatCameras(first int) (out []int) {
	for i, c := range extraCameras {
		if onSeat(c.id) {
			out = append(out, first+i)
		}
	}
	return out
}

// kept is where the original files of a model stay while it is changed.
func kept(dir, pkg string) string {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(filepath.Clean(pkg))))
	return filepath.Join(dir, "modell-original", fmt.Sprintf("%016x", h.Sum64()))
}

// modelFiles are the files of the model that the simulator knows from layout.json.
func modelFiles(pkg string) (names []string, err error) {
	entries, err := os.ReadDir(filepath.Join(pkg, filepath.FromSlash(modelFolder)))
	if err != nil {
		return nil, err
	}
	layout, err := os.ReadFile(filepath.Join(pkg, "layout.json"))
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if name := modelFolder + "/" + e.Name(); modelFile.MatchString(e.Name()) {
			if _, err := setLayoutSize(layout, name, 0); err != nil {
				return nil, err
			}
			names = append(names, name)
		}
	}
	return names, nil
}

// hideModel lets the model vanish for the instrument cameras with these numbers.
func hideModel(dir, pkg string, cameras []int) (files, error) {
	names, err := modelFiles(pkg)
	if err != nil {
		return nil, err
	}
	kinds := map[string]bool{}
	out := files{}
	for _, name := range names {
		m := modelFile.FindStringSubmatch(filepath.Base(name))
		xml := strings.EqualFold(m[2], ".xml")
		kinds[fmt.Sprint(m[1] != "", xml)] = true
		out[name] = func(data []byte) ([]byte, error) {
			if !leer.Changed(data) {
				if err := os.MkdirAll(kept(dir, pkg), 0o755); err != nil {
					return nil, err
				}
				copied := filepath.Join(kept(dir, pkg), filepath.Base(name))
				if old, err := os.ReadFile(copied); err != nil || !bytes.Equal(old, data) {
					if err := writeFile(copied, data); err != nil {
						return nil, err
					}
				}
			}
			next, err := []byte(nil), error(nil)
			if xml {
				var s string
				s, err = leer.Behaviour(string(data), cameras...)
				next = []byte(s)
			} else {
				next, err = leer.Model(data)
			}
			if err == nil && !leer.Changed(data) {
				if back, wrong := original(next, xml); wrong != nil || !bytes.Equal(back, data) {
					err = errors.New("die Änderung ließe sich nicht zurücknehmen")
				}
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", filepath.Base(name), err)
			}
			return next, nil
		}
	}
	if len(kinds) != 4 {
		return nil, errors.New("es fehlen Dateien des Flugzeugmodells")
	}
	return out, nil
}

func original(data []byte, xml bool) ([]byte, error) {
	if xml {
		return []byte(leer.OriginalBehaviour(string(data))), nil
	}
	return leer.Original(data)
}

// showModel gives a changed model its original files back. For any other it is empty. An error means that a model we have
// changed cannot be brought back now.
func showModel(dir, pkg string) (files, error) {
	_, err := os.Stat(kept(dir, pkg))
	changed := err == nil
	names, err := modelFiles(pkg)
	if err != nil {
		if _, gone := os.Stat(filepath.Join(pkg, filepath.FromSlash(modelFolder))); !changed || errors.Is(gone, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := files{}
	for _, name := range names {
		if !changed {
			data, _ := os.ReadFile(filepath.Join(pkg, filepath.FromSlash(name)))
			changed = leer.Changed(data)
		}
		out[name] = func(data []byte) ([]byte, error) {
			if !leer.Changed(data) {
				return data, nil
			}
			back, err := original(data, strings.HasSuffix(strings.ToLower(name), ".xml"))
			if err != nil || leer.Changed(back) {
				return os.ReadFile(filepath.Join(kept(dir, pkg), filepath.Base(name)))
			}
			return back, nil
		}
	}
	if !changed {
		return nil, nil
	}
	return out, nil
}

// extend brings the aircraft into the wanted state: our scripts, and the model that vanishes for the cameras on the seats
// if first, the number of our first camera, comes with bare. If the model cannot be changed or brought back, the rest still
// works, and failed says why.
func extend(really bool, dir, pkg string, scripts func(bare bool) map[string]string, bare bool, first int) (changed bool, failed, err error) {
	if bare {
		if first < 0 {
			failed = errors.New("seine Kameras lassen sich nicht ergänzen")
		} else if model, err := hideModel(dir, pkg, seatCameras(first)); err != nil {
			failed = err
		} else {
			all := blocks(scripts(true))
			maps.Copy(all, model)
			if changed, failed = applyIf(really, pkg, all); failed == nil {
				return changed, nil, nil
			}
		}
	}
	all := blocks(scripts(false))
	back, stuck := showModel(dir, pkg)
	if failed == nil {
		failed = stuck
	}
	maps.Copy(all, back)
	if changed, err = applyIf(really, pkg, all); err == nil && stuck == nil && (really || !changed) {
		os.RemoveAll(kept(dir, pkg))
		os.Remove(filepath.Dir(kept(dir, pkg))) // only if it is empty
	}
	return changed, failed, err
}

const seatFailed = "Geht mit deiner Version des A32NX nicht. Alles andere läuft"

// seatState says on the settings page what became of the switch.
func seatState(bare, waiting bool, failed error) string {
	switch {
	case waiting:
		return "Wird umgestellt, sobald der Simulator beendet ist"
	case failed != nil:
		return seatFailed
	case bare:
		return "Eingerichtet"
	}
	return "Aus, das Flugzeug ist im Original"
}

func seatClass(state string) string {
	switch {
	case strings.HasPrefix(state, seatFailed), strings.HasPrefix(state, "Wird"):
		return "bad"
	case strings.HasPrefix(state, "Eingerichtet"):
		return "on"
	}
	return ""
}

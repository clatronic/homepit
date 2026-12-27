package flugzeug

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func put(t *testing.T, file, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(file), 0o755)
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	d := t.TempDir()
	com, off := filepath.Join(d, "Community"), filepath.Join(d, "Official")
	base := filepath.Join(off, "asobo-x", "SimObjects", "AirPlanes", "Asobo_X")
	put(t, filepath.Join(base, "aircraft.cfg"), "\ufeff[FLTSIM.0]\r\ntitle = \"X; eins\" ; Name\r\nmodel=\"\"\r\n")
	put(t, filepath.Join(base, "CAMERAS.CFG"), "[VIEWS]\neyepoint = 10, -2, 5 ; feet\n[CAMERADEFINITION.0]\nCategory=\"Outside\"\nInitialXyz=9,9,9\n[CAMERADEFINITION.1]\nCategory=\"Cockpit\"\nInitialXyz = 0.1, 0.2, 0.3\n")
	put(t, filepath.Join(base, "flight_model.cfg"), "[WEIGHT_AND_BALANCE]\nreference_datum_position = 10, 0, 0\n")
	put(t, filepath.Join(base, "model", "model.CFG"), "[model.options]\nwithInterior_showExterior=true\n[models]\nexterior=x.xml\ninterior=in.xml\n")
	put(t, filepath.Join(base, "model", "in.xml"), `<?xml version="1.0" encoding="utf-8" ?><ModelInfo><LODS><LOD minSize="10" ModelFile="in1.gltf"/><LOD minSize="90" ModelFile="IN0.gltf"/></LODS><Bad></ModelInfo>`)
	put(t, filepath.Join(base, "model", "in0.gltf"), "alt")
	put(t, filepath.Join(base, "model", "in1.gltf"), "grob")
	put(t, filepath.Join(com, "mod", "SimObjects", "Airplanes", "asobo_x", "model", "in0.gltf"), "neu")
	put(t, filepath.Join(com, "bunt", "SimObjects", "Airplanes", "X_Bunt", "aircraft.cfg"), "[VARIATION]\nbase_container=\"..\\Asobo_X\"\n[FLTSIM.0]\ntitle=\"Bunt\"\ntexture=\"b\"\n")
	put(t, filepath.Join(off, "geheim", "SimObjects", "Airplanes", "Geheim", "x.fsarchive"), "")
	h := Open([]string{com, off})
	for folder, name := range map[string]string{"ASOBO_X": "X; eins", "x_bunt": "Bunt"} {
		a, err := h.Find(folder, "")
		if err != nil {
			t.Fatal(folder, err)
		}
		if text, _ := os.ReadFile(a.interior); a.Name != name || string(text) != "neu" || a.Livery != (folder == "x_bunt") {
			t.Errorf("%s: %+v %s", folder, a, text)
		}
		if a.pilot != [3]float64{.1, .2, .3} || a.eye[2] < 6.09 || a.eye[2] > 6.1 || a.eye[0] < .6 {
			t.Errorf("eye %v pilot %v", a.eye, a.pilot)
		}
	}
	if _, err := h.Find("Geheim", ""); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	if _, err := h.Find("Nichts", ""); !errors.Is(err, ErrGone) {
		t.Error(err)
	}
}

func TestBrokenModel(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "a.gltf"), `{"nodes":[{"mesh":0}],"meshes":[{"primitives":[{"attributes":{"POSITION":7}}]}]}`)
	put(t, filepath.Join(d, "b.gltf"), "\x00\x01verschlüsselt")
	if _, err := loadModel(filepath.Join(d, "a.gltf"), vec{}, 7, false, nil); err == nil {
		t.Error("no error")
	}
	if _, err := loadModel(filepath.Join(d, "b.gltf"), vec{}, 7, false, nil); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
}

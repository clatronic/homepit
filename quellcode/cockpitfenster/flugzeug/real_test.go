package flugzeug

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// With SIM set to a folder with Community and Official in it.
func TestOutside(t *testing.T) {
	sim := os.Getenv("SIM")
	if sim == "" {
		t.Skip("SIM is not set")
	}
	h := Open([]string{filepath.Join(sim, "Community"), filepath.Join(sim, "Official", "OneStore")})
	var list []*Aircraft
	for _, f := range h.Folders() {
		if a, err := h.Find(f, ""); err == nil && !a.Livery {
			at, err := a.Clear()
			t.Logf("%s: pilot %.2f, free %.2f, %v", f, a.pilot, at, err)
			list = append(list, a)
		}
	}
	com := t.TempDir()
	places, err := Outside(com, list, .257)
	if err != nil || len(places) != len(list) {
		t.Fatal(places, err)
	}
	t.Log(places)
	var l struct {
		Content []struct {
			Path string
			Size int64
		}
	}
	d, _ := os.ReadFile(filepath.Join(com, OutsidePackage, "layout.json"))
	json.Unmarshal(d, &l)
	for _, c := range l.Content {
		if i, err := os.Stat(filepath.Join(com, OutsidePackage, c.Path)); err != nil || i.Size() != c.Size {
			t.Error(c, err)
		}
	}
	if RemoveOutside(com); len(l.Content) != len(list) {
		t.Error(l)
	}
	if left, _ := os.ReadDir(com); len(left) != 0 {
		t.Error("something is left")
	}
}

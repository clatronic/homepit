package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFetchPlugin(t *testing.T) {
	const right = "die richtige Datei"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gut":
			w.Write([]byte(right))
		case "/anders":
			w.Write([]byte("etwas anderes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	dir, sum := filepath.Join(t.TempDir(), "trackir"), sumOf([]byte(right))
	for _, path := range []string{"/anders", "/fehlt"} {
		if err := fetchPlugin(dir, s.URL+path, sum); err == nil || hasPlugin(dir, sum) || exists(filepath.Join(dir, pluginName)) {
			t.Fatal(path, err)
		}
	}
	if err := fetchPlugin(dir, s.URL+"/gut", sum); err != nil || !hasPlugin(dir, sum) || exists(filepath.Join(dir, pluginName+".neu")) {
		t.Fatal(err)
	}
	if fetchPlugin(dir, "http://127.0.0.1:1/", sum) == nil || !hasPlugin(dir, sum) {
		t.Fatal("ohne Internet ist die Datei weg")
	}
	os.WriteFile(filepath.Join(dir, pluginName), []byte("kaputt"), 0o644)
	if hasPlugin(dir, sum) {
		t.Fatal("eine veränderte Datei gilt")
	}
}

// NETZ=1 asks the real place.
func TestFetchFromOpentrack(t *testing.T) {
	if os.Getenv("NETZ") == "" {
		t.Skip("NETZ fehlt")
	}
	if err := fetchPlugin(t.TempDir(), pluginFrom, pluginSum); err != nil {
		t.Fatal(err)
	}
}

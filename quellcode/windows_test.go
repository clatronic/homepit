package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFrames(t *testing.T) {
	s := &server{dir: t.TempDir()}
	ask := func(method, path, origin string) (int, string) {
		r := httptest.NewRequest(method, "http://pc:8390"+path, strings.NewReader("{}"))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("Cookie", "flypad=secret")
		w := httptest.NewRecorder()
		s.frames(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(b)
	}
	if code, _ := ask("HEAD", "/fenster/", ""); code != 404 {
		t.Fatal("not installed, but in the bar", code)
	}
	const key = "ABCDEFGHJKLMNPQRSTUVWXYZ23"
	var got *http.Request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r; io.WriteString(w, "hier") }))
	os.WriteFile(filepath.Join(s.dir, "cockpitfenster.url"), []byte(other.URL+"/"+key+"/"), 0o600)
	if code, text := ask("POST", "/fenster/state", "http://pc:8390"); code != 200 || text != "hier" || got.URL.Path != "/"+key+"/state" || got.Header.Get("Origin") != other.URL || got.Host != strings.TrimPrefix(other.URL, "http://") || got.Header.Get("Cookie") != "" {
		t.Fatal(code, text, got)
	}
	got = nil
	if code, _ := ask("POST", "/fenster/state", "http://evil"); code != 403 || got != nil {
		t.Fatal("another site may change nothing", code)
	}
	other.Close()
	if code, text := ask("GET", "/fenster/", ""); code != 200 || !strings.Contains(text, "ist gerade ausgeschaltet") {
		t.Fatal(code, text)
	}
	if code, _ := ask("GET", "/fenster/state", ""); code != 502 {
		t.Fatal(code)
	}
	os.WriteFile(filepath.Join(s.dir, "cockpitfenster.url"), []byte("http://192.168.0.9:80/"+key+"/"), 0o600)
	if s.frameTarget() != nil {
		t.Fatal("only this PC")
	}
}

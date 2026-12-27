package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrivate(t *testing.T) {
	in := `2026/12/27 10:11:12 C:\Users\Marta Muster\AppData\Local\x.log http://localhost:8390/?k=abc sk-ant-api03-xyz_1 mail a.b@example.org
from 192.168.178.23 to 127.0.0.1 fe80::1c2d:3e4f%eth0 PIN 482913 on MARTAS-PC by marta
http://127.0.0.1:5123/QWERTYUIOPASDFGHJKLZXCVBNM/state FlyByWire_A320_NEO
Chrome/141.0.0.0 Safari http://10.1.2.3 seen`
	out := private(in, "MARTAS-PC", "Marta", "abc")
	for _, bad := range []string{"Marta", "marta", "Muster", "k=", "sk-ant", "example.org", "192.168", "10.1.2.3", "fe80", "482913", "QWERTY"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q is still there:\n%s", bad, out)
		}
	}
	for _, good := range []string{"2026/12/27 10:11:12", `AppData\Local\x.log`, "127.0.0.1", "FlyByWire_A320_NEO", "Chrome/141.0.0.0"} {
		if !strings.Contains(out, good) {
			t.Errorf("%q is gone:\n%s", good, out)
		}
	}
}

func TestUpdate(t *testing.T) {
	installer := []byte("MZ pretend installer")
	sum := sha256.Sum256(installer)
	const place = "/repos/a/b/releases/"
	files := map[string][]byte{place + "download/v99.1/homepit-setup.exe": installer}
	asked := 0
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if data, ok := files[r.URL.Path]; ok {
			w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	defer web.Close()
	defer func() { updateURL = "" }()

	if r, err := lookForUpdate(); r != nil || err != nil || asked != 0 {
		t.Fatal("without an address nobody is asked")
	}
	updateURL = web.URL + place + "latest"
	good := map[string]string{"tag": "v99.1", "name": "homepit-setup.exe", "digest": "sha256:" + hex.EncodeToString(sum[:]), "state": "uploaded", "url": web.URL + place + "download/v99.1/homepit-setup.exe", "extra": ""}
	put := func(change ...string) {
		m := maps.Clone(good)
		for i := 0; i < len(change); i += 2 {
			m[change[i]] = change[i+1]
		}
		files[place+"latest"] = fmt.Appendf(nil, `{"tag_name":%q,"body":"**English:** x\r\n- Better.","assets":[{"name":"quelle.zip","digest":null,"state":"uploaded","size":1,"browser_download_url":"x"},{"name":%q,"digest":%q,"state":%q,"size":%d,"browser_download_url":%q}]%s}`,
			m["tag"], m["name"], m["digest"], m["state"], len(installer), m["url"], m["extra"])
	}
	put()
	r, err := lookForUpdate()
	if err != nil || r == nil || r.Version != "99.1" || notesIn("fr", r.Notes) != "Better." {
		t.Fatal(r, err)
	}
	dir := t.TempDir()
	file, err := loadInstaller(r, dir)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != string(installer) {
		t.Fatal("wrong file")
	}
	for name, change := range map[string][]string{
		"no checksum": {"digest", ""}, "another kind of checksum": {"digest", "md5:" + hex.EncodeToString(sum[:])}, "a broken checksum": {"digest", "sha256:" + strings.Repeat("x", 64)},
		"another repository": {"url", web.URL + "/repos/c/d/releases/download/v99.1/homepit-setup.exe"}, "another host": {"url", "https://example.org" + place + "download/v99.1/homepit-setup.exe"},
		"no https": {"url", "http://example.org/setup.exe"}, "a strange version": {"tag", "v99.1/../x"},
	} {
		put(change...)
		if r, err := lookForUpdate(); r != nil || err != errNotOurs {
			t.Error(name, "counts", r, err)
		}
	}
	for name, change := range map[string][]string{
		"the same version": {"tag", "v" + version}, "an older version": {"tag", "v0.1"}, "no installer yet": {"name", "bild.png"}, "half an installer": {"state", "starter"}, "a draft": {"extra", `,"draft":true`}, "a preview": {"extra", `,"prerelease":true`},
	} {
		put(change...)
		if r, err := lookForUpdate(); r != nil || err != nil {
			t.Error(name, "is news", r, err)
		}
	}
	os.Remove(file)
	files[place+"download/v99.1/homepit-setup.exe"] = []byte("MZ something else!!!")
	if _, err := loadInstaller(r, dir); err != errNotOurs {
		t.Error("another installer counts", err)
	}
	if list, _ := os.ReadDir(dir); len(list) != 0 {
		t.Error("the wrong file is still there")
	}
	notes := "**[HomePit 0.40](https://x)**\r\n\r\n**Deutsch:** Die erste.\r\n- Karte mit `Flüssen`\r\n- Schneller.\r\n\r\n[Anleitung](https://x)\r\n\r\n## English\r\n- Rivers\r\n"
	if a, b, c := notesIn("de", notes), notesIn("ja", notes), notesIn("de", "Neu"); a != "Karte mit Flüssen. Schneller." || b != "Rivers." || c != "" {
		t.Error(a, b, c)
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.37", "0.36", true}, {"0.36", "0.36", false}, {"0.9", "0.36", false}, {"1.0", "0.36", true}, {"0.36.1", "0.36", true}, {"0.36", "0.36.1", false}} {
		if newer(c.a, c.b) != c.want {
			t.Errorf("newer(%s, %s)", c.a, c.b)
		}
	}
}

// The pilot is asked once, after the simulator has ended, and only a yes installs anything.
func TestAskUpdate(t *testing.T) {
	installer := []byte("MZ pretend installer")
	loaded := make(chan bool, 1)
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loaded <- true
		w.Write(installer)
	}))
	defer web.Close()
	sum := sha256.Sum256(installer)
	s := &server{dir: t.TempDir()}
	s.desk = newDesk(s.dir, "")
	s.update = &release{Version: "99.1", File: web.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(installer))}
	s.askUpdate("99.1", time.Millisecond)
	if len(loaded) != 0 {
		t.Fatal("installed after a no")
	}
	t.Setenv("FLYPAD_ANSWER", "ja")
	s.askUpdate("99.0", time.Millisecond)
	running := filepath.Join(s.dir, "running")
	os.WriteFile(running, nil, 0o644)
	t.Setenv("FLYPAD_SIM_RUNNING", running)
	done := make(chan bool)
	go func() { s.askUpdate("99.1", time.Millisecond); close(done) }()
	time.Sleep(100 * time.Millisecond)
	if len(loaded) != 0 {
		t.Fatal("installed during a flight, or another version")
	}
	os.Remove(running)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("never asked")
	}
	if len(loaded) != 1 {
		t.Fatal("a yes installs it")
	}
}

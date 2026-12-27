package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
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
	public, key, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)
	installer := []byte("MZ pretend installer")
	sum := sha256.Sum256(installer)
	files := map[string][]byte{"/setup.exe": installer}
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
	defer func() { updateURL, updateKey = "", "" }()

	if r, err := lookForUpdate(); r != nil || err != nil || asked != 0 {
		t.Fatal("without an address nobody is asked")
	}
	updateURL, updateKey = web.URL+"/homepit.json", base64.StdEncoding.EncodeToString(public)
	put := func(r release, k ed25519.PrivateKey) {
		data, _ := json.Marshal(r)
		files["/homepit.json"], files["/homepit.json.sig"] = data, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(k, data))+"\n")
	}
	good := release{Version: "99.1", Notes: map[string]string{"en": "Better."}, File: web.URL + "/setup.exe", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(installer))}
	put(good, key)
	r, err := lookForUpdate()
	if err != nil || r == nil || r.Version != "99.1" {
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

	put(good, other)
	if r, err := lookForUpdate(); r != nil || err != errNotOurs {
		t.Error("a foreign signature counts")
	}
	put(good, key)
	files["/homepit.json"] = append(files["/homepit.json"], ' ')
	if r, err := lookForUpdate(); r != nil || err != errNotOurs {
		t.Error("changed news count")
	}
	old := good
	old.Version = version
	put(old, key)
	if r, err := lookForUpdate(); r != nil || err != nil {
		t.Error("the same version is no news")
	}
	plain := good
	plain.File = "http://example.org/setup.exe"
	put(plain, key)
	if r, err := lookForUpdate(); r != nil || err != errNotOurs {
		t.Error("an address without https counts")
	}
	files["/setup.exe"] = []byte("MZ something else!!!")
	if _, err := loadInstaller(&good, dir); err != errNotOurs {
		t.Error("another installer counts", err)
	}
	if list, _ := os.ReadDir(dir); len(list) != 0 {
		t.Error("the wrong file is still there")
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

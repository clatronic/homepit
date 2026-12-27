package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOldKeyMovesOver(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "claude-key.txt")
	os.WriteFile(old, []byte("sk-ant-api03-abcdefghijklmnopqrstuvwxyz\n"), 0o600)
	file := filepath.Join(dir, "coach-ai.json")
	a := loadAI(file)
	if a.label() != "Claude" || a.Kinds["claude"].Key != "sk-ant-api03-abcdefghijklmnopqrstuvwxyz" {
		t.Fatal(a)
	}
	if err := a.save(file); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("old key is still there")
	}
	if b := loadAI(file); b.Kinds["claude"] != a.Kinds["claude"] {
		t.Fatal(b)
	}
}

func TestAddresses(t *testing.T) {
	for _, x := range [][3]string{
		{"ollama", "", "http://localhost:11434"},
		{"ollama", "192.168.1.20", "http://192.168.1.20:11434"},
		{"ollama", "http://gaming-pc:11434/v1/", "http://gaming-pc:11434"},
		{"ollama", "https://ki.example.org", "https://ki.example.org"},
		{"own", "192.168.1.20:1234", "http://192.168.1.20:1234/v1"},
		{"own", "http://nas:8080/v1/chat/completions", "http://nas:8080/v1"},
		{"own", "https://ki.example.org/api/v3", "https://ki.example.org/api/v3"},
		{"own", "", ""}, {"own", "ftp://x", ""},
	} {
		got, _ := aiConfig{}.complete(x[0], aiChoice{URL: x[1]})
		if want := x[2]; want != "" && got.URL != want {
			t.Errorf("%v: %s", x, got.URL)
		}
		if _, err := (aiConfig{}).complete(x[0], aiChoice{URL: x[1]}); (err != nil) != (x[2] == "") {
			t.Errorf("%v: %v", x, err)
		}
	}
}

package main

// Headtracking reaches the simulator through a small library of opentrack. HomePit does not bring it along. The pilot has it
// fetched from the project itself, always the same version, and only that one is taken.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	pluginName = "NPClient64.dll"
	pluginFrom = "https://raw.githubusercontent.com/opentrack/opentrack/248cbd8a9c041895ea834ee99ccb2dd8aaabcacf/bin/NPClient64.dll"
	pluginSum  = "4304e6ad75da96295d55447463527eebf9c3eca1624c38263e4e3fa48df7ae6f"
)

// hasPlugin tells whether the right file lies there.
func hasPlugin(dir, sum string) bool {
	data, err := os.ReadFile(filepath.Join(dir, pluginName))
	return err == nil && sumOf(data) == sum
}

func sumOf(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

func fetchPlugin(dir, from, sum string) error {
	client := http.Client{Timeout: 30 * time.Second}
	r, err := client.Get(from)
	if err != nil {
		return errors.New("Der PC erreicht GitHub nicht. Prüfe das Internet und versuche es noch einmal.")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return errors.New("GitHub gibt die Datei gerade nicht heraus. Versuche es später noch einmal.")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return errors.New("Der PC erreicht GitHub nicht. Prüfe das Internet und versuche es noch einmal.")
	}
	if sumOf(data) != sum {
		return errors.New("Die geladene Datei ist nicht die richtige. HomePit hat sie verworfen.")
	}
	name := filepath.Join(dir, pluginName)
	err = os.MkdirAll(dir, 0o755)
	if err == nil {
		err = os.WriteFile(name+".neu", data, 0o644)
	}
	if err == nil {
		err = os.Rename(name+".neu", name)
	}
	if err != nil || !hasPlugin(dir, sum) { // a virus scanner may have taken it away
		os.Remove(name + ".neu")
		return errors.New("Die Datei ließ sich nicht speichern. Sieh nach, ob dein Virenschutz sie blockiert.")
	}
	return nil
}

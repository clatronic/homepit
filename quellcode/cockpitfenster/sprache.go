package main

// The pages, the menu beside the clock and what the program says in one of nine languages. German is the original, its texts
// are the keys in sprache/*.json. flyPad Remote takes the same choice, it is in a file of its own beside the settings.

import (
	"bytes"
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

//go:embed sprache/*.json
var wordFiles embed.FS

//go:embed sprache.js
var wordScript []byte

var languages = []string{"de", "en", "fr", "es", "pt", "it", "ru", "zh", "ja"}

const languageFile = "sprache.txt"

// language is what the pilot has chosen, before that the one of Windows, or English.
func language(dir, windows string) string {
	if data, err := os.ReadFile(filepath.Join(dir, languageFile)); err == nil {
		if l := strings.TrimSpace(string(data)); slices.Contains(languages, l) {
			return l
		}
	}
	if l, _, _ := strings.Cut(strings.ToLower(windows), "-"); slices.Contains(languages, l) {
		return l
	}
	return "en"
}

func setLanguage(dir, l string) error {
	if !slices.Contains(languages, l) {
		return nil
	}
	return os.WriteFile(filepath.Join(dir, languageFile), []byte(l), 0o600)
}

var wordsOf = sync.OnceValue(func() map[string]map[string]string {
	all := map[string]map[string]string{"de": {}}
	for _, l := range languages[1:] {
		m := map[string]string{}
		if data, err := wordFiles.ReadFile("sprache/" + l + ".json"); err == nil {
			json.Unmarshal(data, &m)
		}
		all[l] = m
	}
	return all
})

// say is the text in that language, what stands for {0} and {1} comes after it.
func say(l, text string, values ...string) string {
	if t := wordsOf()[l][text]; t != "" {
		text = t
	}
	return hole.ReplaceAllStringFunc(text, func(h string) string {
		if i := int(h[1] - '0'); i < len(values) {
			return values[i]
		}
		return h
	})
}

var hole = regexp.MustCompile(`\{\d\}`)

// inWords puts the language into a page.
func inWords(page []byte, l string) []byte {
	words, _ := json.Marshal(wordsOf()[l]) // it escapes < and >
	script := slices.Concat([]byte(`const LANG = "`+l+`", WORDS = `), words, []byte(";\n"), wordScript)
	return bytes.Replace(page, []byte("/* sprache */"), script, 1)
}

// the menu beside the clock
const (
	menuSettings = "Menü öffnen (Strg+Alt+E)"
	menuScreens  = "Monitore einrichten"
	menuAlign    = "Rahmen ausrichten (Strg+Alt+J)"
	menuView     = "Zum normalen Cockpit und zurück (Strg+Alt+A)"
	menuFrames   = "Rahmen und Effekte zeigen (Strg+Alt+F)"
	menuRain     = "Regentropfen (Strg+Alt+R)"
	menuEnd      = "Beenden"
)

// sayAll is for what may be several sentences, with a value after a colon. The pages do the same in said, see sprache.js.
func sayAll(l, text string) string {
	if t, ok := wordsOf()[l][text]; ok || l == "de" {
		if ok {
			return t
		}
		return text
	}
	if name, rest, ok := strings.Cut(text, ": "); ok {
		if t, ok := wordsOf()[l][name+": {0}"]; ok {
			return strings.ReplaceAll(t, "{0}", sayAll(l, rest))
		}
	}
	parts := strings.Split(strings.ReplaceAll(text, ". ", ".\n"), "\n")
	for i, p := range parts {
		parts[i] = say(l, p)
	}
	between := " "
	if l == "zh" || l == "ja" {
		between = ""
	}
	return strings.Join(parts, between)
}

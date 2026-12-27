package main

// The pages, the menu beside the clock and what the program says in one of nine languages. German is the original, its texts
// are the keys in sprache/*.json. The choice is in a file of its own beside the settings, Cockpitfenster takes the same one.

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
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

// languageNames are for the choice, everybody finds their own.
var languageNames = [][2]string{{"de", "Deutsch"}, {"en", "English"}, {"fr", "Français"}, {"es", "Español"}, {"pt", "Português"}, {"it", "Italiano"}, {"ru", "Русский"}, {"zh", "中文"}, {"ja", "日本語"}}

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
	return saveError(writeFile(filepath.Join(dir, languageFile), []byte(l)))
}

func (s *server) lang() string { return language(s.dir, windowsLanguage()) }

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

var hole = regexp.MustCompile(`\{\d\}`)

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

// words is the script every page loads first. It is made anew each time, so a new language counts with the next page.
func (s *server) words(w http.ResponseWriter, r *http.Request) {
	l := s.lang()
	list, _ := json.Marshal(wordsOf()[l]) // it escapes < and >
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", `"`+l+"-"+version+`"`)
	if r.Header.Get("If-None-Match") == `"`+l+"-"+version+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Write(slices.Concat([]byte("((LANG, WORDS) => {\n"), bytes.TrimSpace(wordScript), []byte("\n})('"+l+"', "), list, []byte(");\n")))
}

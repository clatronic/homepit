package main

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Every text of alle.txt, which tools/texte.js collects, stands in all languages, with the same places for what is filled in.
var bigNumber = regexp.MustCompile(`\d \d{3}`)

var frenchBreak = regexp.MustCompile(` [?!:;»]|« `)

func TestWords(t *testing.T) {
	var texts []string
	data, err := os.ReadFile("sprache/alle.txt")
	if err == nil {
		err = json.Unmarshal(data, &texts)
	}
	if err != nil || len(texts) < 1500 {
		t.Fatal(err, len(texts))
	}
	holes := func(s string) string {
		h := hole.FindAllString(s, -1)
		slices.Sort(h)
		return strings.Join(slices.Compact(h), "")
	}
	for _, l := range languages[1:] {
		words := wordsOf()[l]
		for _, k := range texts {
			switch v := words[k]; {
			case strings.TrimSpace(v) == "":
				t.Errorf("%s: %q is missing", l, k)
			case (l == "fr" || l == "ru") && bigNumber.MatchString(v):
				t.Errorf("%s: %q may break inside a number", l, v)
			case l == "fr" && frenchBreak.MatchString(v):
				t.Errorf("fr: %q may break before a sign", v)
			case holes(k) != holes(v):
				t.Errorf("%s: %q has other holes than %q", l, v, k)
			case strings.Count(k, "<") != strings.Count(v, "<"):
				t.Errorf("%s: %q has other tags than %q", l, v, k)
			case l == "en" && strings.ContainsAny(v, "äöüßÄÖÜ„"):
				t.Errorf("%s: %q looks German", l, v)
			}
		}
		if len(words) != len(texts) {
			t.Errorf("%s has %d texts instead of %d", l, len(words), len(texts))
		}
	}
	if say("en", "{0} öffnen", "X") != "Open X" {
		t.Error("say")
	}
}

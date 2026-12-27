package main

import (
	"os"
	"strings"
	"testing"
)

// The program knows its own pages by their title, see ownPageNames. With another one the frames lie over the menu.
func TestTitles(t *testing.T) {
	for _, name := range []string{"page.html", "setup.html", "beamer.html", "planer.html"} {
		data, err := os.ReadFile(name)
		if err != nil || !strings.Contains(string(data), "<title>HomePit Menu</title>") {
			t.Errorf("%s: der Titel ist nicht HomePit Menu (%v)", name, err)
		}
	}
}

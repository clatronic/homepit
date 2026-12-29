package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The list of windows on the PC has the same views under the same names as the menu.
func TestViews(t *testing.T) {
	data, err := os.ReadFile("web/views.js")
	if err != nil {
		t.Fatal(err)
	}
	list, groups, _ := strings.Cut(string(data), "const GROUPS")
	names := map[string]string{}
	for _, m := range regexp.MustCompile("(?s)\n  ([a-z]+): \\{\n    label: .*?name: (?:T`|')([^`']+)").FindAllStringSubmatch(list, -1) {
		names[m[1]] = m[2]
		block := list[strings.Index(list, m[0]):]
		first, _, _ := strings.Cut(block, "text:")
		if code := regexp.MustCompile(`code: '([^']+)'`).FindStringSubmatch(first); code != nil {
			names[m[1]] += " (" + code[1] + ")"
		}
	}
	want := []string{"home"}
	for _, m := range regexp.MustCompile(`ids: \[([^\]]+)\]`).FindAllStringSubmatch(groups, -1) {
		for _, id := range regexp.MustCompile(`[a-z]+`).FindAllString(m[1], -1) {
			if id != "cam" {
				want = append(want, id)
			}
		}
	}
	if len(want) != len(views) || len(want) < 20 {
		t.Fatalf("%d views, the menu has %d", len(views), len(want))
	}
	for i, v := range views {
		if v.ID != want[i] || i > 0 && v.Label != names[v.ID] {
			t.Errorf("%v, the menu has %s, %q", v, want[i], names[want[i]])
		}
	}
}

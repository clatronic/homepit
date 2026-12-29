package main

import (
	"slices"
	"testing"
)

func TestMenuArgs(t *testing.T) {
	a := menuArgs("x", "p", display{X: 1920, W: 2880, H: 1620, Scale: 1.5})
	if !slices.Contains(a, "--window-position=1650,66") || !slices.Contains(a, "--window-size=1180,900") {
		t.Error(a)
	}
	if a = menuArgs("x", "p", display{W: 1024, H: 768, Scale: 1}); !slices.Contains(a, "--window-position=0,0") || !slices.Contains(a, "--window-size=1024,720") {
		t.Error(a)
	}
	if a = menuArgs("x", "p", display{}); len(a) != 6 {
		t.Error(a)
	}
	for v, ok := range map[string]bool{"home": true, "win-aufbau": true, "": false, `x" --foo`: false} {
		if menuView.MatchString(v) != ok {
			t.Error(v)
		}
	}
}

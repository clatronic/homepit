package main

import (
	"fmt"
	"testing"
	"time"
)

func TestPaused(t *testing.T) {
	s := &simulator{news: func(flight) {}, vals: map[string]float64{}}
	s.take([]byte(`{"t":"sim","on":true}`))
	tell := func(n int) { s.take([]byte(fmt.Sprintf(`{"t":"v","v":[["S|%s|Seconds",%d]]}`, clock, n))) }
	tell(1)
	s.tick = time.Now().Add(-time.Minute)
	if s.paused() {
		t.Error("a clock that never ran is no pause")
	}
	for n := range 5 {
		tell(n + 2)
	}
	if s.paused() {
		t.Error("the clock runs")
	}
	if s.tick = time.Now().Add(-time.Minute); !s.paused() {
		t.Error("the clock stopped")
	}
}

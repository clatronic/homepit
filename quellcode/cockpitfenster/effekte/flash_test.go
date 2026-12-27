package effekte

import "testing"

// Brightness as it was read in the real simulator: a flash of a third of a second, and a picture that stays brighter.
func TestLightningThatStays(t *testing.T) {
	var l Lightning
	run := func(bright float64, times int) (most, last float64) {
		for range times {
			last = l.See(bright, .13)
			most = max(most, last)
		}
		return
	}
	run(.01, 12)
	if most, _ := run(.95, 3); most < .9 {
		t.Fatalf("no flash: %.2f", most)
	}
	if _, last := run(.01, 6); last != 0 {
		t.Fatalf("still %.2f", last)
	}
	run(.01, 5)
	if _, last := run(.32, 7); last != 0 {
		t.Fatalf("a brighter picture still counts as lightning: %.2f", last)
	}
	if most, _ := run(.32, 20); most != 0 {
		t.Fatalf("and again: %.2f", most)
	}
}

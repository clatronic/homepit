package main

import "testing"

func TestLightningIsNoDaylight(t *testing.T) {
	grey := func(v float64) scene { return scene{tone{v, v, v}, tone{v, v, v}} }
	r := steady{}
	for i, v := range []float64{.01, .9, .02, .8, .7, .01} {
		if got := r.see("mitte", grey(v), true); got.sky[0] > .03 {
			t.Errorf("look %d: a flash counts as daylight: %v", i, got)
		}
	}
	for i := 0; i < 3; i++ {
		r.see("mitte", grey(.8), true)
	}
	if got := r.see("mitte", grey(.8), true); got.sky[0] != .8 {
		t.Errorf("daylight does not come through: %v", got)
	}
	if got := r.see("mitte", grey(.3), true); got.sky[0] != .3 {
		t.Errorf("it gets dark late: %v", got)
	}
	if got := r.see("mitte", grey(.9), false); got.sky[0] != .9 {
		t.Errorf("without a storm it waits: %v", got)
	}
}

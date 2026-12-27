package main

import (
	"encoding/json"
	"testing"
)

func TestOwnSettingsOfAMonitor(t *testing.T) {
	var o options
	o.setAt("links", own{Choice: map[string]int{"plane": framesNone, "drops": 0, "frames": 0, "menus": 2}, Level: map[string]float64{"dirt": 999}})
	for _, c := range []struct {
		place, key string
		want       int
	}{{"links", "plane", framesNone}, {"mitte", "plane", framesOfCraft}, {"links", "drops", 0}, {"rechts", "drops", 1}, {"links", "frames", 0}, {"mitte", "frames", 1}, {"links", "menus", 1}} {
		if got := o.modeAt(c.place, c.key); got != c.want {
			t.Errorf("%s on %s is %d, not %d", c.key, c.place, got, c.want)
		}
	}
	if v := o.levelAt("links", "dirt"); v != 150 {
		t.Errorf("the slider went to %v", v)
	}
	if v := o.levelAt("mitte", "dirt"); v != 100 {
		t.Errorf("the slider of another monitor went to %v", v)
	}
	o.set("drops", 2)
	if o.modeAt("links", "drops") != 0 || o.modeAt("mitte", "drops") != 2 {
		t.Error("a change for all went the wrong way")
	}
	o.set("frames", 0)
	o.setAt("mitte", own{Choice: map[string]int{"frames": 1}})
	if o.onAt("mitte", "frames") {
		t.Error("a single monitor shows frames though they are off")
	}

	data, _ := json.Marshal(o)
	var back options
	if json.Unmarshal(data, &back); back.modeAt("links", "plane") != framesNone {
		t.Errorf("it is lost when saved: %s", data)
	}
	before := o.copy()
	o.setAt("links", own{Choice: map[string]int{"plane": asAll, "drops": asAll, "frames": asAll, "menus": asAll, "dirt": asAll}})
	if len(o.Own) != 0 {
		t.Errorf("still different: %v", o.Own)
	}
	if before.modeAt("links", "drops") != 0 {
		t.Error("the copy changed too")
	}
	o.setAt("oben", own{Choice: map[string]int{"drops": 0}})
	o.setAt("links", own{Choice: map[string]int{"plane": 0, "ice": 7, "nothing": 1}})
	if len(o.Own) != 0 {
		t.Errorf("nonsense was taken: %v", o.Own)
	}
}

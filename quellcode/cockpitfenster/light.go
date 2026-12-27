package main

import "math"

const eyeW, eyeH = 48, 27 // points on each monitor that the eye looks at

// A tone is blue, green, red from 0 to 1.
type tone [3]float64

// light is how the world outside colours the frame and the drops.
type light struct{ frame, sky, ground tone }

func (t tone) value() float64 { return .07*t[0] + .72*t[1] + .21*t[2] }

func (t tone) mix(u tone, k float64) tone {
	for i := range t {
		t[i] += (u[i] - t[i]) * k
	}
	return t
}

// A scene is the mean colour of the upper and the lower half of the view.
type scene struct{ sky, ground tone }

// frameLight says how much of the day's light falls on the frame when the world outside looks like this. The frame is in the
// shade of the cockpit, so it stays darker than the sky, and it takes on some of its colour.
func frameLight(outside tone) tone {
	v := outside.value()
	k := min(max(.58*math.Pow(v/.65, 1.25), .04), .75) // measured against the A32NX at noon and in the morning
	var out tone
	for i := range out {
		out[i] = k * (1 + .45*(outside[i]/max(v, .02)-1))
	}
	return out
}

// daylight is 0 at night and 1 on a bright day.
func daylight(outside tone) float64 { return min(max((outside.value()-.06)/.34, 0), 1) }

// lightOf makes the light for the window that shows this scene. All windows get the same light on the frame, or the posts
// would not match from one monitor to the next.
func lightOf(all, own scene) light {
	return light{frame: frameLight(all.sky.mix(all.ground, .4)), sky: own.sky.mix(tone{1, 1, 1}, .12), ground: own.ground.mix(tone{}, .45)}
}

func (l light) mix(m light, k float64) light {
	return light{l.frame.mix(m.frame, k), l.sky.mix(m.sky, k), l.ground.mix(m.ground, k)}
}

// far tells whether the eye would notice the difference.
func (l light) far(m light) bool {
	d := 0.
	for i := range l.frame {
		d = max(d, math.Abs(l.frame[i]-m.frame[i])/max(m.frame[i], .1), math.Abs(l.sky[i]-m.sky[i])/2, math.Abs(l.ground[i]-m.ground[i])/2)
	}
	return d > .03
}

// brighter applies the pilot's own correction in percent.
func (l light) brighter(percent float64) light {
	for i := range l.frame {
		l.frame[i] *= 1 + percent/100
	}
	return l
}

// dropBlack forgets monitors on which nothing shows while it is day on the others: there the simulator has no window.
func dropBlack(seen map[string]scene) {
	bright := func(s scene) float64 { return max(s.sky.value(), s.ground.value()) }
	most := 0.
	for _, s := range seen {
		most = max(most, bright(s))
	}
	for place, s := range seen {
		if most > .12 && bright(s) < .02 {
			delete(seen, place)
		}
	}
}

// steady remembers the last views of each monitor, so that lightning does not count as daylight.
type steady map[string][]scene

// see takes a view and returns the one to believe. In a storm that is the darkest of the last three, for a flash is over
// before the next look, or the one after that, while real daylight stays.
func (r steady) see(place string, s scene, storm bool) scene {
	if !storm {
		delete(r, place)
		return s
	}
	last := append(r[place], s)
	last = last[max(len(last)-3, 0):]
	r[place] = last
	for _, o := range last {
		if o.sky.mix(o.ground, .4).value() < s.sky.mix(s.ground, .4).value() {
			s = o
		}
	}
	return s
}

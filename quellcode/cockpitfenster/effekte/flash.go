package effekte

import (
	"math"
	"time"
)

// Strobe says how bright the frame is in the flash of the strobe lights at this moment, 0 to 1, and when that changes next.
// Those of the A320 flash twice, once a second. Daylight is 0 at night and 1 at noon. One only sees them in the cockpit when
// something outside throws the light back.
func Strobe(s Sim, daylight float64, at time.Duration) (level float64, next time.Duration) {
	const second = time.Second
	if !s.Strobe {
		return 0, second
	}
	back := 0.
	switch {
	case s.Cloud:
		back = .55
	case s.See > 0 && s.See < 3000:
		back = .38
	case s.Rain > 0:
		back = .25
	case s.Ground:
		back = .08
	}
	if back *= math.Pow(1-part(daylight), 2); back < .02 {
		return 0, second
	}
	const on, gap = 60 * time.Millisecond, 130 * time.Millisecond
	switch t := at % second; {
	case t < on:
		return back, on - t
	case t < on+gap:
		return 0, on + gap - t
	case t < on+gap+on:
		return back, on + gap + on - t
	default:
		return 0, second - t
	}
}

// Lightning finds a flash in how bright the picture of the simulator is, looked at about ten times a second. So the frame
// lights up with the lightning that the simulator shows, and never without one.
type Lightning struct {
	usual, level float64
	lasts        float64 // seconds that it has been bright
	known        int
}

// Worth tells whether there could be lightning that one would see on the frame. Looking costs time.
func Worth(s Sim, daylight float64) bool {
	return s.On && (s.Rain > .5 || s.Cloud) && daylight < .5
}

// See takes the mean brightness, 0 to 1, and returns that of the frame.
func (l *Lightning) See(bright, dt float64) float64 {
	if l.known < 5 { // first it has to know what is usual
		if l.known == 0 {
			l.usual = bright
		}
		l.usual += (bright - l.usual) / 2
		l.known++
		return 0
	}
	jump := bright - l.usual
	if jump > .05 && jump > .3*l.usual {
		if l.lasts += dt; l.lasts > .7 { // a menu has closed, or the landing lights are on
			*l = Lightning{usual: bright, known: l.known}
			return 0
		}
		l.level = max(l.level, min(.35+2.2*jump, 1))
		l.usual += jump * min(dt/2.5, 1) // a light that stays is no lightning
	} else {
		l.lasts = 0
		l.usual += jump * min(dt/.6, 1)
		if l.level *= math.Exp(-dt / .12); l.level < .03 {
			l.level = 0
		}
	}
	return l.level
}

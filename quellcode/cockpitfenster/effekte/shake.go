package effekte

import "math"

// A Shake moves the frame up and down a little, as the seat would move the pilot. It is a weight on a spring that the load
// factor pulls at.
type Shake struct {
	x, v, mean float64
	ground     bool
	known      bool
}

// MostShake is the largest movement as a share of the height of the monitor. The windows need that much more above and below.
const MostShake = .012

// Step lets time pass and returns the movement, to be multiplied by the height of the monitor. Up is positive. It is exactly 0
// while nothing shakes.
func (k *Shake) Step(s Sim, on bool, dt float64) float64 {
	if !on || !s.On || s.G == 0 {
		*k = Shake{}
		return 0
	}
	if !k.known {
		*k = Shake{mean: s.G, ground: s.Ground, known: true}
	}
	k.mean += (s.G - k.mean) * min(dt/1.2, 1) // the load of a turn is no bump
	pull := s.G - k.mean
	if s.Ground && !k.ground {
		hit := min(math.Abs(s.Touch)/8, 1) // 480 feet a minute is firm
		k.v -= (.15 + hit) * MostShake * 28
	}
	k.ground = s.Ground
	if math.Abs(pull) < .05 {
		pull = 0
	}
	const stiff, damp, gain = 28 * 28, 2 * .28 * 28, 500
	for left := min(dt, .2); left > 0; left -= .004 {
		h := min(left, .004)
		k.v += (-stiff*k.x - damp*k.v - gain*pull*MostShake/.35) * h
		k.x += k.v * h
	}
	k.x = min(max(k.x, -MostShake), MostShake)
	if pull == 0 && math.Abs(k.x) < MostShake*.03 && math.Abs(k.v) < MostShake {
		k.x, k.v = 0, 0
	}
	return k.x
}

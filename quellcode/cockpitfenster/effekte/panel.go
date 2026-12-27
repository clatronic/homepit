package effekte

import (
	"math"

	"cockpitfenster/cockpit"
)

// Inside returns the same cockpit in the light of its own instruments. Drawn with the same View it gives the picture that is
// added to the frame at night.
func Inside(m *cockpit.Mesh) *cockpit.Mesh {
	type spot struct {
		at    cockpit.Vec
		k     float32
		reach float32
	}
	// metres right of the captain's eyes, above and ahead of the eyepoint in cameras.cfg
	at := func(x, y, z float32) cockpit.Vec { return cockpit.Vec{m.Eye[0] - x, m.Eye[1] + y, m.Eye[2] + z} }
	spots := []spot{
		{at(-.02, .42, -1.95), 1, .42}, {at(.52, .40, -1.95), .9, .42}, {at(1.07, .42, -1.95), 1, .42}, // the screens
		{at(.52, .62, -1.80), .5, .35},  // the FCU
		{at(.52, 1.35, -2.55), .35, .6}, // overhead panel
		{at(.52, .10, -2.45), .4, .5},   // pedestal
	}
	normal := make([]cockpit.Vec, len(m.P))
	for _, t := range m.T {
		n := m.P[t[1]].Sub(m.P[t[0]]).Cross(m.P[t[2]].Sub(m.P[t[0]])).Mul(-1)
		for _, i := range t {
			normal[i] = normal[i].Add(n)
		}
	}
	out := &cockpit.Mesh{Eye: m.Eye, Paint: m.Paint, P: m.P, Kind: m.Kind, T: m.T, Light: make([]uint8, len(m.P))}
	for i, p := range m.P {
		n := normal[i].Mul(1 / max(normal[i].Len(), 1e-9))
		var l float32
		for _, s := range spots {
			d := s.at.Sub(p)
			far := max(d.Len(), .05)
			// The light comes from a wide area and from all that it falls on, so also at a slant.
			face := max(.18+.82*n.Dot(d)/far, .05)
			fall := 1 + far*far/(s.reach*s.reach)
			l += .55 * s.k * face / (fall * fall)
		}
		out.Light[i] = uint8(255 * min(math.Pow(float64(l)/1.7, 1/2.2), 1))
	}
	return out
}

// Glow is the colour in which Inside is added to the frame.
func Glow(s Sim, daylight float64) Color {
	dark := 1 - .75*part(daylight)
	c := scale(Color{.42, .74, 1}, .17*math.Pow(s.Panel, .6))          // warm flood light, as bright as on the A32NX's posts
	c = sum(c, scale(Color{1, .74, .52}, .07*math.Pow(s.Screens, .6))) // the blue of the screens
	c = sum(c, scale(Color{.80, .93, 1}, .45*math.Pow(s.Dome, .6)))
	return scale(c, dark)
}

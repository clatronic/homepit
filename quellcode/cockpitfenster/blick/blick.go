// Package blick turns the pilot's head into the view of the simulator's camera: a small turn of the head is a large one of the
// view, and a head that is nearly still keeps it still.
package blick

import "math"

// A Pose is what the phone tells about the head, see kopf/funk.go of HomePit: centimetres from the camera to the middle
// between the eyes, x to the right in the picture, y down, z away; pitch, yaw and roll in radians. The camera looks at the
// pilot, so its right is the pilot's left. Seen by the pilot, pitch goes down and yaw to the right.
type Pose struct{ x, y, z, pitch, yaw, roll float64 }

// At puts a pose together.
func At(x, y, z, pitch, yaw, roll float64) Pose { return Pose{x, y, z, pitch, yaw, roll} }

// A View is how the simulator's camera moves from its place, seen by the pilot: centimetres and degrees.
type View struct{ Right, Up, Ahead, YawRight, PitchUp, RollRight float64 }

func (v *View) all() [6]*float64 {
	return [6]*float64{&v.Right, &v.Up, &v.Ahead, &v.YawRight, &v.PitchUp, &v.RollRight}
}

// Settings say how the view goes along.
type Settings struct {
	Turn    float64 // how many times further the view turns than the head
	Nod     float64
	Move    float64 // 1 is as far as the head really moves
	Calm    float64 // 1 is normal, more is calmer and slower
	High    float64 // where the pilot sits, in centimetres from the simulator's own place
	Forward float64
	Side    float64
}

// Usual is what suits a pilot in front of monitors.
var Usual = Settings{Turn: 2.6, Nod: 1.8, Move: 1, Calm: 1}

// Sound has every value in its limits.
func (s Settings) Sound() Settings {
	fit := func(v, lo, hi float64) float64 {
		if !(v >= lo) { // also what is no number
			return lo
		}
		return min(v, hi)
	}
	return Settings{fit(s.Turn, 0, 8), fit(s.Nod, 0, 8), fit(s.Move, 0, 5), fit(s.Calm, .2, 10), fit(s.High, -30, 30), fit(s.Forward, -30, 30), fit(s.Side, -30, 30)}
}

const (
	collect = .95 // seconds that phone and head are still before their place is the usual one, however many poses come in them
	patient = 1.5 // seconds without a face until the view goes home
	away    = 5   // seconds without a face, after them the usual place is looked for again: the phone may stand elsewhere
)

// A Steer turns poses into the view. Take may come in bursts, Step is called at an even pace.
type Steer struct {
	Set    Settings
	Paused bool // the view goes home and stays there
	Rests  bool // the same at once, as long as the simulator does not show its cockpit
	first  []Pose
	when   []float64 // these came
	clock  float64
	tried  float64 // seconds that the usual place has been looked for
	usual  Pose
	on     bool // the usual place is known
	want   View
	have   View
	seat   View    // smoothed too
	lost   float64 // seconds without a face
	head   float64 // degrees to the right
}

// Center takes the place where the head is next as the usual one.
func (s *Steer) Center() { s.on, s.first, s.when, s.tried = false, nil, nil, 0 }

// Head is how far it is turned, in degrees to the right of the usual place.
func (s *Steer) Head() float64 {
	if !s.on || s.lost > patient {
		return 0
	}
	return s.head
}

// settled tells whether the last poses are close together. Who never sits still gets his place all the same, a bit later.
func (s *Steer) settled() bool {
	if n := len(s.first); n < 10 || s.when[n-1]-s.when[0] < collect {
		return false
	}
	loose := min(1+s.tried/5, 4)
	lo, hi := s.first[0], s.first[0]
	for _, p := range s.first {
		p.yaw = lo.yaw + turn(p.yaw-lo.yaw)
		lo = Pose{min(lo.x, p.x), min(lo.y, p.y), min(lo.z, p.z), min(lo.pitch, p.pitch), min(lo.yaw, p.yaw), 0}
		hi = Pose{max(hi.x, p.x), max(hi.y, p.y), max(hi.z, p.z), max(hi.pitch, p.pitch), max(hi.yaw, p.yaw), 0}
	}
	return max(hi.x-lo.x, hi.y-lo.y, hi.z-lo.z) < 1.5*loose && max(hi.pitch-lo.pitch, hi.yaw-lo.yaw) < 3*math.Pi/180*loose
}

// Take is given each pose with a face.
func (s *Steer) Take(p Pose) {
	if s.lost > away && s.on {
		s.Center()
	} else if s.lost > .3 {
		s.first, s.when = nil, nil
	}
	s.lost = 0
	if !s.on {
		s.first, s.when = append(s.first, p), append(s.when, s.clock)
		for len(s.first) > 10 && s.clock-s.when[1] >= collect {
			s.first, s.when = s.first[1:], s.when[1:]
		}
		if !s.settled() {
			return
		}
		s.usual, s.on, s.first, s.when = mean(s.first), true, nil, nil
	}
	u := s.usual
	// The pilot looks at the middle monitor in the usual place. His right and ahead come from there, up is up.
	sin, cos := math.Sincos(u.yaw)
	dx, dz := p.x-u.x, p.z-u.z
	k := s.Set.Move
	const deg = 180 / math.Pi
	s.head = turn(p.yaw-u.yaw) * deg
	s.want = View{
		Right:    limit(-(cos*dx-sin*dz)*k, 30),
		Up:       limit(-(p.y-u.y)*k, 25),
		Ahead:    limit(-(sin*dx+cos*dz)*k, 35),
		YawRight: limit(bend(s.head, s.Set.Turn), 150),
		PitchUp:  limit(bend(-(p.pitch-u.pitch)*deg, s.Set.Nod), 80),
	}
}

// bend leaves the view nearly still while the pilot looks straight ahead, and lets it go further the more he turns.
func bend(deg, gain float64) float64 {
	const still = 6
	a := math.Abs(deg)
	return gain * deg * a / (a + still)
}

// Small tells whether the camera is back in its place, as far as anybody can see.
func (v View) Small() bool {
	for _, p := range v.all() {
		if math.Abs(*p) > .05 {
			return false
		}
	}
	return true
}

func limit(v, most float64) float64 { return min(max(v, -most), most) }

func turn(a float64) float64 { return math.Remainder(a, 2*math.Pi) }

// How the view follows: slowly while it is nearly there, so that trembling does not show, and quickly when it is far off.
// near and far are in centimetres for the first three, in degrees for the others.
var pace = [6]struct{ near, far float64 }{{.3, 4}, {.3, 4}, {.6, 6}, {1.6, 14}, {1.3, 12}, {.6, 8}}

const slow, quick = .12, 7. // hertz

// Step is the view after dt seconds.
func (s *Steer) Step(dt float64) View {
	s.lost += dt
	if s.clock += dt; !s.on && s.lost < .3 {
		s.tried += dt
	}
	if s.Rests {
		s.have, s.seat = View{}, View{}
		return View{}
	}
	want := s.want
	home := !s.on || s.Paused || s.lost > patient
	if home {
		want = View{}
	}
	to := want.all()
	for i, h := range s.have.all() {
		off := *to[i] - *h
		k := min(max((math.Abs(off)-pace[i].near)/(pace[i].far-pace[i].near), 0), 1)
		hz := slow + (quick-slow)*k*k*(3-2*k)
		if home {
			hz = .6
		}
		*h += off * (1 - math.Exp(-2*math.Pi*hz*dt/s.Set.Calm))
	}
	sit := View{Right: s.Set.Side, Up: s.Set.High, Ahead: s.Set.Forward}
	if s.Paused {
		sit = View{}
	}
	k := 1 - math.Exp(-2*math.Pi*dt)
	s.seat.Right += (sit.Right - s.seat.Right) * k
	s.seat.Up += (sit.Up - s.seat.Up) * k
	s.seat.Ahead += (sit.Ahead - s.seat.Ahead) * k
	v := s.have
	const most = 48 // the library ends at 50
	v.Right, v.Up, v.Ahead = limit(v.Right+s.seat.Right, most), limit(v.Up+s.seat.Up, most), limit(v.Ahead+s.seat.Ahead, most)
	return v
}

func mean(all []Pose) (m Pose) {
	k, first := 1/float64(len(all)), all[0]
	for _, p := range all {
		m.x, m.y, m.z = m.x+p.x*k, m.y+p.y*k, m.z+p.z*k
		m.pitch, m.yaw, m.roll = m.pitch+p.pitch*k, m.yaw+turn(p.yaw-first.yaw)*k, m.roll+turn(p.roll-first.roll)*k
	}
	m.yaw, m.roll = m.yaw+first.yaw, m.roll+first.roll
	return m
}

// Freetrack gives the view in the units of the shared memory: radians to the left, down and to the left, millimetres to the
// left, up and back. The signs are those that opentrack uses.
func (v View) Freetrack() (yaw, pitch, roll, x, y, z float32) {
	const rad = math.Pi / 180
	yaw, pitch, roll = float32(-v.YawRight*rad), float32(-v.PitchUp*rad), float32(-v.RollRight*rad)
	x, y, z = float32(-v.Right*10), float32(v.Up*10), float32(-v.Ahead*10)
	if yaw == 0 && pitch == 0 && roll == 0 && x == 0 && y == 0 && z == 0 {
		y = .001 // all zeros mean that there is no tracker
	}
	return
}

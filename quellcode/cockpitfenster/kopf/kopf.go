package kopf

import (
	"math"
	"sync"
	"time"
)

// A Shift is how far the eyes have moved from their usual place, in metres: to the right, up, and ahead towards the middle monitor.
type Shift struct{ Right, Up, Ahead float64 }

// A State is what the page shows.
type State struct {
	Camera string // name of the camera in use, empty if there is none
	Fault  string // why it does not run
	Face   bool
	Set    bool    // the usual place is known
	Away   float64 // centimetres from the camera to the eyes
	Shift  Shift
	Rate   float64 // pictures a second
}

// A Tracker follows the head from picture to picture. The first moments with a face, and those after Center, set the usual place.
type Tracker struct {
	strength float64

	mu     sync.Mutex
	find   finder
	guess  *place
	state  State
	usual  place
	first  []place // collected for the usual place
	calm   [3]calm
	last   time.Time // picture
	seen   time.Time // face
	held   vec
	anew   bool
	period float64
}

const (
	collect = 25 // pictures for the usual place
	patient = 2 * time.Second
	home    = 1.2 // seconds in which the frames go back when nobody is there
)

// SetStrength says how far the frames go along: 1 is as in a real cockpit.
func (t *Tracker) SetStrength(k float64) {
	t.mu.Lock()
	t.strength = k
	t.mu.Unlock()
}

// Center takes the place where the head is now as the usual one.
func (t *Tracker) Center() {
	t.mu.Lock()
	t.anew = true
	t.mu.Unlock()
}

func (t *Tracker) State() State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state
}

// report notes whether the camera runs.
func (t *Tracker) report(camera, fault string) {
	t.mu.Lock()
	if t.state.Camera, t.state.Fault = camera, fault; fault != "" || camera == "" {
		t.state.Face = false
	}
	t.mu.Unlock()
}

// A Pose is what one picture tells about the head.
type Pose struct {
	OK bool
	place
}

// see looks for the head in a picture.
func (t *Tracker) see(p Picture) (o Pose) {
	f, ok := t.find.find(p)
	if ok {
		// Usual webcams see about 66 degrees in width at 16:9. Sideways and up the result does not depend on it.
		var miss float64
		o.place, miss = solve(f, float64(p.W)/2, float64(p.H)/2, 1.37*float64(p.H), t.guess)
		o.OK = miss < 12
	}
	if t.guess = nil; o.OK {
		t.guess = &o.place
	}
	return o
}

// Take follows the next pose and returns the new shift.
func (t *Tracker) Take(o Pose, now time.Time) Shift {
	at, ok := o.place, o.OK
	t.mu.Lock()
	defer t.mu.Unlock()
	dt := min(max(now.Sub(t.last).Seconds(), .005), .5)
	t.last = now
	if t.period += (dt - t.period) * .1; t.period > 0 {
		t.state.Rate = 1 / t.period
	}
	if t.anew {
		t.anew, t.first, t.state.Set = false, nil, false
	}
	if t.state.Face = ok; !ok {
		if now.Sub(t.seen) > patient { // back to the middle, softly
			t.held = t.held.mul(math.Exp(-dt / home * 2))
			for i := range t.calm {
				t.calm[i] = calm{}
			}
		}
		return t.give()
	}
	away := now.Sub(t.seen)
	t.seen, t.state.Away = now, at.at[2]
	if !t.state.Set {
		if t.first = append(t.first, at); len(t.first) < collect {
			t.held = t.held.mul(math.Exp(-dt * 4))
			return t.give()
		}
		t.usual, t.state.Set, t.first = mean(t.first), true, nil
		for i := range t.calm {
			t.calm[i] = calm{}
		}
	}
	// The head looks at the middle monitor in the usual place, so its own axes there are those of the cockpit.
	m := place{pitch: min(max(t.usual.pitch, -.6), .6), yaw: t.usual.yaw}.turn()
	d := at.at.sub(t.usual.at)
	move := vec{m[0][0]*d[0] + m[1][0]*d[1] + m[2][0]*d[2], m[0][1]*d[0] + m[1][1]*d[1] + m[2][1]*d[2], m[0][2]*d[0] + m[1][2]*d[1] + m[2][2]*d[2]}
	want := vec{-move[0], -move[1], -move[2]} // the camera looks at the pilot: its right is the left of the cockpit
	// Who looks down at the pedestal seems to be further away than he is.
	if down := math.Abs(at.pitch-t.usual.pitch) - .15; down > 0 {
		k := max(1-down*8, 0)
		want[2] = t.calm[2].v + (want[2]-t.calm[2].v)*k
	}
	if away > patient { // from the middle to where he is now, softly
		for i := range t.calm {
			t.calm[i] = calm{v: t.held[i], on: true}
		}
	}
	for i := range want {
		cut, react, play := 1.1, .10, .15 // hertz, hertz per cm/s, centimetres
		if i == 2 {
			cut, react, play = .5, .035, .5
		}
		v := t.calm[i].next(want[i], dt, cut, react)
		if off := v - t.held[i]; math.Abs(off) > play { // small steps do not count, a still head keeps the frames still
			t.held[i] = v - math.Copysign(play, off)
		}
		t.held[i] = min(max(t.held[i], -40), 40)
	}
	return t.give()
}

// Limits in centimetres. Further on the eyes would touch the post beside the window.
var most = [3]float64{24, 11, 15}

const back = 8 // nobody leans far back, but a bowed head looks as if

func (t *Tracker) give() Shift {
	k := t.strength
	if k <= 0 {
		k = 1
	}
	// All directions share the limit: far to the side and far ahead at once is too much.
	limit, far := most, 0.
	if t.held[2] < 0 {
		limit[2] = back
	}
	for i, v := range t.held {
		far += v * k / limit[i] * v * k / limit[i]
	}
	if far = math.Sqrt(far); far > 0 {
		k *= soft(far, 1) / far
	}
	t.state.Shift = Shift{t.held[0] * k / 100, t.held[1] * k / 100, t.held[2] * k / 100}
	return t.state.Shift
}

// soft leaves the first two thirds alone and then bends towards the limit, so that nothing stops abruptly.
func soft(v, most float64) float64 {
	a, from := math.Abs(v), most*2/3
	if a <= from {
		return v
	}
	rest := most - from
	return math.Copysign(from+rest*math.Tanh((a-from)/rest), v)
}

func mean(all []place) (p place) {
	k := 1 / float64(len(all))
	for _, q := range all {
		p.at = p.at.add(q.at.mul(k))
		p.pitch, p.yaw, p.roll = p.pitch+q.pitch*k, p.yaw+q.yaw*k, p.roll+q.roll*k
	}
	return p
}

// calm is the one euro filter: slow while the head rests, quick when it moves.
type calm struct {
	v, speed float64
	on       bool
}

func (c *calm) next(v, dt, cut, react float64) float64 {
	if !c.on {
		c.v, c.speed, c.on = v, 0, true
		return v
	}
	share := func(hz float64) float64 { r := 2 * math.Pi * hz * dt; return r / (1 + r) }
	c.speed += ((v-c.v)/dt*share(cut) - c.speed) * share(1.5)
	c.v += (v - c.v) * share(cut+react*math.Abs(c.speed))
	return c.v
}

// Values are where the head is, as pack sends it: centimetres from the camera, x to the right in the picture, y down and z away,
// then pitch, yaw and roll in radians.
func (o Pose) Values() (x, y, z, pitch, yaw, roll float64) {
	return o.at[0], o.at[1], o.at[2], o.pitch, o.yaw, o.roll
}

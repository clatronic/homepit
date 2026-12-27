package cockpit

import "math"

// An Adjust moves a point of view: Near closer to the window, High up, Side to the right, all in centimetres, and Turn to
// the right in degrees. Light makes the frame brighter, in percent; it does not matter for the view.
type Adjust struct{ Near, High, Side, Turn, Light float64 }

// Limits of an Adjust.
var Most = Adjust{Near: 20, High: 12, Side: 30, Turn: 25, Light: 60}

func (a Adjust) Within() Adjust {
	in := func(v, most float64) float64 {
		if v != v {
			return 0
		}
		return min(max(v, -most), most)
	}
	return Adjust{in(a.Near, Most.Near), in(a.High, Most.High), in(a.Side, Most.Side), in(a.Turn, Most.Turn), in(a.Light, Most.Light)}
}

// A Desk is how the pilot's monitors stand: how wide each picture is for its height, and the gap between two pictures as a
// share of the middle one's height.
type Desk struct {
	Left, Middle, Right, Gap float64
	FarLeft, FarRight        float64 // further out than those, 0 without
}

// Usual is a wide monitor between two ordinary ones.
var Usual = Desk{Left: 16. / 9, Middle: 43. / 18, Right: 16. / 9, Gap: .03}

// An Eye is a point of view as in a View: metres to the right and ahead. Away is how far the glass is, no Adjust comes
// closer to it, and Turn where the eye looks, in degrees to the right.
type Eye struct{ X, Z, Away, Turn float64 }

// A Plane is an aircraft whose windows the monitors show. Two eyes: Front sits in front of the captain's front window. The
// middle and the right monitor share it, so the post between them and the ceiling run on without a step. Side looks through
// the captain's side window. Where they look and how high the picture is depends on the monitors, where they are does not.
type Plane struct {
	Name        string
	Model       func() *Mesh
	Wipers      func() []*Wiper // nil without
	EyeHeight   float64
	Front, Side Eye
	Half        float64 // degrees from the front eye's view to the post on either side of the window
	Edge        float64 // where the side eye's picture ends, on the post
	Seat        Eye     // the pilot's own eyes, SeatHeight above the eyepoint: from there it looks as in the simulator's cockpit
	SeatHeight  float64
}

const plainHeight = .807

var plainFront = Eye{X: .164, Z: -2.255, Away: .70, Turn: -14}

// Plain has frames of our own, for an aircraft whose model cannot be read. Its eyes lie where they were chosen by hand with
// the pilot for FlyByWire's A32NX, see A32NX, and the windows of all aircraft are brought to where its windows are.
var Plain = &Plane{Name: "Neutral", Model: plain, Wipers: plainWipers, EyeHeight: plainHeight,
	Front: plainFront, Half: 37.82, Side: Eye{X: -.06, Z: -2.235, Away: .55}, Edge: -36,
	Seat: Eye{X: -.045, Z: -2.274, Away: .72}, SeatHeight: .77}

// Bare is the same aircraft without frames: only the captain's wiper is left, and the
// glass goes to the edge of each monitor. The other wiper would hang in the air, one sees where its arm ends.
func (p *Plane) Bare() *Plane {
	b, m := *p, &Mesh{Eye: p.Model().Eye}
	b.Model = func() *Mesh { return m }
	if p.Wipers != nil {
		var own []*Wiper
		for _, w := range p.Wipers() {
			if w.Left {
				own = append(own, w)
			}
		}
		b.Wipers = func() []*Wiper { return own }
	}
	return &b
}

// Eye0 is the eyepoint that Plain and its numbers count from.
var Eye0 = Vec{.5252, 1.3276, 13.3261}

// A32NX has the eyes chosen by hand, for a model whose cameras.cfg counts from eye.
func A32NX(name string, eye Vec) *Plane {
	p := *Plain
	x, y, z := float64(eye[0]-Eye0[0]), float64(eye[1]-Eye0[1]), float64(eye[2]-Eye0[2])
	p.Name, p.Model, p.Wipers = name, nil, nil
	p.EyeHeight -= y
	p.SeatHeight -= y
	for _, e := range []*Eye{&p.Front, &p.Side, &p.Seat} {
		e.X, e.Z = e.X+x, e.Z-z
	}
	return &p
}

func deg(rad float64) float64 { return rad * 180 / math.Pi }

// Height is that of the frames' picture in degrees: The front window fills the middle monitor from post to post.
func (p *Plane) Height(d Desk) float64 {
	return min(max(2*deg(math.Atan(math.Tan(p.Half*math.Pi/180)/d.Middle)), 20), 62)
}

func half(height, aspect float64) float64 {
	return deg(math.Atan(math.Tan(height*math.Pi/360) * aspect))
}

// Between is how many degrees apart the middles of two pictures of this height are if they join at the gap.
func (d Desk) Between(height, aspect float64) float64 {
	t := math.Tan(height * math.Pi / 360)
	return deg(math.Atan(t*(d.Middle+2*d.Gap))) + half(height, aspect)
}

// Beyond is the same for an outer picture and the one next to it, further out.
func (d Desk) Beyond(height, inner, outer float64) float64 {
	return deg(math.Atan(math.Tan(height*math.Pi/360)*(inner+2*d.Gap))) + half(height, outer)
}

// Look returns the point of view for a window.
func (p *Plane) Look(place string, d Desk, adjust ...Adjust) View {
	h := p.Height(d)
	eye := p.Front
	ahead, turn := eye.Turn, eye.Turn
	switch place {
	case "links", "links2":
		eye = p.Side
		turn = p.Edge - half(h, d.Left)
		ahead = turn
		if place == "links2" {
			turn -= d.Beyond(h, d.Left, d.FarLeft)
		}
	case "rechts", "rechts2":
		turn += d.Between(h, d.Right)
		if place == "rechts2" {
			turn += d.Beyond(h, d.Right, d.FarRight)
		}
	}
	return eye.look(p.EyeHeight, h, ahead, turn, adjust)
}

// Outside is the picture of the landscape: its height, and how far outwards the outer monitors look, in degrees.
type Outside struct{ Height, Left, Right, FarLeft, FarRight float64 }

// FromSeat returns the point of view for a window from the pilot's seat. All monitors share it, and the frames are exactly as
// large as the landscape behind them, so nothing jumps when the pilot changes between this and the simulator's cockpit.
func (p *Plane) FromSeat(place string, out Outside, adjust ...Adjust) View {
	turn := map[string]float64{"links": -out.Left, "rechts": out.Right, "links2": -out.FarLeft, "rechts2": out.FarRight}[place]
	return p.Seat.look(p.SeatHeight, out.Height, 0, turn, adjust)
}

// The places in the cockpit that FromPlace knows. Between both pilots the middle post stands in the middle.
const (
	Captain = iota + 1
	Middle
	Copilot
)

// FromPlace is FromSeat for one of these places.
func (p *Plane) FromPlace(chair int, place string, out Outside, adjust ...Adjust) View {
	q := *p
	switch chair {
	case Middle:
		q.Seat.X = p.middle()
	case Copilot:
		q.Seat.X = 2*p.middle() - q.Seat.X
	}
	return q.FromSeat(place, out, adjust...)
}

// middle is how far right of the eyepoint the aircraft has its middle.
func (p *Plane) middle() float64 { return float64(p.Model().Eye[0]) }

// Own gives the right monitor a window of its own, too: the first officer's front window, seen as the captain's in the
// middle. The one beyond it has the first officer's side window.
func (p *Plane) Own(place string, d Desk, adjust ...Adjust) View {
	if place == "rechts2" {
		h, eye := p.Height(d), p.Side
		eye.X = 2*p.middle() - eye.X
		turn := half(h, d.FarRight) - p.Edge
		return eye.look(p.EyeHeight, h, turn, turn, adjust)
	}
	if place != "rechts" {
		return p.Look(place, d, adjust...)
	}
	eye := p.Front
	eye.X, eye.Turn = 2*p.middle()-eye.X, -eye.Turn
	return eye.look(p.EyeHeight, p.Height(Desk{Middle: d.Right}), eye.Turn, eye.Turn, adjust)
}

// look moves the eye as the pilot wants. ahead is where closer is, turn where it looks.
func (eye Eye) look(y, height, ahead, turn float64, adjust []Adjust) View {
	near, side, more := 0., 0., 0.
	for _, a := range adjust {
		a = a.Within()
		near += a.Near / 100
		side += a.Side / 100
		more += a.Turn
		y += a.High / 100
	}
	s, c := math.Sincos(ahead * math.Pi / 180)
	near = min(near, eye.Away-.15)
	return View{X: eye.X + near*s + side*c, Y: y, Z: eye.Z + near*c - side*s, Height: height, Turn: turn + more}
}

// Slide is how far something on the glass moves in the picture when the eye goes from one point of view to another that looks
// the same way, in pixels to the right and down. The panes are not flat before the eye, this is what holds in their middle.
func (p *Plane) Slide(from, to View, height int) (x, y float64) {
	s, c := math.Sincos(to.Turn * math.Pi / 180)
	dx, dz := to.X-from.X, to.Z-from.Z
	f := float64(height) / 2 / math.Tan(to.Height*math.Pi/360) / max(p.Front.Away, .3)
	return -(dx*c - dz*s) * f, (to.Y - from.Y) * f
}

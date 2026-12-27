package effekte

// An Ice is how much of the glass is covered, by ice outside and by mist inside. 0 is clear, 1 is all covered.
type Ice struct {
	Frost, Mist float64
	known       bool
}

const (
	Auto = iota // as in the simulator
	On          // always, to look at it
	Off
)

const minute = 60.

// Step lets time pass.
func (i *Ice) Step(s Sim, how int, dt float64) {
	switch how {
	case Off:
		*i = Ice{}
		return
	case On:
		i.known = false
		i.Frost, i.Mist = toward(i.Frost, .62, dt/4), toward(i.Mist, .5, dt/4)
		return
	}
	if !s.On {
		*i = Ice{}
		return
	}
	cold := s.Air < 1.5
	if !i.known {
		i.known = true
		i.Frost, i.Mist = 0, 0
		if cold && s.Ground && !s.Heat { // it has stood there all night
			i.Frost, i.Mist = min(.45-s.Air*.05, .95), .35
		}
	}
	switch {
	case s.Heat:
		i.Frost, i.Mist = toward(i.Frost, 0, dt/(1.3*minute)), toward(i.Mist, 0, dt/(.7*minute))
	case cold && (s.Cloud || s.Rain > 0 || s.Ice > .02):
		most := 1.
		if s.Air > 0 { // wet snow and fog freeze on a cold pane, but do not cover all of it
			most = .5
		}
		i.Frost = toward(i.Frost, max(most, min(i.Frost, 1)), dt/(4*minute))
	case cold && s.Ground:
		i.Frost = toward(i.Frost, .6, dt/(20*minute))
	case s.Air > 3:
		i.Frost = toward(i.Frost, 0, dt/(2*minute))
	default: // it slowly goes into the dry air
		i.Frost = toward(i.Frost, 0, dt/(15*minute))
	}
	if !s.Heat {
		to := 0.
		if s.Air < 8 {
			to = .45
			if s.Cloud || s.Rain > 0 {
				to = .75
			}
		}
		i.Mist = toward(i.Mist, to, dt/(5*minute))
	}
}

func toward(v, to, by float64) float64 {
	if v < to {
		return min(v+by, to)
	}
	return max(v-by, to)
}

package sim

import "math"

// Order is one step of a pilot's script.
type Order struct {
	Op byte // 'g' go to, 'd' dash at, 'h' hold the action aiming at, 'w' wait, 'u' wait until, 'a' act once
	P  Vec  // where
	N  int  // ticks (wait, hold) or the tick to wait until
}

// Go, Dash, Hold, Wait, Until and Act make orders.
func Go(x, y float64) Order          { return Order{Op: 'g', P: Vec{x, y}} }
func Dash(x, y float64) Order        { return Order{Op: 'd', P: Vec{x, y}} }
func Hold(x, y float64, n int) Order { return Order{Op: 'h', P: Vec{x, y}, N: n} }
func Wait(n int) Order               { return Order{Op: 'w', N: n} }
func Until(sec float64) Order        { return Order{Op: 'u', N: int(math.Round(sec * TPS))} }
func Act(x, y float64) Order         { return Order{Op: 'a', P: Vec{x, y}} }

// Pilot plays a self from a script, with keys like a person's (eight
// directions) and the mouse aimed exactly. Levels' solutions are pilots.
type Pilot struct {
	Role   Role
	Orders []Order
	i, n   int
	aim    Vec
	acted  bool
	wait   int
}

// Done reports whether every order has been carried out.
func (p *Pilot) Done() bool { return p.i >= len(p.Orders) }

// Next gives the input for this tick, for a self at me at the given tick.
func (p *Pilot) Next(self *Self, tick int) Input {
	me := self.P
	if p.wait > 0 {
		p.wait--
		return p.in(0, false)
	}
	for p.i < len(p.Orders) {
		o := p.Orders[p.i]
		switch o.Op {
		case 'g':
			d := o.P.Sub(me)
			if d.Len() < 0.2 {
				p.i++
				continue
			}
			return p.in(keysToward(d), false)
		case 'd', 'a':
			if o.Op == 'd' && !p.acted && (self.Cool > 0 || self.Dashing()) {
				p.aim = o.P
				return p.in(0, false) // wait until the dash is ready
			}
			if !p.acted {
				p.acted = true
				p.aim = o.P
				return p.in(0, true)
			}
			p.acted = false
			p.i++
			if o.Op == 'd' {
				p.wait = DashTicks
				return p.in(0, false)
			}
			continue
		case 'h':
			p.aim = o.P
			if p.n < o.N {
				p.n++
				return p.in(0, true)
			}
			p.n = 0
			p.i++
			continue
		case 'w':
			if p.n < o.N {
				p.n++
				return p.in(0, false)
			}
			p.n = 0
			p.i++
			continue
		case 'u':
			if tick < o.N {
				return p.in(0, false)
			}
			p.i++
			continue
		}
		p.i++
	}
	return p.in(0, false)
}

func (p *Pilot) in(keys uint8, act bool) Input {
	return Input{Keys: keys, Act: act, AimX: float32(p.aim.X), AimY: float32(p.aim.Y)}
}

// keysToward picks the eight-way keys closest to direction d. Close to the
// goal it uses one axis at a time so it doesn't wobble.
func keysToward(d Vec) uint8 {
	var k uint8
	ax, ay := math.Abs(d.X), math.Abs(d.Y)
	if ax > 0.12 && ax > ay*0.4 {
		if d.X > 0 {
			k |= Right
		} else {
			k |= Left
		}
	}
	if ay > 0.12 && ay > ax*0.4 {
		if d.Y > 0 {
			k |= Down
		} else {
			k |= Up
		}
	}
	return k
}

// Record plays pilots as successive loops of a level, keeping each, and
// returns the session after the last pilot's loop.
func Record(l *Level, pilots []Pilot) (*Session, error) {
	s, err := NewSession(l)
	if err != nil {
		return nil, err
	}
	for i := range pilots {
		p := &pilots[i]
		if !s.SetRole(p.Role) {
			return s, ErrNoSlot
		}
		s.Begin()
		for s.Phase == Playing {
			s.Step(p.Next(&s.W.Selves[s.Me()], s.W.Tick))
		}
		if s.Phase == Won {
			return s, nil
		}
		if i < len(pilots)-1 {
			if err := s.Keep(); err != nil {
				return s, err
			}
		}
	}
	return s, nil
}

package sim

import "math"

// Order is one step of a pilot's script.
type Order struct {
	Op byte    // see the functions that make orders
	P  Vec     // where
	N  int     // ticks (wait, hold), the tick to wait until, or a foe
	D  float64 // a distance or a length
	A  Vec     // where to aim while marching
}

// March walks to x, y holding the action (a ward) toward ax, ay.
func March(x, y, ax, ay float64) Order { return Order{Op: 'm', P: Vec{x, y}, A: Vec{ax, ay}} }

// GoNear walks toward foe f until within d of it.
func GoNear(f int, d float64) Order { return Order{Op: 'n', N: f, D: d} }

// DashFoe dashes at foe f where it is now, once the dash is ready.
func DashFoe(f int) Order { return Order{Op: 'f', N: f} }

// AtShot waits until turret f is about to fire (or has died).
func AtShot(f int) Order { return Order{Op: 's', N: f} }

// AimFoe holds the action (a ward) toward foe f for n ticks.
func AimFoe(f, n int) Order { return Order{Op: 'H', N: f, D: float64(n)} }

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
func (p *Pilot) Next(w *World, i int) Input {
	self := &w.Selves[i]
	me, tick := self.P, w.Tick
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
		case 'm':
			d := o.P.Sub(me)
			if d.Len() < 0.2 {
				p.i++
				continue
			}
			p.aim = o.A
			return p.in(keysToward(d), true)
		case 'n':
			f := &w.Foes[o.N]
			d := f.P.Sub(me)
			if !f.Alive || d.Len() <= o.D {
				p.i++
				continue
			}
			p.aim = f.P
			return p.in(keysToward(d), false)
		case 'f':
			f := &w.Foes[o.N]
			if !f.Alive {
				if p.acted { // it broke on our dash: let the dash finish
					p.wait = DashTicks
				}
				p.acted = false
				p.i++
				continue
			}
			p.aim = f.P
			if self.Cool > 0 || self.Dashing() {
				return p.in(0, false)
			}
			if !p.acted {
				p.acted = true
				return p.in(0, true)
			}
			p.acted = false
			p.i++
			p.wait = DashTicks
			return p.in(0, false)
		case 's':
			f := &w.Foes[o.N]
			if !f.Alive || f.Lock >= TurretLock-1 {
				p.i++
				continue
			}
			return p.in(0, false)
		case 'H':
			f := &w.Foes[o.N]
			p.aim = f.P
			if p.n < int(o.D) {
				p.n++
				return p.in(0, true)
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
			s.Step(p.Next(s.W, s.Me()))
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

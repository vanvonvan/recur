package ui

import (
	"math"
	"math/rand/v2"

	"github.com/vanvonvan/recur/internal/render"
	"github.com/vanvonvan/recur/internal/sim"
)

const dt = 1.0 / 60

const trailLen = 26

// fx is everything that is only for the eye: sparks, rings, trails, shake
// and flashes, made from the world's events.
type fx struct {
	pops   []pop
	parts  []render.Particle
	rings  []render.Ring
	trails [][]sim.Vec
	shake  float64 // strength, in units
	flash  render.RGB
	flashA float64
	stop   int     // frames of hit-stop
	hurt   float64 // 1 when you fall, fading: the screen's edge burns red
	rng    *rand.Rand
	calm   bool
}

// pop is a word that floats up from where something happened.
type pop struct {
	text string
	p    sim.Vec
	col  render.RGB
	age  float64
	big  bool
}

func (f *fx) pop(text string, p sim.Vec, col render.RGB, big bool) {
	f.pops = append(f.pops, pop{text: text, p: p, col: col, big: big})
}

func newFX() *fx { return &fx{rng: rand.New(rand.NewPCG(1, 2))} }

func (f *fx) clear() {
	f.parts, f.rings, f.trails, f.pops = f.parts[:0], f.rings[:0], nil, f.pops[:0]
	f.shake, f.flashA, f.stop, f.hurt = 0, 0, 0, 0
}

// follow adds the selves' positions to their trails.
func (f *fx) follow(w *sim.World) {
	for len(f.trails) < len(w.Selves) {
		f.trails = append(f.trails, nil)
	}
	for i := range w.Selves {
		if !w.Selves[i].Alive {
			continue
		}
		t := append(f.trails[i], w.Selves[i].P)
		if len(t) > trailLen {
			t = t[len(t)-trailLen:]
		}
		f.trails[i] = t
	}
}

func (f *fx) burst(p sim.Vec, n int, col render.RGB, speed, size, life float64) {
	for i := 0; i < n; i++ {
		a := f.rng.Float64() * 2 * math.Pi
		v := sim.FromAngle(a).Mul(speed * (0.3 + 0.7*f.rng.Float64()))
		f.parts = append(f.parts, render.Particle{P: p, V: v, Life: life * (0.6 + 0.4*f.rng.Float64()),
			Col: col, Size: size * (0.6 + 0.6*f.rng.Float64()), Drag: 3})
	}
}

func (f *fx) cone(p sim.Vec, angle, spread float64, n int, col render.RGB, speed, size, life float64) {
	for i := 0; i < n; i++ {
		a := angle + (f.rng.Float64()-0.5)*spread
		v := sim.FromAngle(a).Mul(speed * (0.4 + 0.6*f.rng.Float64()))
		f.parts = append(f.parts, render.Particle{P: p, V: v, Life: life * (0.6 + 0.4*f.rng.Float64()),
			Col: col, Size: size, Drag: 4})
	}
}

func (f *fx) ring(p sim.Vec, radius, life, width float64, col render.RGB) {
	f.rings = append(f.rings, render.Ring{P: p, Radius: radius, Life: life, Col: col, Width: width})
}

func (f *fx) kick(shake float64) {
	if f.calm {
		shake *= 0.3
	}
	f.shake = math.Max(f.shake, shake)
}

func (f *fx) flashOf(col render.RGB, a float64) {
	f.flash, f.flashA = col, math.Max(f.flashA, a)
}

// events turns what happened this tick into light.
func (f *fx) events(w *sim.World, me int) {
	for _, e := range w.Events {
		switch e.Kind {
		case sim.EvDash:
			col := render.SelfColour(e.Self, me)
			f.cone(e.P, e.A+math.Pi, 1.2, 10, col, 9, 0.45, 0.35)
			f.ring(e.P, 0.9, 0.25, 1, col)
		case sim.EvBreak:
			f.burst(e.P, 36, render.CoreHot, 12, 0.6, 0.9)
			f.burst(e.P, 18, render.CoreCol, 6, 0.9, 1.2)
			f.ring(e.P, 3.2, 0.6, 1, render.CoreCol)
			f.ring(e.P, 1.6, 0.35, 1, render.CoreHot)
			f.kick(0.12)
			f.flashOf(render.CoreCol, 0.25)
		case sim.EvKill:
			p := w.Foes[e.Foe].P
			f.burst(p, 26, render.Foe, 10, 0.5, 0.7)
			f.burst(p, 10, render.FoeHot, 4, 0.8, 0.9)
			f.ring(p, 2, 0.4, 1, render.Foe)
			f.kick(0.1)
		case sim.EvCollapse:
			col := render.SelfColour(e.Self, me)
			f.burst(e.P, 40, col, 11, 0.55, 1.0)
			f.ring(e.P, 2.4, 0.5, 1, col)
			if e.Self == me {
				f.kick(0.6)
				f.flashOf(render.Foe, 0.6)
				f.stop = 9
				f.hurt = 1
				f.ring(e.P, 5, 0.9, 1, render.Foe)
				f.pop(diedBy(sim.Kind(e.A)), e.P, render.Foe, true)
			} else {
				f.kick(0.15)
			}
		case sim.EvFire:
			f.cone(e.P.Add(sim.FromAngle(e.A).Mul(0.7)), e.A, 0.6, 8, render.FoeHot, 7, 0.4, 0.25)
		case sim.EvBlock:
			col := render.SelfColour(e.Self, me)
			f.burst(e.P, 16, col, 8, 0.4, 0.4)
			f.burst(e.P, 6, render.Bolt, 5, 0.4, 0.3)
		case sim.EvReflect:
			f.burst(e.P, 10, render.RGB{R: 0.9, G: 0.95, B: 1}, 6, 0.35, 0.3)
		case sim.EvWall:
			f.burst(e.P, 6, render.Bolt, 4, 0.35, 0.3)
		case sim.EvClang:
			f.burst(e.P, 18, render.FoeHot, 9, 0.4, 0.4)
			f.ring(e.P, 1.2, 0.25, 1, render.FoeHot)
			f.kick(0.12)
		case sim.EvPulse:
			col := render.SelfColour(e.Self, me)
			f.ring(e.P, sim.PulseRadius, 0.45, 1, col)
			f.ring(e.P, sim.PulseRadius*0.7, 0.35, 1, render.Stunned)
			f.burst(e.P, 30, render.Stunned, 14, 0.4, 0.5)
			f.kick(0.1)
		case sim.EvLure:
			col := render.SelfColour(e.Self, me)
			f.ring(e.P, 2.5, 0.5, 1, col)
		case sim.EvHeal:
			f.ring(e.P, 1.5, 0.4, 1, render.CoreCol)
			f.burst(e.P, 12, render.CoreCol, 3, 0.5, 0.5)
		case sim.EvWin:
			f.flashOf(render.CoreHot, 0.45)
		}
	}
}

// step ages the effects by one frame.
func (f *fx) step() {
	n := 0
	for _, p := range f.parts {
		p.Age += dt
		if p.Age < p.Life {
			p.P = p.P.Add(p.V.Mul(dt))
			p.V = p.V.Mul(math.Max(0, 1-p.Drag*dt))
			f.parts[n] = p
			n++
		}
	}
	f.parts = f.parts[:n]
	n = 0
	for _, r := range f.rings {
		r.Age += dt
		if r.Age < r.Life {
			f.rings[n] = r
			n++
		}
	}
	f.rings = f.rings[:n]
	n = 0
	for _, q := range f.pops {
		q.age += dt
		if q.age < 1.6 {
			f.pops[n] = q
			n++
		}
	}
	f.pops = f.pops[:n]
	f.shake *= 0.86
	if f.shake < 0.005 {
		f.shake = 0
	}
	f.flashA *= 0.9
	f.hurt = math.Max(0, f.hurt-dt/1.4)
}

func (f *fx) shakeVec() sim.Vec {
	if f.shake == 0 {
		return sim.Vec{}
	}
	return sim.Vec{X: (f.rng.Float64()*2 - 1) * f.shake, Y: (f.rng.Float64()*2 - 1) * f.shake}
}

// diedBy says in plain words what made a self fall.
func diedBy(k sim.Kind) string {
	switch k {
	case sim.KBolt:
		return "SHOT"
	case sim.KHunter:
		return "CAUGHT BY A HUNTER"
	case sim.KSentinel:
		return "CAUGHT BY A SENTINEL"
	case sim.KBeam:
		return "BURNED BY THE BEAM"
	}
	return "FELL"
}

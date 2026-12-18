package sound

import "math"

// voice is one sound: a tone and some noise, both sliding from one pitch
// to another through a filter, dying away.
type voice struct {
	shape      shape
	f0, f1     float64
	c0, c1     float64
	q          float64
	noise      float64
	attack     float64
	decay      float64
	hold       float64
	gain, pan  float64
	slide      float64
	wait       float64
	echo       float64
	trem       float64
	t, ph, ph2 float64
	f          svf
	gl, gr     float64
}

type shape uint8

const (
	sine shape = iota
	saw
	fat
	bell  // a sine with the inharmonic partials of struck glass
	glass // a purer bell, for the circle's notes
)

func (v *voice) next(r *rng) (float64, bool) {
	if v.wait > 0 {
		v.wait -= 1.0 / Rate
		return 0, false
	}
	v.t += 1.0 / Rate
	k := 1.0
	if v.slide > 0 {
		k = 1 - math.Exp(-3*v.t/v.slide)
	}
	hz := v.f0 + (v.f1-v.f0)*k
	v.ph += hz / Rate
	v.ph -= math.Floor(v.ph)
	var s float64
	switch v.shape {
	case sine:
		s = math.Sin(2 * math.Pi * v.ph)
	case saw:
		s = v.ph*2 - 1
	case fat:
		v.ph2 += hz * 1.006 / Rate
		v.ph2 -= math.Floor(v.ph2)
		s = v.ph + v.ph2 - 1
	case bell:
		p := 2 * math.Pi * v.ph
		s = math.Sin(p) + 0.5*math.Sin(p*2.76)*math.Exp(-v.t*3) + 0.25*math.Sin(p*5.4)*math.Exp(-v.t*6)
	case glass:
		p := 2 * math.Pi * v.ph
		s = math.Sin(p) + 0.3*math.Sin(p*2)*math.Exp(-v.t*2) + 0.12*math.Sin(p*3.01)*math.Exp(-v.t*5)
	}
	if v.noise > 0 {
		s = s*(1-v.noise) + r.white()*v.noise
	}
	if v.c0 > 0 {
		if int(v.t*Rate)%16 == 1 {
			v.f.set(v.c0+(v.c1-v.c0)*k, v.q)
		}
		s, _ = v.f.next(s)
	}
	if v.trem > 0 {
		s *= 0.6 + 0.4*math.Sin(2*math.Pi*v.trem*v.t)
	}
	env := 1.0
	if v.t < v.attack {
		env = v.t / v.attack
	} else if d := v.t - v.attack - v.hold; d > 0 {
		env = math.Exp(-4 * d / v.decay)
		if env < 0.004 {
			return 0, true
		}
	}
	return s * env, false
}

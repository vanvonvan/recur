package sim

import "math"

// Vec is a point or a direction in arena units. One unit is one cell.
type Vec struct{ X, Y float64 }

func (a Vec) Add(b Vec) Vec             { return Vec{a.X + b.X, a.Y + b.Y} }
func (a Vec) Sub(b Vec) Vec             { return Vec{a.X - b.X, a.Y - b.Y} }
func (a Vec) Mul(k float64) Vec         { return Vec{a.X * k, a.Y * k} }
func (a Vec) Dot(b Vec) float64         { return a.X*b.X + a.Y*b.Y }
func (a Vec) Cross(b Vec) float64       { return a.X*b.Y - a.Y*b.X }
func (a Vec) Len() float64              { return math.Hypot(a.X, a.Y) }
func (a Vec) Dist(b Vec) float64        { return a.Sub(b).Len() }
func (a Vec) Angle() float64            { return math.Atan2(a.Y, a.X) }
func (a Vec) Lerp(b Vec, t float64) Vec { return a.Add(b.Sub(a).Mul(t)) }

// Norm returns a unit vector in a's direction, or zero.
func (a Vec) Norm() Vec {
	l := a.Len()
	if l < 1e-9 {
		return Vec{}
	}
	return a.Mul(1 / l)
}

// FromAngle is the unit vector at angle a (radians, y down).
func FromAngle(a float64) Vec { return Vec{math.Cos(a), math.Sin(a)} }

// AngleDiff is the signed smallest turn from a to b, in (-pi, pi].
func AngleDiff(a, b float64) float64 {
	d := math.Mod(b-a, 2*math.Pi)
	if d > math.Pi {
		d -= 2 * math.Pi
	} else if d <= -math.Pi {
		d += 2 * math.Pi
	}
	return d
}

// TurnToward turns angle a toward b by at most step.
func TurnToward(a, b, step float64) float64 {
	d := AngleDiff(a, b)
	if math.Abs(d) <= step {
		return b
	}
	if d > 0 {
		return a + step
	}
	return a - step
}

// SegDist is the distance from p to the segment ab.
func SegDist(p, a, b Vec) float64 {
	ab := b.Sub(a)
	l2 := ab.Dot(ab)
	if l2 < 1e-12 {
		return p.Dist(a)
	}
	t := math.Max(0, math.Min(1, p.Sub(a).Dot(ab)/l2))
	return p.Dist(a.Add(ab.Mul(t)))
}

// SegCross reports whether segments ab and cd cross, and where along ab (0..1).
func SegCross(a, b, c, d Vec) (bool, float64) {
	r, s := b.Sub(a), d.Sub(c)
	den := r.Cross(s)
	if math.Abs(den) < 1e-12 {
		return false, 0
	}
	t := c.Sub(a).Cross(s) / den
	u := c.Sub(a).Cross(r) / den
	if t < 0 || t > 1 || u < 0 || u > 1 {
		return false, 0
	}
	return true, t
}

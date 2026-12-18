package sim

import "math"

// target picks what a foe at p goes for: a lure's beacon or a lure self it
// can see first, then the nearest self it can see. It returns the target's
// index (selves first, then beacons) and where it is.
func (w *World) target(p Vec, reach float64) (int, Vec, bool) {
	best, bestD, bestPref := -1, math.MaxFloat64, false
	var at Vec
	consider := func(i int, q Vec, pref bool) {
		d := q.Dist(p)
		if d > reach || !w.Clear(p, q) {
			return
		}
		if (pref && !bestPref) || (pref == bestPref && d < bestD) {
			best, bestD, bestPref, at = i, d, pref, q
		}
	}
	for i := range w.Selves {
		s := &w.Selves[i]
		if s.Alive {
			consider(i, s.P, s.Role == Lure)
		}
	}
	for j, b := range w.Beacons {
		consider(len(w.Selves)+j, b.P, true)
	}
	return best, at, best >= 0
}

func (w *World) stepFoes() {
	for f := range w.Foes {
		o := &w.Foes[f]
		if !o.Alive {
			continue
		}
		if o.Cool > 0 {
			o.Cool--
		}
		if o.Stun > 0 {
			o.Stun--
			continue
		}
		switch o.Kind {
		case KTurret:
			w.stepTurret(f)
		case KHunter:
			w.stepChaser(f, HunterSpeed, 0)
		case KSentinel:
			w.stepChaser(f, SentSpeed, 2.2)
		case KSweeper:
			o.Angle += o.Speed / TPS
		}
	}
}

func (w *World) stepTurret(f int) {
	o := &w.Foes[f]
	t, at, ok := w.target(o.P, TurretRange)
	o.Target = t
	if ok && t < len(w.Selves) {
		// Lead a moving self: aim where it will be when the bolt gets there.
		v := w.Selves[t].V
		if w.Selves[t].Dashing() {
			v = Vec{}
		}
		at = at.Add(v.Mul(at.Dist(o.P) / BoltSpeed * 0.85))
	}
	if o.Lock > 0 {
		o.Lock++
		if ok && o.Lock <= TurretTrack {
			o.Angle = TurnToward(o.Angle, at.Sub(o.P).Angle(), 4.0/TPS)
		}
		if o.Lock > TurretLock {
			o.Lock, o.Cool = 0, TurretCool
			dir := FromAngle(o.Angle)
			w.Bolts = append(w.Bolts, Bolt{P: o.P.Add(dir.Mul(0.7)), V: dir.Mul(BoltSpeed / TPS), Owner: f})
			w.emit(Event{Kind: EvFire, P: o.P, Self: -1, Foe: f, A: o.Angle})
		}
		return
	}
	if !ok {
		return
	}
	want := at.Sub(o.P).Angle()
	o.Angle = TurnToward(o.Angle, want, 2.5/TPS)
	if o.Cool == 0 && math.Abs(AngleDiff(o.Angle, want)) < 0.15 {
		o.Lock = 1
		w.emit(Event{Kind: EvLock, P: o.P, Self: -1, Foe: f, A: o.Angle})
	}
}

// stepChaser moves a hunter (turn 0: it goes straight for its target) or a
// sentinel (it turns at turn radians a second and walks the way it faces).
func (w *World) stepChaser(f int, speed, turn float64) {
	o := &w.Foes[f]
	t, at, ok := w.target(o.P, HunterSight)
	if ok {
		if !o.Chase || o.Target != t {
			w.emit(Event{Kind: EvSpot, P: o.P, Self: -1, Foe: f})
		}
		o.Target, o.Seen, o.Chase = t, at, true
	} else {
		o.Target = -1
	}
	if !o.Chase {
		return
	}
	to := o.Seen.Sub(o.P)
	if !ok && to.Len() < 0.3 {
		o.Chase = false // lost them
		return
	}
	step := speed / TPS
	var d Vec
	if turn == 0 {
		d = to.Norm().Mul(step)
		if to.Len() > 1e-6 {
			o.Angle = to.Angle()
		}
	} else {
		want := to.Angle()
		o.Angle = TurnToward(o.Angle, want, turn/TPS)
		d = FromAngle(o.Angle).Mul(step * math.Max(0, math.Cos(AngleDiff(o.Angle, want))))
	}
	o.P = w.move(o.P, d, o.Radius())
}

func (w *World) stepBolts() {
	const sub = 3
	for b := range w.Bolts {
		bl := &w.Bolts[b]
		bl.Life++
		for k := 0; k < sub && !bl.Dead; k++ {
			from := bl.P
			to := from.Add(bl.V.Mul(1.0 / sub))
			if w.boltWard(bl, from, to) {
				break
			}
			if w.solidAt(to) {
				cx, cy := int(math.Floor(to.X)), int(math.Floor(to.Y))
				if w.M.Grid[cy][cx] == Mirror {
					fx := w.solidAt(Vec{to.X, from.Y})
					fy := w.solidAt(Vec{from.X, to.Y})
					if fx || !fy {
						bl.V.X = -bl.V.X
					}
					if fy || !fx {
						bl.V.Y = -bl.V.Y
					}
					w.emit(Event{Kind: EvReflect, P: from, Self: -1, Foe: bl.Owner})
					continue
				}
				bl.Dead = true
				w.emit(Event{Kind: EvWall, P: from, Self: -1, Foe: bl.Owner})
				break
			}
			bl.P = to
			w.boltHits(bl)
		}
		if bl.Life > 6*TPS {
			bl.Dead = true
		}
	}
	n := 0
	for _, bl := range w.Bolts {
		if !bl.Dead {
			w.Bolts[n] = bl
			n++
		}
	}
	w.Bolts = w.Bolts[:n]
}

// boltWard stops a bolt that crosses a ward's shield.
func (w *World) boltWard(bl *Bolt, from, to Vec) bool {
	for i := range w.Selves {
		a, b, ok := w.Selves[i].WardSeg()
		if !ok {
			continue
		}
		hit, _ := SegCross(from, to, a, b)
		if hit || SegDist(to, a, b) < BoltR+0.06 || SegDist(from, a, b) < BoltR+0.06 {
			bl.Dead = true
			w.emit(Event{Kind: EvBlock, P: from, Self: i, Foe: bl.Owner})
			return true
		}
	}
	return false
}

func (w *World) boltHits(bl *Bolt) {
	for i := range w.Selves {
		s := &w.Selves[i]
		if s.Alive && !s.Dashing() && s.P.Dist(bl.P) < SelfR+BoltR {
			bl.Dead = true
			w.collapse(i, KBolt, bl.P.Sub(bl.V))
			return
		}
	}
	for c := range w.Cores {
		k := &w.Cores[c]
		if !k.Broken && k.P.Dist(bl.P) < 0.5+BoltR {
			bl.Dead = true
			w.breakCore(c, -1)
			return
		}
	}
	for f := range w.Foes {
		o := &w.Foes[f]
		if !o.Alive || o.Kind == KSweeper || (f == bl.Owner && bl.Life < 12) {
			continue
		}
		if o.P.Dist(bl.P) < o.Radius()+BoltR {
			bl.Dead = true
			if o.Kind == KSentinel && o.Stun == 0 && math.Abs(AngleDiff(o.Angle, bl.P.Sub(o.P).Angle())) < SentArmour {
				w.emit(Event{Kind: EvClang, P: bl.P, Self: -1, Foe: f})
				return
			}
			w.killFoe(f)
			return
		}
	}
}

// sweepBeams works out where every sweeper's beam ends: at the first solid
// cell or ward shield it meets.
func (w *World) sweepBeams() {
	for f := range w.Foes {
		o := &w.Foes[f]
		if o.Kind != KSweeper {
			continue
		}
		dir := FromAngle(o.Angle)
		start := o.P.Add(dir.Mul(0.75))
		end := start
		for d := 0.0; d < 40; d += 0.05 {
			p := start.Add(dir.Mul(d))
			if w.solidAt(p) {
				break
			}
			end = p
		}
		for i := range w.Selves {
			a, b, ok := w.Selves[i].WardSeg()
			if !ok {
				continue
			}
			if hit, t := SegCross(start, end, a, b); hit {
				end = start.Lerp(end, t)
			}
		}
		o.BeamTo = end
	}
}

// BeamOn reports whether a sweeper's beam is burning (not stunned).
func (o *Foe) BeamOn() bool { return o.Kind == KSweeper && o.Stun == 0 }

// contact collapses selves that touch a hunter, a sentinel or a beam.
func (w *World) contact() {
	for i := range w.Selves {
		s := &w.Selves[i]
		if !s.Alive || s.Dashing() {
			continue
		}
		for f := range w.Foes {
			o := &w.Foes[f]
			if !o.Alive {
				continue
			}
			switch o.Kind {
			case KHunter, KSentinel:
				if o.Stun == 0 && o.P.Dist(s.P) < o.Radius()+SelfR-0.05 {
					w.collapse(i, o.Kind, o.P)
				}
			case KSweeper:
				if o.BeamOn() && SegDist(s.P, o.P, o.BeamTo) < SelfR+0.06 {
					w.collapse(i, KBeam, o.P)
				}
			}
			if !s.Alive {
				break
			}
		}
	}
}

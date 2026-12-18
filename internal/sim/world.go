package sim

import "math"

// Time.
const (
	TPS       = 60
	LoopTicks = 10 * TPS // one loop is ten seconds
)

// Sizes and speeds, in units and units a second.
const (
	SelfR       = 0.42
	SelfSpeed   = 7.0
	DashTicks   = 7
	DashStep    = 0.6 // units a tick while dashing: 4.2 in all
	DashCool    = 48
	PulseCharge = 36
	PulseRadius = 4.0
	PulseCool   = 180
	StunTicks   = 150
	LureTicks   = 240
	WardHalf    = 0.85 // half the width of the ward's shield
	WardReach   = 0.75 // how far in front of the self it stands
	BoltSpeed   = 13.0
	BoltR       = 0.12
	TurretRange = 16.0
	TurretLock  = 32 // ticks from lock to shot
	TurretTrack = 22 // ticks of the lock in which it still follows its target
	TurretCool  = 70
	HunterSpeed = 4.2
	SentSpeed   = 3.0
	SentArmour  = 1.05 // half-angle of a sentinel's armoured front, radians
	TwinWindow  = TPS  // twins must all break within this many ticks
	HunterSight = 14.0
)

// Keys of an input.
const (
	Up uint8 = 1 << iota
	Down
	Left
	Right
)

// Input is what one self did in one tick.
type Input struct {
	Keys uint8
	Act  bool
	AimX float32 // the point aimed at, in arena units
	AimY float32
}

// Aim returns the aimed-at point.
func (in Input) Aim() Vec { return Vec{float64(in.AimX), float64(in.AimY)} }

// Dir is the direction the keys ask for, unit length or zero.
func (in Input) Dir() Vec {
	var d Vec
	if in.Keys&Up != 0 {
		d.Y--
	}
	if in.Keys&Down != 0 {
		d.Y++
	}
	if in.Keys&Left != 0 {
		d.X--
	}
	if in.Keys&Right != 0 {
		d.X++
	}
	return d.Norm()
}

// Self is one of the player's selves in the loop.
type Self struct {
	Role     Role
	P, V     Vec
	Aim      Vec // the point it aims at
	Alive    bool
	DashLeft int // ticks of dash still to go
	DashDir  Vec
	Cool     int // ticks until the action is ready again
	buffer   int // a dash asked for just before it was ready
	WardOn   bool
	Charge   int  // ticks a pulse has been charging, 0 when not
	LureUsed bool // a lure has dropped its one beacon
	held     bool // the action was held last tick
	DiedAt   int
	DiedBy   Kind
	DiedFrom Vec
}

// Dashing reports whether the self is mid-dash, when nothing can hurt it.
func (s *Self) Dashing() bool { return s.DashLeft > 0 }

// WardSeg is the ward's shield as a segment, when it is up.
func (s *Self) WardSeg() (Vec, Vec, bool) {
	if !s.Alive || !s.WardOn {
		return Vec{}, Vec{}, false
	}
	f := s.Aim.Sub(s.P).Norm()
	if f == (Vec{}) {
		f = Vec{1, 0}
	}
	c := s.P.Add(f.Mul(WardReach))
	side := Vec{-f.Y, f.X}.Mul(WardHalf)
	return c.Sub(side), c.Add(side), true
}

// Foe is a turret, hunter, sentinel or sweeper.
type Foe struct {
	Kind   Kind
	P      Vec
	Home   Vec
	Angle  float64 // where it faces (turret, sentinel) or its beam points (sweeper)
	Alive  bool
	Stun   int
	Lock   int // turret: ticks into a lock, 0 when not locking
	Cool   int
	Target int // index into targets, -1 for none
	Seen   Vec // where it last saw its target
	Chase  bool
	Speed  float64 // sweeper: radians a second
	BeamTo Vec     // sweeper: where its beam ends this tick
	DiedAt int
}

// Radius of a foe's body.
func (f *Foe) Radius() float64 {
	switch f.Kind {
	case KTurret:
		return 0.55
	case KSentinel:
		return 0.55
	case KSweeper:
		return 0.5
	}
	return 0.4
}

// Core is something that must break.
type Core struct {
	Kind     Kind // KCore or KTwin
	P        Vec
	Broken   bool
	BrokenAt int
	By       int // the self that broke it, -1 for a bolt
}

// Bolt is a turret's shot.
type Bolt struct {
	P, V  Vec
	Owner int // the foe that fired it
	Life  int
	Dead  bool
}

// Beacon is a lure's decoy.
type Beacon struct {
	P    Vec
	Life int
	Self int
}

// Plate is a pressure plate.
type Plate struct {
	P       Vec
	Link    int
	Pressed bool
}

// EventKind says what happened.
type EventKind uint8

const (
	EvDash     EventKind = iota
	EvBreak              // a core broke
	EvKill               // a foe broke
	EvCollapse           // a self collapsed
	EvFire               // a turret fired
	EvLock               // a turret locked on
	EvBlock              // a ward stopped a bolt
	EvReflect            // a bolt bounced off a mirror
	EvClang              // a dash hit a sentinel's armour
	EvPulseCharge
	EvPulse
	EvLure
	EvHeal // twins healed
	EvDoorOpen
	EvDoorClose
	EvWin
	EvSpot // a hunter or sentinel saw a target
	EvWall // a bolt died on a wall
)

// Event is one thing that happened in a tick, for sound and effects.
type Event struct {
	Kind EventKind
	P    Vec
	Self int // the self involved, or -1
	Foe  int // the foe involved, or -1
	A    float64
}

// World is the arena in the middle of one loop.
type World struct {
	M         *Map
	Tick      int
	Selves    []Self
	Foes      []Foe
	Cores     []Core
	Bolts     []Bolt
	Beacons   []Beacon
	Plates    []Plate
	DoorsOpen [4]bool
	Won       bool
	WonAt     int
	Events    []Event
	twinFirst int // tick the first twin of the current break broke, -1
}

// NewWorld sets a map up for the start of a loop with the given selves' roles.
func NewWorld(m *Map, roles []Role) *World {
	w := &World{M: m, twinFirst: -1}
	for _, r := range roles {
		w.Selves = append(w.Selves, Self{Role: r, P: m.Start, Aim: m.Start.Add(Vec{1, 0}), Alive: true})
	}
	sweep := 0
	for _, t := range m.Things {
		switch t.Kind {
		case KCore, KTwin:
			w.Cores = append(w.Cores, Core{Kind: t.Kind, P: t.P, By: -1})
		case KPlate:
			w.Plates = append(w.Plates, Plate{P: t.P, Link: t.Link})
		default:
			f := Foe{Kind: t.Kind, P: t.P, Home: t.P, Alive: true, Target: -1}
			f.Angle = m.Start.Sub(t.P).Angle()
			if t.Kind == KSweeper {
				f.Speed = m.Sweep[sweep]
				f.Angle = 0
				sweep++
			}
			w.Foes = append(w.Foes, f)
		}
	}
	w.updateDoors()
	w.sweepBeams()
	return w
}

// CoresLeft is the number of cores still whole.
func (w *World) CoresLeft() int {
	n := 0
	for _, c := range w.Cores {
		if !c.Broken {
			n++
		}
	}
	return n
}

// Solid reports whether a cell blocks movement and sight.
func (w *World) Solid(x, y int) bool {
	if x < 0 || y < 0 || x >= GridW || y >= GridH {
		return true
	}
	switch w.M.Grid[y][x] {
	case Floor:
		return false
	case Door:
		return !w.DoorsOpen[w.M.DoorOf[y][x]]
	}
	return true
}

func (w *World) solidAt(p Vec) bool { return w.Solid(int(math.Floor(p.X)), int(math.Floor(p.Y))) }

// Clear reports whether a straight line from a to b passes no solid cell.
func (w *World) Clear(a, b Vec) bool {
	d := b.Dist(a)
	n := int(d/0.2) + 1
	for i := 1; i < n; i++ {
		if w.solidAt(a.Lerp(b, float64(i)/float64(n))) {
			return false
		}
	}
	return true
}

// move slides a circle of radius r from p by d, stopping at solid cells.
func (w *World) move(p, d Vec, r float64) Vec {
	p.X += d.X
	p = w.push(p, r)
	p.Y += d.Y
	return w.push(p, r)
}

// push moves a circle out of any solid cell it overlaps.
func (w *World) push(p Vec, r float64) Vec {
	for iter := 0; iter < 2; iter++ {
		x0, x1 := int(math.Floor(p.X-r)), int(math.Floor(p.X+r))
		y0, y1 := int(math.Floor(p.Y-r)), int(math.Floor(p.Y+r))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if !w.Solid(x, y) {
					continue
				}
				cx := math.Max(float64(x), math.Min(p.X, float64(x+1)))
				cy := math.Max(float64(y), math.Min(p.Y, float64(y+1)))
				d := Vec{p.X - cx, p.Y - cy}
				l := d.Len()
				if l >= r {
					continue
				}
				if l < 1e-9 { // centre inside the cell: out along the shortest way
					dl, dr := p.X-float64(x), float64(x+1)-p.X
					du, dd := p.Y-float64(y), float64(y+1)-p.Y
					switch math.Min(math.Min(dl, dr), math.Min(du, dd)) {
					case dl:
						p.X = float64(x) - r
					case dr:
						p.X = float64(x+1) + r
					case du:
						p.Y = float64(y) - r
					default:
						p.Y = float64(y+1) + r
					}
					continue
				}
				p = p.Add(d.Mul((r - l) / l))
			}
		}
	}
	return p
}

func (w *World) emit(e Event) { w.Events = append(w.Events, e) }

// Step advances the world one tick. ins[i] is self i's input this tick.
func (w *World) Step(ins []Input) {
	w.Events = w.Events[:0]
	if w.Tick >= LoopTicks {
		return
	}
	for i := range w.Selves {
		var in Input
		if i < len(ins) {
			in = ins[i]
		}
		w.stepSelf(i, in)
	}
	w.updateDoors()
	w.stepFoes()
	w.stepBolts()
	w.sweepBeams()
	w.contact()
	w.stepBeacons()
	w.checkTwins()
	if !w.Won && w.CoresLeft() == 0 {
		w.Won, w.WonAt = true, w.Tick
		w.emit(Event{Kind: EvWin, Self: -1, Foe: -1})
	}
	w.Tick++
}

func (w *World) stepSelf(i int, in Input) {
	s := &w.Selves[i]
	if !s.Alive {
		return
	}
	s.Aim = in.Aim()
	pressed := in.Act && !s.held
	s.held = in.Act
	if s.Cool > 0 {
		s.Cool--
	}
	if s.buffer > 0 {
		s.buffer--
	}
	s.WardOn = false
	speed := SelfSpeed
	switch s.Role {
	case Blade:
		if pressed {
			s.buffer = 8
		}
		if s.buffer > 0 && s.Cool == 0 && s.DashLeft == 0 {
			s.buffer = 0
			s.DashLeft = DashTicks
			s.Cool = DashCool
			s.DashDir = s.Aim.Sub(s.P).Norm()
			if s.DashDir == (Vec{}) {
				s.DashDir = in.Dir()
			}
			if s.DashDir == (Vec{}) {
				s.DashDir = Vec{1, 0}
			}
			w.emit(Event{Kind: EvDash, P: s.P, Self: i, Foe: -1, A: s.DashDir.Angle()})
		}
	case Ward:
		if in.Act {
			s.WardOn = true
			speed *= 0.5
		}
	case Lure:
		if pressed && !s.LureUsed {
			s.LureUsed = true
			w.Beacons = append(w.Beacons, Beacon{P: s.P, Life: LureTicks, Self: i})
			w.emit(Event{Kind: EvLure, P: s.P, Self: i, Foe: -1})
		}
	case Pulse:
		if pressed && s.Cool == 0 && s.Charge == 0 {
			s.Charge = 1
			w.emit(Event{Kind: EvPulseCharge, P: s.P, Self: i, Foe: -1})
		}
		if s.Charge > 0 {
			speed *= 0.4
			s.Charge++
			if s.Charge > PulseCharge {
				s.Charge = 0
				s.Cool = PulseCool
				w.pulse(i)
			}
		}
	}
	if s.DashLeft > 0 {
		s.DashLeft--
		from := s.P
		want := s.DashDir.Mul(DashStep)
		s.P = w.move(s.P, want, SelfR)
		s.V = s.DashDir.Mul(SelfSpeed)
		w.dashHits(i, from, s.P)
		if s.Alive && s.P.Dist(from) < DashStep*0.4 {
			s.DashLeft = 0 // ran into a wall
		}
		return
	}
	target := in.Dir().Mul(speed / TPS)
	s.V = s.V.Add(target.Mul(TPS).Sub(s.V).Mul(0.45))
	s.P = w.move(s.P, s.V.Mul(1.0/TPS), SelfR)
}

// dashHits breaks what a dash from a to b passes through.
func (w *World) dashHits(i int, a, b Vec) {
	for c := range w.Cores {
		k := &w.Cores[c]
		if !k.Broken && SegDist(k.P, a, b) < 0.5+SelfR {
			w.breakCore(c, i)
		}
	}
	for f := range w.Foes {
		o := &w.Foes[f]
		if !o.Alive || o.Kind == KSweeper || SegDist(o.P, a, b) >= o.Radius()+SelfR {
			continue
		}
		if o.Kind == KSentinel && o.Stun == 0 {
			from := a.Sub(o.P).Angle()
			if math.Abs(AngleDiff(o.Angle, from)) < SentArmour {
				s := &w.Selves[i]
				s.DashLeft = 0
				back := a.Sub(o.P).Norm()
				s.P = w.move(s.P, back.Mul(0.6), SelfR)
				s.V = back.Mul(SelfSpeed)
				w.emit(Event{Kind: EvClang, P: o.P, Self: i, Foe: f})
				return
			}
		}
		w.killFoe(f)
	}
}

func (w *World) breakCore(c, by int) {
	k := &w.Cores[c]
	k.Broken, k.BrokenAt, k.By = true, w.Tick, by
	if k.Kind == KTwin && w.twinFirst < 0 {
		w.twinFirst = w.Tick
	}
	w.emit(Event{Kind: EvBreak, P: k.P, Self: by, Foe: -1, A: float64(c)})
}

func (w *World) killFoe(f int) {
	o := &w.Foes[f]
	o.Alive, o.DiedAt, o.Lock = false, w.Tick, 0
	w.emit(Event{Kind: EvKill, P: o.P, Self: -1, Foe: f})
}

func (w *World) collapse(i int, by Kind, from Vec) {
	s := &w.Selves[i]
	if !s.Alive {
		return
	}
	s.Alive, s.DiedAt, s.DiedBy, s.DiedFrom = false, w.Tick, by, from
	s.WardOn, s.Charge, s.DashLeft = false, 0, 0
	w.emit(Event{Kind: EvCollapse, P: s.P, Self: i, Foe: -1, A: float64(by)})
}

func (w *World) pulse(i int) {
	s := &w.Selves[i]
	w.emit(Event{Kind: EvPulse, P: s.P, Self: i, Foe: -1})
	for f := range w.Foes {
		o := &w.Foes[f]
		if o.Alive && o.P.Dist(s.P) < PulseRadius+o.Radius() {
			o.Stun, o.Lock = StunTicks, 0
		}
	}
	for b := range w.Bolts {
		if w.Bolts[b].P.Dist(s.P) < PulseRadius {
			w.Bolts[b].Dead = true
		}
	}
}

func (w *World) updateDoors() {
	for i := range w.Plates {
		p := &w.Plates[i]
		p.Pressed = false
		for s := range w.Selves {
			if w.Selves[s].Alive && w.Selves[s].P.Dist(p.P) < 0.55 {
				p.Pressed = true
			}
		}
	}
	for link := 0; link < 4; link++ {
		open := false
		for _, p := range w.Plates {
			if p.Link == link && p.Pressed {
				open = true
			}
		}
		if !open && w.DoorsOpen[link] && w.doorBlocked(link) {
			open = true // a door never closes on someone standing in it
		}
		if open != w.DoorsOpen[link] && w.Tick > 0 {
			k := EvDoorClose
			if open {
				k = EvDoorOpen
			}
			w.emit(Event{Kind: k, Self: -1, Foe: -1, A: float64(link)})
		}
		w.DoorsOpen[link] = open
	}
}

func (w *World) doorBlocked(link int) bool {
	inDoor := func(p Vec, r float64) bool {
		for y := int(p.Y - r); y <= int(p.Y+r); y++ {
			for x := int(p.X - r); x <= int(p.X+r); x++ {
				if x >= 0 && y >= 0 && x < GridW && y < GridH && w.M.Grid[y][x] == Door && int(w.M.DoorOf[y][x]) == link {
					return true
				}
			}
		}
		return false
	}
	for _, s := range w.Selves {
		if s.Alive && inDoor(s.P, SelfR) {
			return true
		}
	}
	for _, f := range w.Foes {
		if f.Alive && (f.Kind == KHunter || f.Kind == KSentinel) && inDoor(f.P, f.Radius()) {
			return true
		}
	}
	return false
}

func (w *World) stepBeacons() {
	n := 0
	for _, b := range w.Beacons {
		b.Life--
		if b.Life > 0 {
			w.Beacons[n] = b
			n++
		}
	}
	w.Beacons = w.Beacons[:n]
}

func (w *World) checkTwins() {
	if w.twinFirst < 0 || w.Tick-w.twinFirst < TwinWindow {
		return
	}
	all := true
	for _, c := range w.Cores {
		if c.Kind == KTwin && !c.Broken {
			all = false
		}
	}
	w.twinFirst = -1
	if all {
		return
	}
	for c := range w.Cores {
		k := &w.Cores[c]
		if k.Kind == KTwin && k.Broken {
			k.Broken, k.By = false, -1
			w.emit(Event{Kind: EvHeal, P: k.P, Self: -1, Foe: -1, A: float64(c)})
		}
	}
}

// TwinClock is how many ticks are left before broken twins heal, or -1.
func (w *World) TwinClock() int {
	if w.twinFirst < 0 {
		return -1
	}
	return TwinWindow - (w.Tick - w.twinFirst)
}

// Clone copies the world's state, for drawing it later (the rewind).
func (w *World) Clone() *World {
	c := *w
	c.Selves = append([]Self(nil), w.Selves...)
	c.Foes = append([]Foe(nil), w.Foes...)
	c.Cores = append([]Core(nil), w.Cores...)
	c.Bolts = append([]Bolt(nil), w.Bolts...)
	c.Beacons = append([]Beacon(nil), w.Beacons...)
	c.Plates = append([]Plate(nil), w.Plates...)
	c.Events = nil
	return &c
}

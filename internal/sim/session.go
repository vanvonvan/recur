package sim

import "errors"

// Take is one kept self: its role and every input it gave in its loop, and
// how it went the last time the loop ran.
type Take struct {
	Role   Role
	Inputs []Input
	Path   []Vec // where it was each tick last loop
	Alive  []bool
	DiedAt int // tick it collapsed last loop, -1 if it lived
	DiedBy Kind
}

// Phase is where a session is in its loop.
type Phase uint8

const (
	Ready   Phase = iota // waiting for the first move
	Playing              // the loop is running
	Over                 // the loop ran out without breaking every core
	Won                  // every core broke in one loop
)

// Session is one attempt at a level: the kept selves and the loop running now.
type Session struct {
	L     *Level
	M     *Map
	Kept  []Take
	Role  Role // the current self's role
	Phase Phase
	W     *World
	Cur   []Input // the current self's inputs so far
	Path  []Vec   // where the current self was each tick
	Alive []bool
	// Diverged[i] is the tick at which kept self i first went another way than
	// it did last loop, or -1.
	Diverged []int
	Loops    int // loops played, for the record
	last     Take
}

// Errors from session actions.
var (
	ErrNoSlot   = errors.New("no slot left for another self")
	ErrNotOver  = errors.New("the loop isn't over")
	ErrNoneKept = errors.New("no self to drop")
)

// NewSession starts a level at its first loop.
func NewSession(l *Level) (*Session, error) {
	m, err := l.Parse()
	if err != nil {
		return nil, err
	}
	s := &Session{L: l, M: m, Role: l.Roles[0]}
	s.Restart()
	return s, nil
}

// Restart rewinds to the start of the loop with the kept selves and a new
// current self; nothing of the loop in progress is kept.
func (s *Session) Restart() {
	roles := make([]Role, 0, len(s.Kept)+1)
	for _, t := range s.Kept {
		roles = append(roles, t.Role)
	}
	roles = append(roles, s.Role)
	s.W = NewWorld(s.M, roles)
	s.Phase = Ready
	s.Cur, s.Path, s.Alive = s.Cur[:0], s.Path[:0], s.Alive[:0]
	s.Diverged = make([]int, len(s.Kept))
	for i := range s.Diverged {
		s.Diverged[i] = -1
	}
}

// SetRole chooses the current self's role. Only before the loop starts.
func (s *Session) SetRole(r Role) bool {
	if s.Phase != Ready || !s.Offers(r) {
		return false
	}
	s.Role = r
	s.W.Selves[len(s.Kept)].Role = r
	return true
}

// Offers reports whether the level allows a role.
func (s *Session) Offers(r Role) bool {
	for _, o := range s.L.Roles {
		if o == r {
			return true
		}
	}
	return false
}

// Me is the index of the current self in the world.
func (s *Session) Me() int { return len(s.Kept) }

// Step runs one tick with the current self's input. In the ready phase it
// only aims, until the input moves or acts.
func (s *Session) Step(in Input) {
	switch s.Phase {
	case Ready:
		s.W.Selves[s.Me()].Aim = in.Aim()
		if in.Keys == 0 && !in.Act {
			return
		}
		s.Phase = Playing
		s.Loops++
	case Playing:
	default:
		return
	}
	ins := make([]Input, len(s.Kept)+1)
	for i, t := range s.Kept {
		if s.W.Tick < len(t.Inputs) {
			ins[i] = t.Inputs[s.W.Tick]
		}
	}
	ins[s.Me()] = in
	tick := s.W.Tick
	s.W.Step(ins)
	s.Cur = append(s.Cur, in)
	me := &s.W.Selves[s.Me()]
	s.Path = append(s.Path, me.P)
	s.Alive = append(s.Alive, me.Alive)
	for i, t := range s.Kept {
		if s.Diverged[i] >= 0 || tick >= len(t.Path) {
			continue
		}
		g := &s.W.Selves[i]
		if g.Alive != t.Alive[tick] || g.P.Dist(t.Path[tick]) > 0.25 {
			s.Diverged[i] = tick
		}
	}
	if s.W.Won {
		s.Phase = Won
	} else if s.W.Tick >= LoopTicks {
		s.Phase = Over
	}
	if s.Phase != Playing {
		s.remember()
	}
}

// remember stores how each kept self went this loop, for the next one.
func (s *Session) remember() {
	if s.Phase != Over {
		return
	}
	// Ghost paths are rebuilt from a fresh run so they hold every tick.
	roles := make([]Role, len(s.Kept)+1)
	for i, t := range s.Kept {
		roles[i] = t.Role
	}
	roles[len(s.Kept)] = s.Role
	all := append(append([]Take{}, s.Kept...), Take{Role: s.Role, Inputs: append([]Input{}, s.Cur...)})
	replayed := Replay(s.M, all)
	for i := range s.Kept {
		s.Kept[i].Path, s.Kept[i].Alive = replayed[i].Path, replayed[i].Alive
		s.Kept[i].DiedAt, s.Kept[i].DiedBy = replayed[i].DiedAt, replayed[i].DiedBy
	}
	s.last = replayed[len(s.Kept)]
}

// Begin starts the loop without waiting for a move.
func (s *Session) Begin() {
	if s.Phase == Ready {
		s.Phase = Playing
		s.Loops++
	}
}

// FastForward ends the loop now: the current self stands still for the rest
// of it, and the others carry on. They may still win.
func (s *Session) FastForward() {
	s.Begin()
	for s.Phase == Playing {
		var in Input
		if n := len(s.Cur); n > 0 {
			in.AimX, in.AimY = s.Cur[n-1].AimX, s.Cur[n-1].AimY
		}
		s.Step(in)
	}
}

// CanKeep reports whether the loop that just ended can be kept as a self.
func (s *Session) CanKeep() bool { return s.Phase == Over && len(s.Kept)+1 < s.L.Slots }

// Keep keeps the loop that just ended as a self and starts the next loop.
func (s *Session) Keep() error {
	if s.Phase != Over {
		return ErrNotOver
	}
	if !s.CanKeep() {
		return ErrNoSlot
	}
	t := s.last
	s.Kept = append(s.Kept, t)
	s.Restart()
	return nil
}

// Drop forgets the most recently kept self and restarts the loop.
func (s *Session) Drop() error {
	if len(s.Kept) == 0 {
		return ErrNoneKept
	}
	s.Kept = s.Kept[:len(s.Kept)-1]
	s.Restart()
	return nil
}

// Selves is how many selves the loop has (kept and current).
func (s *Session) Selves() int { return len(s.Kept) + 1 }

// Stars a win earns: 1 for the win, 2 within par selves, 3 within par time too.
func Stars(l *Level, selves, tick int) int {
	switch {
	case selves <= l.Par && float64(tick) <= l.ParTime*TPS:
		return 3
	case selves <= l.Par:
		return 2
	}
	return 1
}

// Replay runs a loop from the start with the given takes and returns each
// take filled with its path, life and fate. The world is deterministic, so
// this is exactly what playing them would give.
func Replay(m *Map, takes []Take) []Take {
	roles := make([]Role, len(takes))
	for i, t := range takes {
		roles[i] = t.Role
	}
	w := NewWorld(m, roles)
	out := make([]Take, len(takes))
	for i, t := range takes {
		out[i] = Take{Role: t.Role, Inputs: t.Inputs, DiedAt: -1,
			Path: make([]Vec, 0, LoopTicks), Alive: make([]bool, 0, LoopTicks)}
	}
	ins := make([]Input, len(takes))
	for w.Tick < LoopTicks && !w.Won {
		for i, t := range takes {
			ins[i] = Input{}
			if w.Tick < len(t.Inputs) {
				ins[i] = t.Inputs[w.Tick]
			}
		}
		w.Step(ins)
		for i := range out {
			out[i].Path = append(out[i].Path, w.Selves[i].P)
			out[i].Alive = append(out[i].Alive, w.Selves[i].Alive)
		}
	}
	for i := range out {
		if !w.Selves[i].Alive {
			out[i].DiedAt, out[i].DiedBy = w.Selves[i].DiedAt, w.Selves[i].DiedBy
		}
	}
	return out
}

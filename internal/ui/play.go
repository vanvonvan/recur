package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/render"
	"github.com/vanvonvan/recur/internal/sim"
	"github.com/vanvonvan/recur/internal/store"
)

type playMode int

const (
	mPlay   playMode = iota
	mFast            // the loop runs to its end quickly
	mRewind          // the world runs backward to the start
	mWin             // every core broke: the moment, then the results
	mTake            // watching the winning loop again
)

const (
	rewindTime = 0.85 // seconds
	fastSpeed  = 6    // ticks a frame when ending a loop early
)

// play is a level being played.
type play struct {
	a       *App
	idx     int // index in levels.All
	l       *sim.Level
	s       *sim.Session
	fx      *fx
	mode    playMode
	hist    []*sim.World // the loop so far, one copy a tick, for the rewind
	t       float64      // seconds on this screen
	modeT   float64      // seconds in this mode
	msg     string
	msgT    float64
	swallow bool // the mouse went down on a button: don't act until it is up
	// The result of a win.
	stars    int
	best     bool
	selves   int
	wonTick  int
	take     *sim.World
	takeIns  []sim.Take
	takeStep int
	// intro: the level's card is up, before anything else.
	intro bool
	// demoPilot plays the live self on the title screen.
	demoPilot *sim.Pilot
	// For the coach: how long the player has gone without doing things.
	idleT, noActT float64
	acted         bool
}

func newPlay(a *App, idx int) *play { return newPlayOf(a, idx, levels.All[idx]) }

func newPlayOf(a *App, idx int, l *sim.Level) *play {
	s, err := sim.NewSession(l)
	if err != nil {
		panic(err) // levels are tested
	}
	p := &play{a: a, idx: idx, l: l, s: s, fx: newFX()}
	p.fx.calm = a.st.Calm
	p.say(fmt.Sprintf("Loop 1. Move to begin. %s", firstHint(l)), 6)
	return p
}

func firstHint(l *sim.Level) string {
	if l.Slots == 1 {
		return "One self only."
	}
	return fmt.Sprintf("Up to %d selves.", l.Slots)
}

func (p *play) say(s string, secs float64) { p.msg, p.msgT = s, secs }

// resetLoop forgets everything that only belonged to the loop in progress.
func (p *play) resetLoop() {
	p.hist = p.hist[:0]
	p.fx.clear()
	p.mode = mPlay
	p.modeT = 0
}

func (p *play) setMode(m playMode) { p.mode, p.modeT = m, 0 }

func (p *play) update(in *input) {
	p.t += dt
	if p.intro {
		switch {
		case in.back || in.pressedName("P"):
			p.a.scr = newPause(p.a, p)
		case in.confirm || in.space || in.click:
			p.intro = false
			p.swallow = true
			p.a.ears.ui("select")
		}
		return
	}
	// Escape or P pauses; so does leaving the window mid-loop.
	if p.mode == mPlay && (in.back || in.pressedName("P") || !in.focused && p.s.Phase == sim.Playing) {
		p.a.scr = newPause(p.a, p)
		return
	}
	p.modeT += dt
	if p.msgT > 0 {
		p.msgT -= dt
	}
	if !in.mouseHeld {
		p.swallow = false
	}
	p.fx.step()
	switch p.mode {
	case mPlay:
		p.updatePlay(in)
	case mFast:
		for i := 0; i < fastSpeed && p.s.Phase == sim.Playing; i++ {
			var last sim.Input
			if n := len(p.s.Cur); n > 0 {
				last.AimX, last.AimY = p.s.Cur[n-1].AimX, p.s.Cur[n-1].AimY
			}
			p.tick(last)
		}
		p.afterTick()
	case mRewind:
		if p.modeT >= rewindTime {
			p.finishRewind()
		}
	case mWin:
		if p.modeT > 1.2 {
			switch {
			case in.confirm || in.hit[actEnd]:
				p.next()
			case in.hit[actRetake]:
				p.a.startLevel(p.idx)
			case in.pressedName("T"):
				p.watchTake()
			}
		}
	case mTake:
		p.stepTake()
		if in.confirm || in.back || in.pressedName("T") {
			p.setMode(mWin)
			p.modeT = 2
		}
	}
}

func (p *play) next() {
	if p.idx+1 < len(levels.All) {
		p.a.startLevel(p.idx + 1)
	} else {
		p.a.toSelect()
	}
}

func (p *play) updatePlay(in *input) {
	s := p.s
	if in.hit[actRetake] {
		p.retake()
		return
	}
	if in.hit[actDrop] {
		if s.Drop() == nil {
			p.resetLoop()
			p.say(fmt.Sprintf("Self %d forgotten. Loop %d: move to begin.", s.Selves(), s.Selves()), 4)
			p.a.ears.ui("drop")
		} else {
			p.say("There is no kept self to drop yet.", 3)
			p.a.ears.ui("denied")
		}
		return
	}
	if s.Phase == sim.Ready {
		for r := sim.Role(0); r < sim.NumRoles; r++ {
			if in.hit[actRole1+action(r)] {
				p.chooseRole(r)
			}
		}
		if in.click {
			if r, ok := p.roleAt(in.mx, in.my); ok {
				p.chooseRole(r)
				p.swallow = true
				return
			}
		}
	}
	if in.hit[actEnd] && (s.Phase == sim.Playing || s.Phase == sim.Ready) {
		s.Begin()
		p.setMode(mFast)
		return
	}
	if p.fx.stop > 0 {
		p.fx.stop--
		return
	}
	si := sim.Input{Act: in.held[actAct] && !p.swallow}
	if in.held[actUp] {
		si.Keys |= sim.Up
	}
	if in.held[actDown] {
		si.Keys |= sim.Down
	}
	if in.held[actLeft] {
		si.Keys |= sim.Left
	}
	if in.held[actRight] {
		si.Keys |= sim.Right
	}
	aim := p.a.r.ToWorld(in.mx, in.my)
	si.AimX, si.AimY = float32(aim.X), float32(aim.Y)
	if s.Phase == sim.Ready && si.Keys == 0 {
		p.idleT += dt
	} else {
		p.idleT = 0
	}
	if si.Act {
		p.acted = true
	}
	if s.Phase == sim.Playing && !si.Act {
		p.noActT += dt
	} else {
		p.noActT = 0
	}
	p.tick(si)
	p.afterTick()
}

// retake starts this loop again without keeping it.
func (p *play) retake() {
	p.s.Restart()
	p.resetLoop()
	p.say(fmt.Sprintf("Loop %d again. Move to begin.", p.s.Selves()), 3)
	p.a.ears.ui("retake")
}

func (p *play) chooseRole(r sim.Role) {
	if p.s.SetRole(r) {
		p.a.ears.ui("role")
	} else if !p.s.Offers(r) {
		p.say(fmt.Sprintf("%s isn't available on this level.", r), 3)
		p.a.ears.ui("denied")
	}
}

// tick runs the world once and turns what happened into light and sound.
func (p *play) tick(si sim.Input) {
	s := p.s
	was := s.Phase
	s.Step(si)
	if was == sim.Ready && s.Phase == sim.Ready {
		return
	}
	if was == sim.Ready {
		p.hist = append(p.hist[:0], nil)
	}
	p.hist = append(p.hist, s.W.Clone())
	p.fx.follow(s.W)
	p.fx.events(s.W, s.Me())
	p.fates()
	if me := &s.W.Selves[s.Me()]; !me.Alive && me.DiedAt == s.W.Tick-1 {
		p.say(fmt.Sprintf("You were %s. %s ends the loop early, %s starts it again.", strings.ToLower(diedBy(me.DiedBy)), p.a.binds.short(actEnd), p.a.binds.short(actRetake)), 6)
	}
	if p.demoPilot != nil {
		// The title's loop plays its music, but not its sounds.
		quiet := *s.W
		quiet.Events = nil
		p.a.ears.world(&quiet, s.Me())
	} else {
		p.a.ears.world(s.W, s.Me())
	}
}

// fates tells the player when the past changed: a kept self that fell last
// loop lives past that moment, or one that lived falls, or one goes another
// way than it did.
func (p *play) fates() {
	s := p.s
	tick := s.W.Tick - 1
	for i, k := range s.Kept {
		g := &s.W.Selves[i]
		col := render.GhostColour(i)
		// A self that falls about when it fell last time met the same fate:
		// only a real change is worth a word.
		const same = 30
		if k.DiedAt >= 0 && tick == k.DiedAt+same && g.Alive {
			p.fx.pop(fmt.Sprintf("%d SAVED", i+1), g.P, col, true)
			p.fx.ring(g.P, 2, 0.6, 1, col)
			p.a.ears.ui("saved")
		}
		if !g.Alive && g.DiedAt == tick && (k.DiedAt < 0 || tick < k.DiedAt-same || tick > k.DiedAt+same) {
			p.fx.pop(fmt.Sprintf("%d FELL", i+1), g.P, render.Foe, true)
			p.a.ears.ui("lost")
		}
		if s.Diverged[i] == tick && g.Alive && !(k.DiedAt >= 0 && tick >= k.DiedAt) {
			p.fx.pop("changed", g.P, col, false)
			p.fx.ring(g.P, 1.2, 0.4, 1, col)
		}
	}
}

func (p *play) afterTick() {
	switch p.s.Phase {
	case sim.Over:
		p.setMode(mRewind)
		p.a.ears.ui("rewind")
	case sim.Won:
		p.win()
	}
}

func (p *play) finishRewind() {
	s := p.s
	p.resetLoop()
	if s.CanKeep() {
		_ = s.Keep()
		p.say(fmt.Sprintf("Self %d kept: it will do exactly what you did. Loop %d: move to begin.", len(s.Kept), s.Selves()), 5)
		return
	}
	s.Restart()
	if s.L.Slots == 1 {
		p.say("Try again: move to begin.", 4)
	} else {
		p.say(fmt.Sprintf("No room for another self (%d at most). Try this loop again, or drop the last self with %s.", s.L.Slots, p.a.binds.label(actDrop)), 6)
	}
}

func (p *play) win() {
	p.setMode(mWin)
	p.msgT = 0
	s := p.s
	p.selves, p.wonTick = s.Selves(), s.W.WonAt
	p.stars = sim.Stars(p.l, p.selves, p.wonTick)
	p.best = p.a.st.Record(p.l.ID, store.Best{Stars: p.stars, Selves: p.selves, Tick: p.wonTick})
	p.a.save()
	p.a.ears.ui("win")
	p.takeIns = append(append([]sim.Take{}, s.Kept...), sim.Take{Role: s.Role, Inputs: append([]sim.Input{}, s.Cur...)})
}

func (p *play) watchTake() {
	roles := make([]sim.Role, len(p.takeIns))
	for i, t := range p.takeIns {
		roles[i] = t.Role
	}
	p.take = sim.NewWorld(p.s.M, roles)
	p.takeStep = 0
	p.fx.clear()
	p.setMode(mTake)
}

// stepTake plays the winning loop at half speed, then holds on the end.
func (p *play) stepTake() {
	w := p.take
	p.takeStep++
	if p.takeStep%2 == 1 || w.Won && w.Tick > w.WonAt+90 {
		return
	}
	if w.Won {
		w.Tick++
		return
	}
	ins := make([]sim.Input, len(p.takeIns))
	for i, t := range p.takeIns {
		if w.Tick < len(t.Inputs) {
			ins[i] = t.Inputs[w.Tick]
		}
	}
	w.Step(ins)
	p.fx.follow(w)
	p.fx.events(w, -1)
	p.a.ears.world(w, -1)
}

// scene is what the arena shows now.
func (p *play) scene() *render.Scene {
	sc := &render.Scene{W: p.s.W, Me: p.s.Me(), T: p.t, Trails: p.fx.trails,
		Parts: p.fx.parts, Rings: p.fx.rings, Shake: p.fx.shakeVec(), Flash: p.fx.flash, FlashA: p.fx.flashA, Hurt: p.fx.hurt,
		Calm: p.a.st.Calm, Progress: float64(p.s.W.Tick) / sim.LoopTicks}
	switch p.mode {
	case mPlay:
		if p.s.Phase == sim.Ready {
			sc.Ready = true
			for _, k := range p.s.Kept {
				sc.Ghosts = append(sc.Ghosts, render.GhostLine{Path: k.Path, DiedAt: k.DiedAt, DiedBy: k.DiedBy})
			}
		}
	case mRewind:
		n := len(p.hist)
		f := math.Min(1, p.modeT/rewindTime)
		e := f * f * (3 - 2*f)
		i := int(math.Round(float64(n-1) * (1 - e)))
		i = max(1, min(n-1, i))
		if n > 1 {
			sc.W = p.hist[i]
			sc.Trails = rewindTrails(p.hist, i)
		}
		sc.Flash, sc.FlashA = render.RGB{R: 0.5, G: 0.7, B: 1}, 0.25*math.Sin(f*math.Pi)
		sc.Rewind = math.Sin(f * math.Pi)
		sc.Progress = float64(sc.W.Tick) / sim.LoopTicks
	case mTake:
		sc.W, sc.Me = p.take, -1
		sc.Progress = float64(p.take.Tick) / sim.LoopTicks
	}
	return sc
}

// rewindTrails draws each self's path ahead of where the rewind has reached,
// so the selves streak backward.
func rewindTrails(hist []*sim.World, at int) [][]sim.Vec {
	w := hist[at]
	out := make([][]sim.Vec, len(w.Selves))
	for i := range w.Selves {
		for k := min(len(hist)-1, at+40); k >= at; k -= 3 {
			if hist[k] != nil {
				out[i] = append(out[i], hist[k].Selves[i].P)
			}
		}
	}
	return out
}

func (p *play) draw(dst *ebiten.Image) {
	lay := layoutFor(dst.Bounds().Dx(), dst.Bounds().Dy())
	p.a.r.Fit(dst.Bounds().Dx(), dst.Bounds().Dy(), lay.arena.x, lay.arena.y, lay.arena.w, lay.arena.h)
	sc := p.scene()
	p.a.r.Draw(dst, sc)
	p.drawLabels(dst, sc, lay)
	p.drawHUD(dst, lay)
	if p.mode == mRewind {
		drawRewindHUD(dst, lay, p.modeT/rewindTime)
	}
	if p.mode == mWin && p.modeT > 1.0 {
		p.drawResults(dst, lay)
	}
	if p.mode == mTake {
		p.drawTakeHUD(dst, lay)
	}
	if p.intro {
		p.drawIntro(dst, lay)
	}
}

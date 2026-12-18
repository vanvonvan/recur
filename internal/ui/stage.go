package ui

import (
	"fmt"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/sim"
	"github.com/vanvonvan/recur/internal/store"
)

// Stages are the screens the shot tool can picture, set up as if played.
var Stages = []string{"title", "levels", "intro", "ready", "play", "fall", "rewind", "win", "take", "pause", "help", "help-4", "settings", "controls", "controls-wait"}

func stageApp(w, h int) *App {
	a := newApp(store.Fresh(""), nil)
	a.w, a.h = w, h
	return a
}

// drive plays the current self with a pilot for up to n ticks.
func (p *play) drive(pl *sim.Pilot, n int) {
	p.s.Begin()
	for i := 0; i < n && p.s.Phase == sim.Playing; i++ {
		p.t += dt
		p.fx.step()
		p.tick(pl.Next(p.s.W, p.s.Me()))
	}
}

// keep ends the loop with a pilot and keeps it.
func (p *play) keepWith(pl sim.Pilot) {
	p.s.SetRole(pl.Role)
	p.drive(&pl, sim.LoopTicks)
	p.s.FastForward()
	if err := p.s.Keep(); err != nil {
		panic(err)
	}
	p.resetLoop()
}

func (a *App) setup(name string) error {
	err := a.setupOnly(name)
	if p, ok := a.scr.(*play); ok && name != "intro" {
		p.intro = false
	}
	return err
}

// progress gives the stage app a player part way through the game.
func (a *App) progress() {
	for i, l := range levels.All[:6] {
		a.st.Levels[l.ID] = store.Best{Stars: 3 - i%2, Selves: l.Par, Tick: 300 + 20*i}
	}
	a.st.Last = levels.All[9].ID
}

func (a *App) setupOnly(name string) error {
	// "at-2-4-310": level 2-4's solution, the last self live, at tick 310.
	if rest, ok := strings.CutPrefix(name, "at-"); ok {
		i := strings.LastIndex(rest, "-")
		id, n := rest[:i], 0
		fmt.Sscan(rest[i+1:], &n)
		idx := -1
		for j, l := range levels.All {
			if l.ID == id {
				idx = j
			}
		}
		if idx < 0 {
			return fmt.Errorf("no level %s", id)
		}
		a.startLevel(idx)
		p := a.scr.(*play)
		sol := levels.Solutions[id]
		for _, pl := range sol[:len(sol)-1] {
			p.keepWith(pl)
		}
		pl := sol[len(sol)-1]
		p.s.SetRole(pl.Role)
		if n > 0 {
			p.drive(&pl, n)
		}
		p.msgT = 0
		return nil
	}
	switch name {
	case "title":
		a.progress()
		a.toTitle()
		t := a.scr.(*title)
		for i := 0; i < 200; i++ {
			t.update(&input{focused: true})
		}
	case "levels":
		a.progress()
		a.toSelect()
	case "intro":
		a.startLevel(9)
	case "pause":
		a.startLevel(9)
		p := a.scr.(*play)
		sol := levels.Solutions[p.l.ID]
		p.keepWith(sol[0])
		pl := sol[1]
		p.s.SetRole(pl.Role)
		p.drive(&pl, 200)
		p.msgT = 0
		p.intro = false
		a.scr = newPause(a, p)
	case "help":
		a.scr = newHelp(a, newTitle(a))
	case "help-4":
		h := newHelp(a, newTitle(a))
		h.page = len(helpPages) - 1
		a.scr = h
	case "settings":
		a.scr = newSettings(a, newTitle(a))
	case "controls", "controls-wait":
		c := newControls(a, newTitle(a))
		c.row, c.slot = int(actAct), 1
		c.waiting = name == "controls-wait"
		a.scr = c
	case "fall":
		a.startLevel(9)
		p := a.scr.(*play)
		pl := sim.Pilot{Role: sim.Blade, Orders: []sim.Order{sim.GoNear(1, 0)}}
		p.s.SetRole(pl.Role)
		p.s.Begin()
		for i := 0; i < sim.LoopTicks && p.s.Phase == sim.Playing; i++ {
			p.t += dt
			p.fx.step()
			p.tick(pl.Next(p.s.W, p.s.Me()))
			if !p.s.W.Selves[0].Alive && p.s.W.Tick > p.s.W.Selves[0].DiedAt+8 {
				break
			}
		}
		if p.s.W.Selves[0].Alive {
			return fmt.Errorf("stage fall: the self never fell")
		}
	case "ready", "play", "rewind", "win", "take":
		idx := 9 // 3-1, The Pack: a lure, hunters, three cores
		a.startLevel(idx)
		p := a.scr.(*play)
		sol := levels.Solutions[levels.All[idx].ID]
		for _, pl := range sol[:len(sol)-1] {
			p.keepWith(pl)
		}
		if name == "ready" {
			p.msgT = 0
			p.t = 2
			p.s.SetRole(sol[len(sol)-1].Role)
			return nil
		}
		pl := sol[len(sol)-1]
		p.s.SetRole(pl.Role)
		switch name {
		case "play":
			p.drive(&pl, 250)
			p.msgT = 0
		case "rewind":
			p.drive(&pl, 300)
			p.s.FastForward()
			p.hist = append(p.hist, p.s.W.Clone())
			p.setMode(mRewind)
			p.modeT = rewindTime * 0.35
		case "win", "take":
			p.drive(&pl, sim.LoopTicks)
			if p.s.Phase != sim.Won {
				return fmt.Errorf("stage %s: the solution didn't win (cores left %d)", name, p.s.W.CoresLeft())
			}
			p.win()
			p.modeT = 2
			if name == "take" {
				p.watchTake()
				for i := 0; i < 2*int(float64(p.wonTick)*0.8); i++ {
					p.t += dt
					p.fx.step()
					p.stepTake()
				}
			}
		}
	default:
		return fmt.Errorf("no stage %q (have %v)", name, Stages)
	}
	return nil
}

// Stage draws one named screen.
func Stage(name string, dst *ebiten.Image) error {
	a := stageApp(dst.Bounds().Dx(), dst.Bounds().Dy())
	if err := a.setup(name); err != nil {
		return err
	}
	a.Draw(dst)
	return nil
}

// StageDrawer sets a screen up and returns a function that draws it, for timing.
func StageDrawer(name string, w, h int) (func(*ebiten.Image), error) {
	a := stageApp(w, h)
	if err := a.setup(name); err != nil {
		return nil, err
	}
	return func(dst *ebiten.Image) { a.Draw(dst) }, nil
}

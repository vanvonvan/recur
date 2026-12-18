package ui

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/sim"
	"github.com/vanvonvan/recur/internal/store"
)

// Stages are the screens the shot tool can picture, set up as if played.
var Stages = []string{"select", "ready", "play", "rewind", "win", "take"}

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
		p.tick(pl.Next(&p.s.W.Selves[p.s.Me()], p.s.W.Tick))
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
	switch name {
	case "select":
		a.st.Levels["1-1"] = store.Best{Stars: 3, Selves: 1, Tick: 100}
		a.st.Levels["1-2"] = store.Best{Stars: 2, Selves: 2, Tick: 400}
		a.toSelect()
	case "ready", "play", "rewind", "win", "take":
		a.startLevel(2)
		p := a.scr.(*play)
		p.keepWith(sim.Pilot{Role: sim.Blade, Orders: []sim.Order{sim.Go(8, 4), sim.Go(18, 3.5), sim.Dash(22.5, 3.5), sim.Wait(600)}})
		if name == "ready" {
			p.msgT = 0
			p.t = 2
			return nil
		}
		pl := sim.Pilot{Role: sim.Blade, Orders: []sim.Order{sim.Go(8, 15), sim.Go(17, 16.5), sim.Dash(22.5, 16.5), sim.Go(24, 12), sim.Dash(28.5, 9.5), sim.Wait(600)}}
		switch name {
		case "play":
			p.drive(&pl, 75)
			p.msgT = 0
		case "rewind":
			p.drive(&pl, 200)
			p.s.FastForward()
			p.hist = append(p.hist, p.s.W.Clone())
			p.setMode(mRewind)
			p.modeT = rewindTime * 0.35
		case "win", "take":
			p.drive(&pl, sim.LoopTicks)
			if p.s.Phase != sim.Won {
				return fmt.Errorf("stage %s: the scripted loop didn't win (cores left %d)", name, p.s.W.CoresLeft())
			}
			p.win()
			p.modeT = 2
			if name == "take" {
				p.watchTake()
				for i := 0; i < 260; i++ {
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

var _ = levels.All

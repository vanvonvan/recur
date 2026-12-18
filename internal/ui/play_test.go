package ui

import (
	"github.com/vanvonvan/recur/internal/levels"
	"math"
	"testing"

	"github.com/vanvonvan/recur/internal/sim"
	"github.com/vanvonvan/recur/internal/store"
)

func testApp(t *testing.T) *App {
	t.Helper()
	a := newApp(store.Fresh(""), nil)
	a.w, a.h = 2880, 1800 // a Retina window
	return a
}

// startNoIntro opens a level with its card already dismissed.
func startNoIntro(a *App, i int) {
	a.startLevel(i)
	a.scr.(*play).intro = false
}

func idle() *input { return &input{focused: true} }

// The mouse aims exactly where it points, at Retina size: the cursor is in
// device pixels already, and so is the arena's placement.
func TestAimIsExact(t *testing.T) {
	a := testApp(t)
	startNoIntro(a, 0)
	p := a.scr.(*play)
	lay := layoutFor(a.w, a.h)
	a.r.Fit(a.w, a.h, lay.arena.x, lay.arena.y, lay.arena.w, lay.arena.h)
	want := sim.Vec{X: 17.25, Y: 6.5}
	x, y := a.r.ToScreen(want)
	in := &input{focused: true, mx: x, my: y}
	in.held[actRight] = true
	p.update(in)
	got := p.s.W.Selves[0].Aim
	if math.Abs(got.X-want.X) > 1e-3 || math.Abs(got.Y-want.Y) > 1e-3 {
		t.Fatalf("aimed at %v, pointed at %v", got, want)
	}
	// The whole arena fits in the window.
	x0, y0 := a.r.ToScreen(sim.Vec{X: 1, Y: 1})
	x1, y1 := a.r.ToScreen(sim.Vec{X: sim.GridW - 1, Y: sim.GridH - 1})
	if x0 < 0 || y0 < lay.top.h || x1 > float64(a.w) || y1 > lay.bottom.y {
		t.Fatalf("arena %v,%v to %v,%v leaves its space", x0, y0, x1, y1)
	}
}

func TestLoopRewindsAndKeeps(t *testing.T) {
	a := testApp(t)
	startNoIntro(a, 1)
	p := a.scr.(*play)
	in := idle()
	in.held[actUp] = true
	p.update(in)
	if p.s.Phase != sim.Playing {
		t.Fatal("moving didn't start the loop")
	}
	for i := 0; i < sim.LoopTicks+5 && p.mode == mPlay; i++ {
		p.update(idle())
	}
	if p.mode != mRewind {
		t.Fatalf("mode %d after the loop", p.mode)
	}
	for i := 0; i < 120 && p.mode == mRewind; i++ {
		p.update(idle())
	}
	if p.mode != mPlay || len(p.s.Kept) != 1 || p.s.Phase != sim.Ready {
		t.Fatalf("after rewind: mode %d kept %d phase %d", p.mode, len(p.s.Kept), p.s.Phase)
	}
	// Retake and drop.
	in = idle()
	in.hit[actDrop] = true
	p.update(in)
	if len(p.s.Kept) != 0 {
		t.Fatal("drop didn't drop")
	}
}

func TestEndLoopFastForwards(t *testing.T) {
	a := testApp(t)
	startNoIntro(a, 1)
	p := a.scr.(*play)
	in := idle()
	in.hit[actEnd] = true
	p.update(in)
	if p.mode != mFast {
		t.Fatal("end didn't fast-forward")
	}
	for i := 0; i < 200 && p.mode == mFast; i++ {
		p.update(idle())
	}
	if p.mode != mRewind {
		t.Fatalf("mode %d", p.mode)
	}
}

func TestRoleKeysOnlyBeforeTheLoop(t *testing.T) {
	a := testApp(t)
	idx := -1
	for i, l := range levels.All {
		if len(l.Roles) > 1 {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Skip("no level offers a second role yet")
	}
	startNoIntro(a, idx)
	p := a.scr.(*play)
	r := p.l.Roles[1]
	in := idle()
	in.hit[actRole1+action(r)] = true
	p.update(in)
	if p.s.Role != r {
		t.Fatal("role key didn't choose")
	}
}

func TestWinRecordsStars(t *testing.T) {
	a := testApp(t)
	startNoIntro(a, 0)
	p := a.scr.(*play)
	pl := sim.Pilot{Role: sim.Blade, Orders: []sim.Order{sim.Go(15.5, 3.5), sim.Go(21, 9.5), sim.Dash(24.5, 9.5)}}
	p.drive(&pl, sim.LoopTicks)
	if p.s.Phase != sim.Won {
		t.Fatalf("pilot didn't win 1-1: cores left %d", p.s.W.CoresLeft())
	}
	p.afterTick()
	if p.mode != mWin || p.stars < 1 {
		t.Fatalf("mode %d stars %d", p.mode, p.stars)
	}
	if b := a.st.Levels["1-1"]; b.Stars != p.stars {
		t.Fatalf("recorded %+v", b)
	}
}

// room is an open arena with things placed at cells, for tests.
func room(roles []sim.Role, place map[[2]int]byte) *sim.Level {
	rows := make([]string, sim.GridH)
	for y := range rows {
		b := make([]byte, sim.GridW)
		for x := range b {
			b[x] = '.'
			if x == 0 || y == 0 || x == sim.GridW-1 || y == sim.GridH-1 {
				b[x] = '#'
			}
			if c, ok := place[[2]int{x, y}]; ok {
				b[x] = c
			}
		}
		rows[y] = string(b)
	}
	return &sim.Level{ID: "t", Name: "Test", Slots: 3, Par: 2, ParTime: 9, Roles: roles, Rows: rows}
}

// When the present saves a ghost that fell last loop, the game says so.
func TestSavedGhostIsAnnounced(t *testing.T) {
	a := testApp(t)
	place := map[[2]int]byte{{3, 10}: 'S', {28, 3}: 'C', {14, 10}: 't'}
	for y := 8; y <= 12; y++ {
		place[[2]int{11, y}] = '#'
	}
	a.scr = newPlayOf(a, 0, room([]sim.Role{sim.Blade}, place))
	p := a.scr.(*play)
	p.keepWith(sim.Pilot{Role: sim.Blade, Orders: []sim.Order{sim.Go(8.5, 18.5), sim.Wait(600)}})
	if p.s.Kept[0].DiedAt < 0 {
		t.Fatal("loop 1 self wasn't shot")
	}
	pl := sim.Pilot{Role: sim.Blade, Orders: []sim.Order{sim.Go(10.4, 7.5), sim.Go(11.6, 7.5), sim.Dash(14.5, 10.5)}}
	p.s.Begin()
	saw := false
	for i := 0; i < sim.LoopTicks && p.s.Phase == sim.Playing; i++ {
		p.tick(pl.Next(p.s.W, 1))
		for _, q := range p.fx.pops {
			if q.text == "1 SAVED" {
				saw = true
			}
		}
	}
	if p.s.W.Foes[0].Alive || !p.s.W.Selves[0].Alive {
		t.Fatal("the scripted loop didn't save the ghost")
	}
	if !saw {
		t.Fatal("a saved ghost wasn't announced")
	}
}

func TestFoesSayWhatTheyDo(t *testing.T) {
	w := &sim.World{Selves: make([]sim.Self, 3)}
	cases := []struct {
		f    sim.Foe
		want string
	}{
		{sim.Foe{Kind: sim.KTurret, Alive: true, Target: -1}, ""},
		{sim.Foe{Kind: sim.KTurret, Alive: true, Target: 2, Lock: 5}, "AIMING AT YOU"},
		{sim.Foe{Kind: sim.KTurret, Alive: true, Target: 0, Lock: 5}, "AIMING AT 1"},
		{sim.Foe{Kind: sim.KTurret, Alive: true, Target: 3, Lock: 5}, "AIMING AT THE BEACON"},
		{sim.Foe{Kind: sim.KHunter, Alive: true, Target: 2, Chase: true}, "CHASING YOU"},
		{sim.Foe{Kind: sim.KSentinel, Alive: true, Target: -1, Chase: true}, "SEARCHING"},
		{sim.Foe{Kind: sim.KHunter, Alive: true, Target: 2, Chase: true, Stun: 9}, "STUNNED"},
		{sim.Foe{Kind: sim.KHunter, Alive: false, Target: 2, Chase: true}, ""},
	}
	for i, c := range cases {
		if got := foeCaption(w, &c.f, 2); got != c.want {
			t.Errorf("case %d: %q, want %q", i, got, c.want)
		}
	}
}

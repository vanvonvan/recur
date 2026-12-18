package ui

import (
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

func idle() *input { return &input{} }

// The mouse aims exactly where it points, at Retina size: the cursor is in
// device pixels already, and so is the arena's placement.
func TestAimIsExact(t *testing.T) {
	a := testApp(t)
	a.startLevel(0)
	p := a.scr.(*play)
	lay := layoutFor(a.w, a.h)
	a.r.Fit(a.w, a.h, lay.arena.x, lay.arena.y, lay.arena.w, lay.arena.h)
	want := sim.Vec{X: 17.25, Y: 6.5}
	x, y := a.r.ToScreen(want)
	in := &input{mx: x, my: y}
	in.held[actRight] = true
	p.update(in)
	got := p.s.W.Selves[0].Aim
	if math.Abs(got.X-want.X) > 1e-3 || math.Abs(got.Y-want.Y) > 1e-3 {
		t.Fatalf("aimed at %v, pointed at %v", got, want)
	}
	// The whole arena fits in the window.
	x0, y0 := a.r.ToScreen(sim.Vec{})
	x1, y1 := a.r.ToScreen(sim.Vec{X: sim.GridW, Y: sim.GridH})
	if x0 < 0 || y0 < lay.top.h || x1 > float64(a.w) || y1 > lay.bottom.y {
		t.Fatalf("arena %v,%v to %v,%v leaves its space", x0, y0, x1, y1)
	}
}

func TestLoopRewindsAndKeeps(t *testing.T) {
	a := testApp(t)
	a.startLevel(1)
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
	a.startLevel(1)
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
	for i, l := range allLevels() {
		if len(l.Roles) > 1 {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Skip("no level offers a second role yet")
	}
	a.startLevel(idx)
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
	a.startLevel(0)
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

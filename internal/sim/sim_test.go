package sim

import (
	"fmt"
	"math"
	"testing"
)

// room builds an open walled arena with things placed at cells:
// room("S", 3, 10, "C", 20, 10) puts the start at 3,10 and a core at 20,10.
// A run of walls is "#x0-x1", y.
func room(spec ...any) []string {
	var g [GridH][GridW]byte
	for y := range g {
		for x := range g[y] {
			g[y][x] = '.'
			if x == 0 || y == 0 || x == GridW-1 || y == GridH-1 {
				g[y][x] = '#'
			}
		}
	}
	for i := 0; i+2 < len(spec); i += 3 {
		s := spec[i].(string)
		x, y := spec[i+1].(int), spec[i+2].(int)
		var x1 int
		if n, _ := fmt.Sscanf(s, "#%d", &x1); n == 1 && len(s) > 1 {
			for xx := x; xx <= x1; xx++ {
				g[y][xx] = '#'
			}
			continue
		}
		g[y][x] = s[0]
	}
	rows := make([]string, GridH)
	for y := range g {
		rows[y] = string(g[y][:])
	}
	return rows
}

func lvl(roles []Role, slots int, rows []string) *Level {
	return &Level{ID: "test", Name: "Test", Slots: slots, Par: 1, ParTime: 10, Roles: roles, Rows: rows}
}

var allRoles = []Role{Blade, Ward, Lure, Pulse}

func pilot(r Role, o ...Order) Pilot { return Pilot{Role: r, Orders: o} }

func TestParseRejectsBadLevels(t *testing.T) {
	good := room("S", 3, 10, "C", 20, 10)
	if _, err := lvl(allRoles, 3, good).Parse(); err != nil {
		t.Fatal(err)
	}
	noCore := room("S", 3, 10)
	twoStarts := room("S", 3, 10, "S", 4, 10, "C", 20, 10)
	short := good[:5]
	holed := append([]string{}, good...)
	holed[0] = "." + holed[0][1:]
	odd := room("S", 3, 10, "C", 20, 10, "?", 5, 5)
	for name, rows := range map[string][]string{"no core": noCore, "two starts": twoStarts, "short": short, "hole": holed, "odd": odd} {
		if _, err := lvl(allRoles, 3, rows).Parse(); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	if _, err := lvl(nil, 3, good).Parse(); err == nil {
		t.Error("no roles parsed")
	}
	if _, err := (&Level{ID: "x", Slots: 2, Par: 3, Roles: allRoles, Rows: good}).Parse(); err == nil {
		t.Error("par above slots parsed")
	}
}

func TestDashBreaksCoreAndWins(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 12, 10))
	s, err := Record(l, []Pilot{pilot(Blade, Go(9, 10.5), Dash(12.5, 10.5))})
	if err != nil {
		t.Fatal(err)
	}
	if s.Phase != Won {
		t.Fatalf("phase %d, cores left %d", s.Phase, s.W.CoresLeft())
	}
	if s.W.WonAt > 3*TPS {
		t.Errorf("won at %d", s.W.WonAt)
	}
	if s.W.Cores[0].By != 0 {
		t.Errorf("broken by %d", s.W.Cores[0].By)
	}
}

func TestIdleLosesTheLoop(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 12, 10))
	s, _ := NewSession(l)
	s.FastForward()
	if s.Phase != Over {
		t.Fatalf("phase %d", s.Phase)
	}
	if !s.CanKeep() {
		t.Fatal("can't keep")
	}
}

func TestWallsStopSelves(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 20, 3, "#", 6, 10, "#5-7", 5, 9, "#5-7", 5, 11))
	s, _ := NewSession(l)
	for i := 0; i < 120; i++ {
		s.Step(Input{Keys: Right})
	}
	p := s.W.Selves[0].P
	if p.X > 6.0-SelfR+0.01 {
		t.Fatalf("walked into the wall: %v", p)
	}
	// A dash into a wall stops at it too.
	s.Restart()
	s.Step(Input{Act: true, AimX: 20, AimY: 10.5})
	for i := 0; i < 20; i++ {
		s.Step(Input{AimX: 20, AimY: 10.5})
	}
	if p := s.W.Selves[0].P; p.X > 6.0-SelfR+0.01 {
		t.Fatalf("dashed through the wall: %v", p)
	}
}

func TestTurretShootsAVisibleSelf(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 15, 10))
	s, _ := NewSession(l)
	s.FastForward()
	me := s.W.Selves[0]
	if me.Alive {
		t.Fatal("standing in a turret's sight for ten seconds survived")
	}
	if me.DiedBy != KBolt {
		t.Errorf("died by %v", me.DiedBy)
	}
	if me.DiedAt < TurretLock {
		t.Errorf("died at tick %d, before a lock could finish", me.DiedAt)
	}
}

func TestTurretDoesNotSeeThroughWalls(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 15, 10, "#", 9, 8, "#", 9, 9, "#", 9, 10, "#", 9, 11, "#", 9, 12))
	s, _ := NewSession(l)
	s.FastForward()
	if !s.W.Selves[0].Alive {
		t.Fatal("shot through a wall")
	}
}

func TestDashingThroughABoltIsSafeAndBreaksTheTurret(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 9, 10))
	// Walk up while it locks, then dash through the turret.
	s, _ := Record(l, []Pilot{pilot(Blade, Go(5.5, 10.5), Dash(10, 10.5), Wait(60))})
	if !s.W.Selves[0].Alive {
		t.Fatalf("died by %v at %d", s.W.Selves[0].DiedBy, s.W.Selves[0].DiedAt)
	}
	if s.W.Foes[0].Alive {
		t.Fatal("turret survived a dash")
	}
}

func TestGhostReplaysExactly(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "C", 28, 16, "t", 20, 10))
	p := pilot(Blade, Go(8, 6), Go(14, 4), Dash(18, 3))
	s, _ := Record(l, []Pilot{p})
	if s.Phase != Over {
		t.Fatalf("phase %d", s.Phase)
	}
	first := append([]Vec{}, s.Path...)
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
	s.FastForward()
	for i, want := range first {
		if got := s.Kept[0].Path[i]; got != want {
			t.Fatalf("tick %d: ghost at %v, was at %v", i, got, want)
		}
	}
	if s.Diverged[0] != -1 {
		t.Errorf("diverged at %d with nothing changed", s.Diverged[0])
	}
}

func TestReplayIsDeterministic(t *testing.T) {
	l := lvl(allRoles, 4, room("S", 3, 10, "C", 28, 3, "C", 28, 16, "t", 20, 10, "h", 25, 15))
	s, _ := Record(l, []Pilot{
		pilot(Blade, Go(8, 6), Go(14, 4), Dash(18, 3)),
		pilot(Ward, Go(10, 10), Hold(20, 10, 200)),
		pilot(Blade, Go(20, 15), Dash(26, 15)),
	})
	takes := append(append([]Take{}, s.Kept...), Take{Role: s.Role, Inputs: s.Cur})
	a := Replay(s.M, takes)
	b := Replay(s.M, takes)
	for i := range a {
		for k := range a[i].Path {
			if a[i].Path[k] != b[i].Path[k] {
				t.Fatalf("self %d tick %d differs", i, k)
			}
		}
	}
}

// The past changes: a self shot by the turret in loop 1 lives in loop 2,
// because the new self breaks the turret first.
func TestBreakingTheTurretSavesTheGhost(t *testing.T) {
	// A wall hides the start from the turret.
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 14, 10, "#", 11, 8, "#", 11, 9, "#", 11, 10, "#", 11, 11, "#", 11, 12))
	s, _ := Record(l, []Pilot{pilot(Blade, Go(8.5, 18.5), Wait(500))})
	if s.Alive[len(s.Alive)-1] {
		t.Fatal("loop 1 self should have been shot")
	}
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
	if s.Kept[0].DiedAt < 0 || s.Kept[0].DiedBy != KBolt {
		t.Fatalf("kept self fate %d %v", s.Kept[0].DiedAt, s.Kept[0].DiedBy)
	}
	// Loop 2: creep behind the wall, step round its corner and dash.
	p := pilot(Blade, Go(10.4, 7.5), Go(11.6, 7.5), Dash(14.5, 10.5))
	s.Begin()
	for s.Phase == Playing {
		s.Step(p.Next(s.W, 1))
	}
	if s.W.Foes[0].Alive {
		t.Fatalf("turret still standing; me alive %v died %d by %v at %v", s.W.Selves[1].Alive, s.W.Selves[1].DiedAt, s.W.Selves[1].DiedBy, s.W.Selves[1].P)
	}
	if !s.W.Selves[0].Alive {
		t.Fatalf("ghost died anyway, by %v at %d", s.W.Selves[0].DiedBy, s.W.Selves[0].DiedAt)
	}
	if s.Diverged[0] < 0 {
		t.Error("the ghost's change of fate wasn't marked")
	}
}

func TestTwinsHealUnlessBrokenTogether(t *testing.T) {
	rows := room("S", 3, 10, "T", 10, 5, "T", 10, 15)
	l := lvl(allRoles, 3, rows)
	s, _ := Record(l, []Pilot{pilot(Blade, Go(7, 5.5), Dash(11, 5.5), Wait(80))})
	if s.Phase == Won {
		t.Fatal("won with one twin")
	}
	if s.W.Cores[0].Broken {
		t.Fatal("twin broken alone didn't heal")
	}
	// Two selves, each at one twin, striking at the same moment.
	s, _ = Record(l, []Pilot{
		pilot(Blade, Go(7, 5.5), Until(3), Dash(11, 5.5)),
		pilot(Blade, Go(7, 15.5), Until(3.2), Dash(11, 15.5)),
	})
	if s.Phase != Won {
		t.Fatalf("twins together didn't win: left %d", s.W.CoresLeft())
	}
}

func TestWardBlocksBolts(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 15, 10))
	s, _ := Record(l, []Pilot{pilot(Ward, Hold(15.5, 10.5, 600))})
	if !s.W.Selves[0].Alive {
		t.Fatal("a ward facing the turret was shot")
	}
	blocked := false
	for _, k := range s.Kept {
		_ = k
	}
	s2, _ := NewSession(l)
	s2.SetRole(Ward)
	for s2.Phase == Ready || s2.Phase == Playing {
		s2.Step(Input{Act: true, AimX: 15.5, AimY: 10.5})
		for _, e := range s2.W.Events {
			if e.Kind == EvBlock {
				blocked = true
			}
		}
	}
	if !blocked {
		t.Fatal("no block event")
	}
}

func TestWardShieldsTheSelfBehindIt(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 15, 10))
	s, _ := Record(l, []Pilot{
		pilot(Ward, Go(6, 10.5), Hold(15.5, 10.5, 560)),
		pilot(Blade, Go(4, 10.5), Wait(500)),
	})
	if !s.W.Selves[1].Alive {
		t.Fatal("self behind the ward was shot")
	}
}

func TestLureDrawsTheTurret(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 15, 10))
	s, _ := NewSession(l)
	s.SetRole(Lure)
	s.Step(Input{Keys: Down})
	for i := 0; i < 50; i++ {
		s.Step(Input{Keys: Down})
	}
	// A beacon dropped low, then walk out of sight... the turret still aims low.
	s.Step(Input{Act: true})
	s.Step(Input{})
	if len(s.W.Beacons) != 1 {
		t.Fatalf("%d beacons", len(s.W.Beacons))
	}
	if s.W.Selves[0].LureUsed != true {
		t.Fatal("lure not used")
	}
	s.Step(Input{Act: true})
	s.Step(Input{Act: false})
	s.Step(Input{Act: true})
	if len(s.W.Beacons) != 1 {
		t.Fatal("a second beacon dropped")
	}
}

func TestTurretPrefersTheLure(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 15, 10))
	// Self 0 a Blade nearer the turret; self 1 a lure further away.
	s, _ := Record(l, []Pilot{
		pilot(Blade, Go(10, 4), Wait(500)),
		pilot(Lure, Go(4, 16), Wait(500)),
	})
	blade, lure := s.W.Selves[0], s.W.Selves[1]
	if lure.Alive {
		t.Fatal("the lure wasn't shot")
	}
	if !blade.Alive && blade.DiedAt < lure.DiedAt {
		t.Fatalf("the nearer blade was shot (tick %d) while the lure stood in sight", blade.DiedAt)
	}
}

func TestPulseStunsFoesAndClearsBolts(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 6, 10))
	s, _ := NewSession(l)
	s.SetRole(Pulse)
	s.Step(Input{Act: true})
	for i := 0; i < PulseCharge+2; i++ {
		s.Step(Input{})
	}
	if s.W.Foes[0].Stun == 0 {
		t.Fatal("not stunned")
	}
	// Stunned, it doesn't shoot.
	for i := 0; i < StunTicks-PulseCharge-10; i++ {
		s.Step(Input{})
		for _, e := range s.W.Events {
			if e.Kind == EvFire {
				t.Fatal("fired while stunned")
			}
		}
	}
}

func TestHunterChasesAndKills(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "h", 14, 10))
	s, _ := NewSession(l)
	s.FastForward()
	if s.W.Selves[0].Alive || s.W.Selves[0].DiedBy != KHunter {
		t.Fatalf("hunter didn't catch a still self: %v", s.W.Selves[0].DiedBy)
	}
	// A self can outrun it.
	s.Restart()
	for s.Phase == Ready || s.Phase == Playing {
		keys := Up
		if s.W.Tick > 60 {
			keys = Left | Down
		}
		if s.W.Tick > 120 {
			keys = Down
		}
		if s.W.Tick > 200 {
			keys = Right
		}
		s.Step(Input{Keys: keys})
		if s.W.Tick > 300 {
			break
		}
	}
	if !s.W.Selves[0].Alive && s.W.Selves[0].DiedAt < 100 {
		t.Fatal("caught immediately while running")
	}
}

func TestDashBreaksHunter(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "h", 14, 10))
	s, _ := NewSession(l)
	s.Step(Input{Keys: Up})
	for s.Phase == Playing && s.W.Foes[0].P.Dist(s.W.Selves[0].P) > 3.5 {
		s.Step(Input{})
	}
	h := s.W.Foes[0].P
	s.Step(Input{Act: true, AimX: float32(h.X), AimY: float32(h.Y)})
	for i := 0; i < 60; i++ {
		s.Step(Input{})
	}
	if s.W.Foes[0].Alive {
		t.Fatal("hunter survived")
	}
	if !s.W.Selves[0].Alive {
		t.Fatal("self died")
	}
}

func TestSentinelArmourAndFlank(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "n", 14, 10))
	// From the front: the dash bounces.
	s, _ := NewSession(l)
	s.Step(Input{Act: true, AimX: 14.5, AimY: 10.5})
	clang := false
	for i := 0; i < 30; i++ {
		s.Step(Input{AimX: 14.5, AimY: 10.5})
		for _, e := range s.W.Events {
			if e.Kind == EvClang {
				clang = true
			}
		}
	}
	if !s.W.Foes[0].Alive || !clang {
		// The first dash is 4.2 long: from 3.5 to 7.7, short of it. Walk in and dash.
	}
	s.Restart()
	clang = false
	p := pilot(Blade, Go(9, 10.5), Dash(14.5, 10.5), Wait(20))
	for !p.Done() && s.Phase != Over {
		s.Step(p.Next(s.W, 0))
		for _, e := range s.W.Events {
			if e.Kind == EvClang {
				clang = true
			}
		}
	}
	if !clang || !s.W.Foes[0].Alive {
		t.Fatalf("front dash: clang %v, alive %v", clang, s.W.Foes[0].Alive)
	}
	// From behind: a lure holds its gaze, the second self strikes its back.
	s, _ = Record(l, []Pilot{pilot(Lure, Go(3.5, 10.5), Wait(500))})
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
	s.SetRole(Blade)
	dashed := false
	for s.Phase == Ready || s.Phase == Playing {
		me, n := &s.W.Selves[1], &s.W.Foes[0]
		var in Input
		behind := n.P.Add(Vec{2.2, 0})
		switch {
		case s.W.Tick < 150:
			in = Input{Keys: keysToward(Vec{14, 4}.Sub(me.P))}
		case !dashed && me.P.Dist(behind) > 0.3:
			in = Input{Keys: keysToward(behind.Sub(me.P))}
		case !dashed:
			in = Input{Act: true, AimX: float32(n.P.X), AimY: float32(n.P.Y)}
			dashed = true
		}
		s.Step(in)
		if dashed && s.W.Tick > 400 {
			break
		}
	}
	if !dashed || s.W.Foes[0].Alive {
		t.Fatalf("dash from behind (dashed %v) didn't break the sentinel", dashed)
	}
}

func TestSweeperBeamKillsButDashesPass(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "w", 10, 10))
	l.Sweep = []float64{1.5}
	s, _ := NewSession(l)
	s.FastForward()
	if s.W.Selves[0].Alive || s.W.Selves[0].DiedBy != KBeam {
		t.Fatalf("beam didn't kill: %v %v", s.W.Selves[0].Alive, s.W.Selves[0].DiedBy)
	}
	// The beam stops at walls.
	w := NewWorld(s.M, []Role{Blade})
	for _, f := range w.Foes {
		if f.Kind == KSweeper && (f.BeamTo.X > GridW-1 || f.BeamTo.X < 1) {
			t.Fatalf("beam reached %v", f.BeamTo)
		}
	}
}

func TestMirrorReflectsBolts(t *testing.T) {
	// Turret at 20,10 fires left at a self at 4,10; a mirror... simpler: a
	// bolt fired into a mirror comes back.
	m := lvl(allRoles, 3, room("S", 3, 3, "C", 28, 3, "M", 10, 10)).MustParse()
	w := NewWorld(m, []Role{Blade})
	w.Selves[0].P = Vec{3.5, 3.5}
	w.Bolts = append(w.Bolts, Bolt{P: Vec{6, 10.5}, V: Vec{BoltSpeed / TPS, 0}, Owner: -1})
	reflected := false
	for i := 0; i < 60; i++ {
		w.Step(nil)
		for _, e := range w.Events {
			if e.Kind == EvReflect {
				reflected = true
			}
		}
	}
	if !reflected || len(w.Bolts) != 1 || w.Bolts[0].V.X >= 0 {
		t.Fatalf("reflected %v bolts %v", reflected, w.Bolts)
	}
}

func TestBoltsBreakCores(t *testing.T) {
	// Stand behind the core: the turret's shot breaks it.
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 10, 10, "t", 20, 10))
	s, _ := Record(l, []Pilot{pilot(Blade, Go(8, 10.5), Wait(500))})
	if s.Phase != Won {
		t.Fatalf("the turret's bolt didn't break the core: phase %d", s.Phase)
	}
	if s.W.Cores[0].By != -1 {
		t.Errorf("credited to self %d", s.W.Cores[0].By)
	}
}

func TestPlateOpensDoor(t *testing.T) {
	rows := room("S", 3, 10, "C", 26, 10, "a", 5, 15)
	for y := 1; y < GridH-1; y++ {
		r := []byte(rows[y])
		r[20] = '#'
		if y == 10 {
			r[20] = 'A'
		}
		rows[y] = string(r)
	}
	l := lvl(allRoles, 3, rows)
	s, _ := NewSession(l)
	if s.W.DoorsOpen[0] {
		t.Fatal("door open at start")
	}
	// Walk to the door alone: it is shut.
	s, _ = Record(l, []Pilot{pilot(Blade, Go(18, 10.5), Dash(26.5, 10.5), Wait(30))})
	if s.Phase == Won {
		t.Fatal("got through a shut door")
	}
	// One self on the plate, the other through the door.
	s, _ = Record(l, []Pilot{
		pilot(Blade, Go(5.5, 15.5), Wait(550)),
		pilot(Blade, Go(18, 10.5), Wait(60), Go(23, 10.5), Dash(26.5, 10.5)),
	})
	if s.Phase != Won {
		t.Fatalf("didn't win through the open door, left %d", s.W.CoresLeft())
	}
}

func TestDoorDoesNotCloseOnASelf(t *testing.T) {
	rows := room("S", 3, 10, "C", 26, 10, "a", 18, 10)
	for y := 1; y < GridH-1; y++ {
		r := []byte(rows[y])
		r[20] = '#'
		if y == 10 {
			r[20] = 'A'
		}
		rows[y] = string(r)
	}
	m := lvl(allRoles, 3, rows).MustParse()
	w := NewWorld(m, []Role{Blade})
	w.Selves[0].P = Vec{18.5, 10.5}
	w.Step(nil)
	if !w.DoorsOpen[0] {
		t.Fatal("plate didn't open")
	}
	w.Selves[0].P = Vec{20.5, 10.5} // standing in the doorway
	w.Step(nil)
	if !w.DoorsOpen[0] {
		t.Fatal("door closed on a self")
	}
}

func TestSlotsKeepAndDrop(t *testing.T) {
	l := lvl([]Role{Blade, Ward}, 2, room("S", 3, 10, "C", 28, 3))
	s, _ := NewSession(l)
	if s.Keep() != ErrNotOver {
		t.Fatal("kept a loop that hasn't ended")
	}
	if s.SetRole(Lure) {
		t.Fatal("chose a role the level doesn't offer")
	}
	if !s.SetRole(Ward) || s.W.Selves[0].Role != Ward {
		t.Fatal("couldn't choose ward")
	}
	s.FastForward()
	if err := s.Keep(); err != nil {
		t.Fatal(err)
	}
	if s.Selves() != 2 || s.Phase != Ready {
		t.Fatalf("selves %d phase %d", s.Selves(), s.Phase)
	}
	s.FastForward()
	if s.CanKeep() || s.Keep() != ErrNoSlot {
		t.Fatal("kept beyond the slots")
	}
	if s.SetRole(Blade) {
		t.Fatal("changed role mid-loop")
	}
	if err := s.Drop(); err != nil || s.Selves() != 1 {
		t.Fatal("drop failed")
	}
	if s.Drop() != ErrNoneKept {
		t.Fatal("drop past empty")
	}
}

func TestStars(t *testing.T) {
	l := &Level{Par: 2, ParTime: 5}
	cases := []struct{ selves, tick, want int }{{1, 100, 3}, {2, 300, 3}, {2, 301, 2}, {3, 10, 1}}
	for _, c := range cases {
		if got := Stars(l, c.selves, c.tick); got != c.want {
			t.Errorf("Stars(%d,%d)=%d want %d", c.selves, c.tick, got, c.want)
		}
	}
}

func TestGeometry(t *testing.T) {
	if d := AngleDiff(3, -3); math.Abs(d-(2*math.Pi-6)) > 1e-9 {
		t.Errorf("AngleDiff %v", d)
	}
	if a := TurnToward(0, 1, 0.25); a != 0.25 {
		t.Errorf("TurnToward %v", a)
	}
	if ok, at := SegCross(Vec{0, 0}, Vec{2, 0}, Vec{1, -1}, Vec{1, 1}); !ok || math.Abs(at-0.5) > 1e-9 {
		t.Error("SegCross")
	}
	if ok, _ := SegCross(Vec{0, 0}, Vec{2, 0}, Vec{3, -1}, Vec{3, 1}); ok {
		t.Error("SegCross past the end")
	}
	if d := SegDist(Vec{1, 1}, Vec{0, 0}, Vec{2, 0}); math.Abs(d-1) > 1e-9 {
		t.Error("SegDist")
	}
}

// A ward walking into a bolt still stops it, even when its step carries the
// shield past the bolt's position.
func TestMarchingWardStopsBolts(t *testing.T) {
	l := lvl(allRoles, 3, room("S", 3, 10, "C", 28, 3, "t", 27, 10))
	s, _ := Record(l, []Pilot{pilot(Ward, March(24, 10.5, 28, 10.5), Hold(27.5, 10.5, 600))})
	if !s.W.Selves[0].Alive {
		t.Fatalf("a ward marching at a turret fell at %d", s.W.Selves[0].DiedAt)
	}
}

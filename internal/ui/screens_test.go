package ui

import (
	"testing"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/store"
)

func key(n string) *input { return &input{focused: true, pressed: []string{n}} }

func TestTitleStartsTheFirstLevelThenContinues(t *testing.T) {
	a := testApp(t)
	if _, ok := a.scr.(*title); !ok {
		t.Fatalf("the game opens on %T, not the title", a.scr)
	}
	a.handle(&input{focused: true, confirm: true})
	p, ok := a.scr.(*play)
	if !ok || p.idx != 0 || !p.intro {
		t.Fatalf("Start opened %T (intro card up: %v)", a.scr, ok && p.intro)
	}
	// Clear the first two levels: Continue goes to the third.
	a.st.Levels[levels.All[0].ID] = store.Best{Stars: 3, Selves: 1, Tick: 100}
	a.st.Levels[levels.All[1].ID] = store.Best{Stars: 1, Selves: 2, Tick: 500}
	a.st.Last = levels.All[1].ID
	a.toTitle()
	if got := a.scr.(*title).m.items[0].label; got != "Continue" {
		t.Fatalf("first item %q", got)
	}
	a.handle(&input{focused: true, confirm: true})
	if p := a.scr.(*play); p.idx != 2 {
		t.Fatalf("Continue opened level %d", p.idx)
	}
}

func TestMenusSkipWhatCantBeChosenAndWrap(t *testing.T) {
	a := testApp(t)
	m := menu{items: []item{{label: "a"}, {label: "b", off: true}, {label: "c"}}}
	m.update(&input{focused: true, down: true}, a)
	if m.cur != 2 {
		t.Fatalf("down went to %d", m.cur)
	}
	m.update(&input{focused: true, down: true}, a)
	if m.cur != 0 {
		t.Fatalf("down from the last went to %d", m.cur)
	}
	m.update(&input{focused: true, up: true}, a)
	if m.cur != 2 {
		t.Fatalf("up from the first went to %d", m.cur)
	}
}

func TestSectorsOpenWithStars(t *testing.T) {
	ward := levels.Sectors[1]
	if levelOpen(ward.Need-1, ward.First) {
		t.Fatal("a sector opened short of its stars")
	}
	if !levelOpen(ward.Need, ward.First) || !levelOpen(0, 0) {
		t.Fatal("a sector stayed shut with enough stars")
	}
	// A locked level can't be started from the list.
	a := testApp(t)
	a.toSelect()
	s := a.scr.(*lvls)
	s.col, s.row = 1, 0
	a.handle(&input{focused: true, confirm: true})
	if _, ok := a.scr.(*lvls); !ok {
		t.Fatalf("a locked level opened: %T", a.scr)
	}
	s.col, s.row = 0, 2
	a.handle(&input{focused: true, confirm: true})
	if p, ok := a.scr.(*play); !ok || p.idx != 2 {
		t.Fatalf("an open level didn't start: %T", a.scr)
	}
}

func TestIntroCardWaitsThenEscapePauses(t *testing.T) {
	a := testApp(t)
	a.startLevel(0)
	p := a.scr.(*play)
	in := idle()
	in.held[actUp] = true
	a.handle(in)
	if p.s.Phase != 0 || !p.intro {
		t.Fatal("moving under the intro card started the loop")
	}
	a.handle(&input{focused: true, confirm: true})
	if p.intro {
		t.Fatal("Enter didn't close the card")
	}
	a.handle(&input{focused: true, back: true})
	ps, ok := a.scr.(*pause)
	if !ok {
		t.Fatalf("Escape gave %T", a.scr)
	}
	a.handle(&input{focused: true, back: true})
	if a.scr != p {
		t.Fatal("Escape didn't resume")
	}
	_ = ps
}

func TestLeavingTheWindowPausesTheLoop(t *testing.T) {
	a := testApp(t)
	startNoIntro(a, 0)
	in := idle()
	in.held[actRight] = true
	a.handle(in)
	a.handle(&input{focused: false})
	if _, ok := a.scr.(*pause); !ok {
		t.Fatalf("losing focus mid-loop gave %T", a.scr)
	}
}

func TestRestartFromPauseForgetsKeptSelves(t *testing.T) {
	a := testApp(t)
	startNoIntro(a, 1)
	p := a.scr.(*play)
	p.keepWith(levels.Solutions[p.l.ID][0])
	a.handle(&input{focused: true, back: true})
	ps := a.scr.(*pause)
	for ps.m.items[ps.m.cur].label != "Restart the level" {
		ps.m.move(1, a)
	}
	a.handle(&input{focused: true, confirm: true})
	q, ok := a.scr.(*play)
	if !ok || len(q.s.Kept) != 0 || q.intro {
		t.Fatalf("restart gave %T", a.scr)
	}
}

func TestRebindSavesAndResets(t *testing.T) {
	a := testApp(t)
	c := newControls(a, newTitle(a))
	a.scr = c
	c.row, c.slot = int(actRetake), 0
	a.handle(&input{focused: true, confirm: true})
	if !c.waiting {
		t.Fatal("Enter didn't start listening")
	}
	// A reserved key is refused and listening goes on.
	a.handle(key("P"))
	if !c.waiting || a.binds[actRetake][0] != "R" {
		t.Fatal("a reserved key was taken")
	}
	a.handle(key("Q"))
	if c.waiting || a.binds[actRetake][0] != "Q" {
		t.Fatalf("Q wasn't bound: %v", a.binds[actRetake])
	}
	if got := a.st.Controls["retake"]; len(got) == 0 || got[0] != "Q" {
		t.Fatalf("not saved: %v", got)
	}
	// A key taken from another action swaps with it, so none is left bare.
	c.row, c.slot = int(actDrop), 0
	a.handle(&input{focused: true, confirm: true})
	a.handle(key("Q"))
	if a.binds[actDrop][0] != "Q" || a.binds[actRetake][0] != "Backspace" {
		t.Fatalf("swap went wrong: drop %v retake %v", a.binds[actDrop], a.binds[actRetake])
	}
	// The only input of an action can't be cleared.
	c.row, c.slot = int(actRole1), 0
	a.handle(key("Delete"))
	if a.binds[actRole1][0] == "" {
		t.Fatal("cleared an action's only key")
	}
	c.row = c.rows() - 1
	a.handle(&input{focused: true, confirm: true})
	if a.binds != defaultBinds() {
		t.Fatal("reset didn't restore the defaults")
	}
}

func TestEscapeWhileListeningCancels(t *testing.T) {
	a := testApp(t)
	c := newControls(a, newTitle(a))
	a.scr = c
	c.row = int(actAct)
	a.handle(&input{focused: true, confirm: true})
	a.handle(key("Escape"))
	if c.waiting || a.binds != defaultBinds() || a.scr != c {
		t.Fatal("Escape while listening did something other than cancel")
	}
}

func TestMuteAndVolume(t *testing.T) {
	a := testApp(t)
	a.handle(&input{focused: true, mute: true})
	if !a.st.Muted {
		t.Fatal("M didn't mute")
	}
	s := newSettings(a, a.scr)
	a.scr = s
	v := a.st.Volume
	a.handle(&input{focused: true, right: true})
	if v < 1 && a.st.Volume <= v {
		t.Fatalf("→ on volume: %v to %v", v, a.st.Volume)
	}
	for i := 0; i < 20; i++ {
		a.handle(&input{focused: true, left: true})
	}
	if a.st.Volume != 0 {
		t.Fatalf("volume went to %v", a.st.Volume)
	}
}

func TestCoachSpeaksWhenStuckAndCanBeQuiet(t *testing.T) {
	a := testApp(t)
	startNoIntro(a, 0)
	p := a.scr.(*play)
	for i := 0; i < 5*60; i++ {
		a.handle(idle())
	}
	if p.coach() == "" {
		t.Fatal("no hint after five idle seconds")
	}
	a.st.NoCoach = true
	if p.coach() != "" {
		t.Fatal("the coach spoke while turned off")
	}
}

func TestEveryStageSetsUp(t *testing.T) {
	for _, n := range Stages {
		a := stageApp(1440, 900)
		if err := a.setup(n); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
}

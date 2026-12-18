package ui

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/render"
	"github.com/vanvonvan/recur/internal/sim"
)

// Version is the game's version, shown on the title.
var Version = "dev"

// ---------------------------------------------------------------- title

// title is the first screen: the game's name over a loop that plays itself.
type title struct {
	a    *App
	m    menu
	demo *play
	t    float64
	logo *ebiten.Image
}

// demoLevel is the level the title plays behind itself.
const demoLevel = "4-4"

func newTitle(a *App) *title {
	s := &title{a: a}
	cont := s.continueAt()
	label, note := "Start", "Begin with the first level"
	if cont > 0 || a.st.Levels[levels.All[0].ID].Stars > 0 {
		l := levels.All[cont]
		label, note = "Continue", fmt.Sprintf("Level %s · %s", l.ID, l.Name)
	}
	s.m.items = []item{
		{label: label, note: note, do: func() { a.startLevel(cont) }},
		{label: "Levels", note: fmt.Sprintf("%d of %d stars", a.st.Stars(), 3*len(levels.All)), do: func() { a.scr = newLevels(a, a.scr) }},
		{label: "How to play", do: func() { a.scr = newHelp(a, a.scr) }},
		{label: "Settings", do: func() { a.scr = newSettings(a, a.scr) }},
		{label: "Quit", do: func() { a.quit = true }},
	}
	s.startDemo()
	return s
}

// continueAt is the level to go on with: the last one played if it isn't
// cleared, else the first open level that isn't.
func (s *title) continueAt() int {
	st := s.a.st
	for i, l := range levels.All {
		if l.ID == st.Last && st.Levels[l.ID].Stars == 0 {
			return i
		}
	}
	for i, l := range levels.All {
		if st.Levels[l.ID].Stars == 0 && levelOpen(st.Stars(), i) {
			return i
		}
	}
	for i, l := range levels.All {
		if l.ID == st.Last {
			return i
		}
	}
	return 0
}

// startDemo plays the demo level's solution with every self but the last
// already kept, so the title shows a crowd of past selves at work.
func (s *title) startDemo() {
	idx := 0
	for i, l := range levels.All {
		if l.ID == demoLevel {
			idx = i
		}
	}
	p := newPlay(s.a, idx)
	sol := levels.Solutions[demoLevel]
	for _, pl := range sol[:len(sol)-1] {
		p.keepWith(pl)
	}
	last := sol[len(sol)-1]
	p.s.SetRole(last.Role)
	p.s.Begin()
	p.demoPilot = &last
	p.msgT = 0
	s.demo = p
}

func (s *title) update(in *input) {
	s.t += dt
	p := s.demo
	// The loop behind the title rests while the window is in the background.
	if !in.focused {
		s.m.update(in, s.a)
		return
	}
	p.t += dt
	p.fx.step()
	if p.s.Phase == sim.Playing {
		p.tick(p.demoPilot.Next(p.s.W, p.s.Me()))
	} else if p.modeT += dt; p.modeT > 1.5 {
		s.startDemo()
	}
	if in.back {
		s.a.quit = true
		return
	}
	s.m.update(in, s.a)
}

func (s *title) draw(dst *ebiten.Image) {
	W, H := dst.Bounds().Dx(), dst.Bounds().Dy()
	lay := layoutFor(W, H)
	u := lay.u
	// The loop behind, filling the window, dimmed.
	m := 0.0
	s.a.r.Fit(W, H, -m, -m, float64(W)+2*m, float64(H)+2*m)
	sc := s.demo.scene()
	sc.Me = -1
	sc.Dim = 0.55
	s.a.r.Draw(dst, sc)
	// A shade on the left for the words.
	for i := 0; i < 40; i++ {
		f := float64(i) / 40
		fillRect(dst, rect{f * 760 * u, 0, 760 * u / 40, lay.h}, color0(0.7*(1-f)))
	}
	a := fade(s.t, 0.8)
	x := 110 * u
	y := lay.h*0.5 - 190*u
	// The name, lit: drawn once into its own image, then a blurred copy
	// of it glows behind.
	size := 96 * u
	lw, lh := int(textWidth("R E C U R", size, bold)+size), int(size*1.6)
	if s.logo == nil || s.logo.Bounds().Dx() != lw || s.logo.Bounds().Dy() != lh {
		if s.logo != nil {
			s.logo.Deallocate()
		}
		s.logo = ebiten.NewImage(lw, lh)
	}
	s.logo.Clear()
	pad := size * 0.4
	drawSpaced(s.logo, "RECUR", pad, size*1.05, size, bold, left, render.RGB{R: 1, G: 0.93, B: 0.8}.C(1))
	breath := 0.75 + 0.25*math.Sin(s.t*1.6)
	s.a.r.Glow(dst, s.logo, x-4*u-pad, y-size*1.05, render.Gold, breath)
	o := &ebiten.DrawImageOptions{}
	o.GeoM.Translate(x-4*u-pad, y-size*1.05)
	dst.DrawImage(s.logo, o)
	drawText(dst, "Ten seconds. Every self you keep lives them again.", x, y+58*u, 19*u, regular, left, cDim)
	_ = a
	s.m.draw(dst, x-22*u, y+110*u, 420*u, u)
	drawText(dst, "Enter to choose · Esc to quit · M mutes", x, lay.h-46*u, 13*u, regular, left, cFaint)
	drawText(dst, "v"+Version, lay.w-30*u, lay.h-46*u, 13*u, regular, right, cFaint)
	if s.a.saveErr != "" {
		drawText(dst, s.a.saveErr, lay.w/2, 40*u, 14*u, medium, center, render.Foe.C(1))
	}
}

// ---------------------------------------------------------------- levels

// levelOpen reports whether level i can be played with stars in hand.
func levelOpen(stars, i int) bool {
	for _, sec := range levels.Sectors {
		if i >= sec.First && i < sec.First+sec.Count {
			return stars >= sec.Need
		}
	}
	return false
}

// lvls is the level select: one column for each sector.
type lvls struct {
	a        *App
	back     screen
	col, row int
	rects    [][]rect
	t        float64
}

func newLevels(a *App, back screen) *lvls {
	s := &lvls{a: a, back: back}
	for c, sec := range levels.Sectors {
		for r := 0; r < sec.Count; r++ {
			if levels.All[sec.First+r].ID == a.st.Last {
				s.col, s.row = c, r
			}
		}
	}
	return s
}

func (s *lvls) cur() int { return levels.Sectors[s.col].First + s.row }

func (s *lvls) update(in *input) {
	s.t += dt
	if in.back {
		s.a.ears.ui("back")
		s.a.scr = s.back
		return
	}
	moved := false
	if in.left && s.col > 0 {
		s.col--
		moved = true
	}
	if in.right && s.col < len(levels.Sectors)-1 {
		s.col++
		moved = true
	}
	if in.up && s.row > 0 {
		s.row--
		moved = true
	}
	if in.down {
		s.row++
		moved = true
	}
	s.row = min(s.row, levels.Sectors[s.col].Count-1)
	if moved {
		s.a.ears.ui("move")
	}
	for c := range s.rects {
		for r, b := range s.rects[c] {
			if b.in(in.mx, in.my) {
				if in.moved && (s.col != c || s.row != r) {
					s.col, s.row = c, r
					s.a.ears.ui("move")
				}
				if in.click {
					s.col, s.row = c, r
					s.open()
					return
				}
			}
		}
	}
	if in.confirm || in.space {
		s.open()
	}
}

func (s *lvls) open() {
	i := s.cur()
	if !levelOpen(s.a.st.Stars(), i) {
		s.a.ears.ui("denied")
		return
	}
	s.a.ears.ui("select")
	s.a.startLevel(i)
}

func (s *lvls) draw(dst *ebiten.Image) {
	s.a.r.Backdrop(dst, float64(s.a.frames)/60)
	lay := layoutFor(dst.Bounds().Dx(), dst.Bounds().Dy())
	u := lay.u
	stars := s.a.st.Stars()
	heading(dst, "LEVELS", fmt.Sprintf("%d of %d stars · sectors open as stars add up", stars, 3*len(levels.All)), 60*u, 90*u, u, left)
	n := len(levels.Sectors)
	gap := 22 * u
	cw := math.Min(330*u, (lay.w-120*u-gap*float64(n-1))/float64(n))
	x0 := (lay.w - (cw*float64(n) + gap*float64(n-1))) / 2
	y0 := 170 * u
	s.rects = make([][]rect, n)
	for c, sec := range levels.Sectors {
		x := x0 + float64(c)*(cw+gap)
		open := stars >= sec.Need
		var hc colorT = cText
		if !open {
			hc = cFaint
		}
		drawSpaced(dst, fmt.Sprintf("%d  %s", c+1, upper(sec.Name)), x, y0, 15*u, bold, left, hc)
		note := sec.Note
		if !open {
			note = fmt.Sprintf("Opens at %d stars (%d more)", sec.Need, sec.Need-stars)
		}
		for k, ln := range wrap(note, 13*u, regular, cw) {
			drawText(dst, ln, x, y0+26*u+float64(k)*18*u, 13*u, regular, left, cDim)
		}
		y := y0 + 72*u
		for r := 0; r < sec.Count; r++ {
			i := sec.First + r
			l := levels.All[i]
			b := rect{x, y, cw, 74 * u}
			s.rects[c] = append(s.rects[c], b)
			sel := c == s.col && r == s.row
			fillRect(dst, b, color0(0.55))
			if sel {
				fillRect(dst, b, colorA(0x10, 0x1a, 0x2e, 0xf0))
				strokeRect(dst, b, 1.5*u, render.Gold.C(0.9))
			} else {
				strokeRect(dst, b, 1*u, cLine)
			}
			best := s.a.st.Levels[l.ID]
			var tc, dc colorT = cText, cDim
			if !open {
				tc, dc = cFaint, cFaint
			}
			drawText(dst, l.ID, b.x+16*u, b.y+28*u, 13*u, medium, left, dc)
			drawText(dst, l.Name, b.x+16*u, b.y+54*u, 19*u, semi, left, tc)
			for k := 0; k < 3; k++ {
				dx := b.x + b.w - 66*u + float64(k)*20*u
				if k < best.Stars {
					diamond(dst, dx, b.y+24*u, 7*u, render.CoreHot.C(1), true, 0)
				} else {
					diamond(dst, dx, b.y+24*u, 7*u, render.CoreCol.C(0.35), false, 1.2*u)
				}
			}
			if !open {
				drawText(dst, "locked", b.x+b.w-16*u, b.y+54*u, 12*u, medium, right, cFaint)
			} else if best.Stars > 0 {
				drawText(dst, fmt.Sprintf("%d %s · %s", best.Selves, plural(best.Selves, "self", "selves"), secs(best.Tick)), b.x+b.w-16*u, b.y+54*u, 12*u, regular, right, cDim)
			}
			y += 84 * u
		}
	}
	// What the chosen level is about.
	l := levels.All[s.cur()]
	by := lay.h - 150*u
	drawText(dst, fmt.Sprintf("%s · %s", l.ID, l.Name), x0, by, 17*u, semi, left, cText)
	drawText(dst, fmt.Sprintf("Up to %d %s · par %d · three stars by %s", l.Slots, plural(l.Slots, "self", "selves"), l.Par, fmt.Sprintf("%.1f s", l.ParTime)), x0, by+24*u, 13*u, regular, left, cDim)
	for k, ln := range wrap(l.Intro, 14*u, regular, math.Min(900*u, lay.w-2*x0)) {
		if k < 2 {
			drawText(dst, ln, x0, by+52*u+float64(k)*20*u, 14*u, regular, left, cDim)
		}
	}
	drawText(dst, "Arrows to choose · Enter to play · Esc to go back", lay.w-60*u, lay.h-36*u, 13*u, regular, right, cFaint)
}

// ---------------------------------------------------------------- help

var helpPages = []struct {
	title string
	paras [][2]string // a heading and its words
}{
	{"The loop", [][2]string{
		{"Ten seconds", "Every level is a loop of ten seconds. Break every core before it runs out."},
		{"Keep a self", "When a loop ends, you keep the self who lived it. In the next loop it does exactly what you did, while you play alongside it."},
		{"The past can change", "Your past selves repeat your keys, not their fate. If you open a door for one, or kill the turret that shot it, it lives. If you get in its way, it may fall."},
		{"Retake and drop", "Retake starts this loop again without keeping it. Drop forgets the last kept self. End the loop early to keep a self straight away."},
	}},
	{"Roles", [][2]string{
		{"Blade", "Dashes toward the cursor. A dash breaks cores, turrets and hunters, passes through bolts, and can't be hurt."},
		{"Ward", "Hold to raise a shield toward the cursor. It stops bolts and beams, for you and anyone behind you. You move at half speed."},
		{"Lure", "Drops a beacon. Hunters and turrets go for the beacon, and for a Lure, before anyone else."},
		{"Pulse", "Charges for half a second, then stuns every foe close by for two and a half seconds and clears their bolts."},
	}},
	{"Foes", [][2]string{
		{"Turret", "Turns to the nearest self it can see and aims a line at it before it fires. It leads you: change direction when the line locks."},
		{"Hunter", "Runs at anything it sees and kills on touch. A Blade's dash breaks it."},
		{"Sentinel", "Armoured in front: a dash from the front glances off. Get behind it, or make it turn away."},
		{"Beam, mirror, plate, door", "A beam sweeps round and burns what it touches; a ward stops it. Mirrors throw bolts back. A plate opens its door while someone stands on it."},
	}},
	{"A plan for winning", [][2]string{
		{"1. Look first", "Before you move, read the room: where the cores are, what each foe will do, and what a self can reach in ten seconds."},
		{"2. One job a self", "Give each self one job, like 'break the left core' or 'stand on the plate'. Do that job, then let the loop run out with E."},
		{"3. Fix the past", "When a kept self falls, its mark shows on the clock and where it fell. Use the next self to make that moment safe: kill the shooter, ward the line, lure the hunter."},
		{"4. Then trim", "Once you have won, play again with fewer selves or faster for more stars. The par on each level is the number to beat."},
	}},
}

type help struct {
	a    *App
	back screen
	page int
}

func newHelp(a *App, back screen) *help {
	a.st.SeenHelp = true
	return &help{a: a, back: back}
}

func (s *help) update(in *input) {
	if in.back {
		s.a.ears.ui("back")
		s.a.scr = s.back
		return
	}
	if (in.right || in.confirm || in.space || in.click) && s.page < len(helpPages)-1 {
		s.page++
		s.a.ears.ui("move")
	} else if in.confirm || in.space || in.click {
		s.a.ears.ui("back")
		s.a.scr = s.back
		return
	}
	if in.left && s.page > 0 {
		s.page--
		s.a.ears.ui("move")
	}
}

func (s *help) draw(dst *ebiten.Image) {
	s.a.r.Backdrop(dst, float64(s.a.frames)/60)
	lay := layoutFor(dst.Bounds().Dx(), dst.Bounds().Dy())
	u := lay.u
	pg := helpPages[s.page]
	w := math.Min(980*u, lay.w-120*u)
	x := (lay.w - w) / 2
	top := math.Max(90*u, lay.h/2-300*u)
	heading(dst, "HOW TO PLAY", fmt.Sprintf("%d of %d · %s", s.page+1, len(helpPages), pg.title), x, top, u, left)
	y := top + 100*u
	cw := (w - 40*u) / 2
	for k, p := range pg.paras {
		cx := x + float64(k%2)*(cw+40*u)
		cy := y + float64(k/2)*220*u
		fillRect(dst, rect{cx, cy, 3 * u, 30 * u}, render.Gold.C(0.8))
		drawText(dst, p[0], cx+18*u, cy+23*u, 22*u, semi, left, cText)
		for i, ln := range wrap(p[1], 17*u, regular, cw-18*u) {
			drawText(dst, ln, cx+18*u, cy+62*u+float64(i)*26*u, 17*u, regular, left, color.RGBA{0xa8, 0xb8, 0xd4, 0xff})
		}
	}
	// Page dots.
	for i := range helpPages {
		var c colorT = cFaint
		if i == s.page {
			c = render.Gold.C(1)
		}
		circle(dst, lay.w/2+(float64(i)-1.5)*22*u, lay.h-80*u, 4*u, c)
	}
	hint := "→ or Enter for the next page · Esc to go back"
	if s.page == len(helpPages)-1 {
		hint = "Enter or Esc to go back"
	}
	drawText(dst, hint, lay.w/2, lay.h-40*u, 13*u, regular, center, cFaint)
}

// ---------------------------------------------------------------- pause

type pause struct {
	a *App
	p *play
	m menu
}

func newPause(a *App, p *play) *pause {
	s := &pause{a: a, p: p}
	s.m.items = []item{
		{label: "Resume", do: func() { a.scr = p }},
		{label: "Retake this loop", note: "Play this self again; kept selves stay", do: func() { a.scr = p; p.retake() }},
		{label: "Restart the level", note: "Forget every kept self", do: func() { a.startLevel(p.idx); a.scr.(*play).intro = false }},
		{label: "How to play", gap: true, do: func() { a.scr = newHelp(a, s) }},
		{label: "Settings", do: func() { a.scr = newSettings(a, s) }},
		{label: "Levels", gap: true, do: func() { a.scr = newLevels(a, s) }},
		{label: "Title", do: func() { a.toTitle() }},
	}
	a.ears.ui("pause")
	return s
}

func (s *pause) update(in *input) {
	if in.back || in.pressedName("P") {
		s.a.ears.ui("back")
		s.a.scr = s.p
		return
	}
	s.m.update(in, s.a)
}

func (s *pause) draw(dst *ebiten.Image) {
	s.p.draw(dst)
	lay := layoutFor(dst.Bounds().Dx(), dst.Bounds().Dy())
	u := lay.u
	fillRect(dst, rect{0, 0, lay.w, lay.h}, color0(0.6))
	w, h := 460*u, 116*u+s.m.height(u)+20*u
	r := rect{(lay.w - w) / 2, (lay.h - h) / 2, w, h}
	panel(dst, r, u)
	drawSpaced(dst, "PAUSED", r.x+34*u, r.y+58*u, 26*u, bold, left, cText)
	drawText(dst, fmt.Sprintf("%s · %s", s.p.l.ID, s.p.l.Name), r.x+34*u, r.y+88*u, 14*u, regular, left, cDim)
	s.m.draw(dst, r.x+12*u, r.y+116*u, w-24*u, u)
}

// ---------------------------------------------------------------- settings

type settings struct {
	a    *App
	back screen
	m    menu
}

func newSettings(a *App, back screen) *settings {
	s := &settings{a: a, back: back}
	st := a.st
	flip := func(b *bool) func(int) {
		return func(int) { *b = !*b; a.applySound(); a.save() }
	}
	s.m.items = []item{
		{label: "Volume", value: func() string { return fmt.Sprintf("%d%%", int(math.Round(st.Volume*100))) },
			step: func(d int) {
				st.Volume = math.Max(0, math.Min(1, math.Round(st.Volume*10+float64(d))/10))
				a.applySound()
				a.save()
			}},
		{label: "Sound", value: func() string { return onOff(!st.Muted) }, step: flip(&st.Muted), note: "M turns it on and off anywhere"},
		{label: "Music", value: func() string { return onOff(!st.NoMusic) }, step: flip(&st.NoMusic), note: "The loop's beat, a layer for each self"},
		{label: "Calm effects", value: func() string { return onOff(st.Calm) }, step: func(int) {
			st.Calm = !st.Calm
			a.save()
		}, note: "Softer flashes and less shaking"},
		{label: "Coach", value: func() string { return onOff(!st.NoCoach) }, step: flip(&st.NoCoach), note: "Hints at the bottom while you learn"},
		{label: "Full screen", value: func() string { return onOff(a.full) }, step: func(int) { a.toggleFull() }, note: "F11, or Ctrl Cmd F, anywhere"},
		{label: "Controls", gap: true, note: "Change any key or mouse button", do: func() { a.scr = newControls(a, s) }},
		{label: "Back", gap: true, do: func() { a.scr = back }},
	}
	return s
}

func (s *settings) update(in *input) {
	if in.back {
		s.a.ears.ui("back")
		s.a.scr = s.back
		return
	}
	s.m.update(in, s.a)
}

func (s *settings) draw(dst *ebiten.Image) {
	s.a.r.Backdrop(dst, float64(s.a.frames)/60)
	lay := layoutFor(dst.Bounds().Dx(), dst.Bounds().Dy())
	u := lay.u
	w := 620 * u
	x := (lay.w - w) / 2
	heading(dst, "SETTINGS", "← and → change a setting · Esc to go back", x, 100*u, u, left)
	s.m.draw(dst, x, 170*u, w, u)
}

// ---------------------------------------------------------------- controls

type controls struct {
	a       *App
	back    screen
	row     int
	slot    int
	waiting bool
	rects   [][2]rect
	reset   rect
	note    string
}

func newControls(a *App, back screen) *controls { return &controls{a: a, back: back} }

func (s *controls) rows() int { return int(numActions) + 1 } // the last row is "reset"

func (s *controls) update(in *input) {
	if s.waiting {
		for _, n := range in.pressed {
			if n == "Escape" {
				s.waiting, s.note = false, ""
				s.a.ears.ui("back")
				return
			}
			if !validBind(n) {
				s.note = bindLabel(n) + " is kept for the game itself (Esc, Enter, M, P, F11). Try another."
				s.a.ears.ui("denied")
				continue
			}
			s.a.binds.set(action(s.row), s.slot, n)
			s.waiting, s.note = false, ""
			s.save()
			s.a.ears.ui("select")
			return
		}
		return
	}
	if in.back {
		s.a.ears.ui("back")
		s.a.scr = s.back
		return
	}
	if in.up && s.row > 0 {
		s.row--
	}
	if in.down && s.row < s.rows()-1 {
		s.row++
	}
	if in.left {
		s.slot = 0
	}
	if in.right {
		s.slot = 1
	}
	if in.pressedName("Delete") && s.row < int(numActions) {
		if !s.a.binds.clear(action(s.row), s.slot) {
			s.note = "Every action needs at least one key."
		} else {
			s.save()
		}
	}
	for r, pair := range s.rects {
		for k, b := range pair {
			if b.in(in.mx, in.my) {
				if in.moved {
					s.row, s.slot = r, k
				}
				if in.click {
					s.row, s.slot = r, k
					s.listen()
					return
				}
			}
		}
	}
	if s.reset.in(in.mx, in.my) {
		if in.moved {
			s.row = s.rows() - 1
		}
		if in.click {
			s.resetAll()
			return
		}
	}
	if in.confirm || in.space {
		if s.row == s.rows()-1 {
			s.resetAll()
		} else {
			s.listen()
		}
	}
}

func (s *controls) listen() {
	s.waiting = true
	s.note = ""
	s.a.ears.ui("select")
	// The click that chose the slot must not become its key.
	s.a.swallowClick = true
}

func (s *controls) resetAll() {
	s.a.binds = defaultBinds()
	s.save()
	s.note = "Every control is back to how it started."
	s.a.ears.ui("select")
}

func (s *controls) save() {
	s.a.st.Controls = s.a.binds.save()
	s.a.save()
}

func (s *controls) draw(dst *ebiten.Image) {
	s.a.r.Backdrop(dst, float64(s.a.frames)/60)
	lay := layoutFor(dst.Bounds().Dx(), dst.Bounds().Dy())
	u := lay.u
	w := math.Min(860*u, lay.w-80*u)
	x := (lay.w - w) / 2
	heading(dst, "CONTROLS", "Enter or click a box, then press the new key or mouse button · Delete clears it · Esc to go back", x, 80*u, u, left)
	y := 150 * u
	rh := 44 * u
	sw := 190 * u
	s.rects = s.rects[:0]
	for a := action(0); a < numActions; a++ {
		r := int(a)
		if a == actAct || a == actRole1 || a == actRetake {
			y += 10 * u
		}
		drawText(dst, actionLabels[a], x, y+27*u, 16*u, medium, left, cText)
		var pair [2]rect
		for k := 0; k < 2; k++ {
			b := rect{x + w - 2*sw - 14*u + float64(k)*(sw+14*u), y + 4*u, sw, rh - 8*u}
			pair[k] = b
			sel := s.row == r && s.slot == k
			fillRect(dst, b, colorA(0x0c, 0x14, 0x24, 0xff))
			label := bindLabel(s.a.binds[a][k])
			var lc colorT = cText
			if s.a.binds[a][k] == "" {
				lc = cFaint
			}
			if sel && s.waiting {
				label = "press a key…"
				lc = render.Gold.C(1)
				strokeRect(dst, b, 2*u, render.Gold.C(0.5+0.5*math.Sin(float64(s.a.frames)*0.2)))
			} else if sel {
				strokeRect(dst, b, 1.5*u, render.Gold.C(0.9))
			} else {
				strokeRect(dst, b, 1*u, cLine)
			}
			drawText(dst, label, b.x+b.w/2, b.y+23*u, 15*u, medium, center, lc)
		}
		s.rects = append(s.rects, pair)
		y += rh
	}
	y += 18 * u
	s.reset = rect{x, y, 260 * u, 42 * u}
	sel := s.row == s.rows()-1
	fillRect(dst, s.reset, colorA(0x0c, 0x14, 0x24, 0xff))
	if sel {
		strokeRect(dst, s.reset, 1.5*u, render.Gold.C(0.9))
	} else {
		strokeRect(dst, s.reset, 1*u, cLine)
	}
	drawText(dst, "Reset to defaults", s.reset.x+s.reset.w/2, s.reset.y+27*u, 15*u, semi, center, cText)
	if s.note != "" {
		drawText(dst, s.note, x+w, y+27*u, 14*u, medium, right, render.Gold.C(1))
	}
}

// ---------------------------------------------------------------- helpers

func color0(a float64) colorT { return colorA(0, 0, 0, uint8(a*255)) }

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func upper(s string) string {
	out := []rune(s)
	for i, r := range out {
		if r >= 'a' && r <= 'z' {
			out[i] = r - 32
		}
	}
	return string(out)
}

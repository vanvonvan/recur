package ui

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/render"
	"github.com/vanvonvan/recur/internal/sim"
)

type rect struct{ x, y, w, h float64 }

func (r rect) in(x, y float64) bool { return x >= r.x && y >= r.y && x < r.x+r.w && y < r.y+r.h }

// layout is where each part of the play screen goes.
type layout struct {
	u      float64 // one design pixel (the design is 1440 by 900)
	w, h   float64
	top    rect
	arena  rect
	bottom rect
}

func layoutFor(w, h int) layout {
	W, H := float64(w), float64(h)
	u := math.Min(W/1440, H/900)
	// Below this, small print stops being readable: keep it, and let the
	// arena give up the room.
	u = math.Max(u, math.Min(0.82, math.Min(W/1100, H/640)))
	l := layout{u: u, w: W, h: H}
	l.top = rect{0, 0, W, 78 * u}
	l.bottom = rect{0, H - 118*u, W, 118 * u}
	m := 18 * u
	l.arena = rect{m, l.top.h + 4*u, W - 2*m, l.bottom.y - l.top.h - 8*u}
	return l
}

// UI colours.
var (
	cText  = color.RGBA{0xe6, 0xee, 0xfc, 0xff}
	cDim   = color.RGBA{0x7f, 0x93, 0xb5, 0xff}
	cFaint = color.RGBA{0x3c, 0x4c, 0x6a, 0xff}
	cPanel = color.RGBA{0x07, 0x0c, 0x16, 0xe8}
	cLine  = color.RGBA{0x2a, 0x3c, 0x5c, 0xff}
)

func fillRect(dst *ebiten.Image, r rect, c color.Color) {
	vector.FillRect(dst, float32(r.x), float32(r.y), float32(r.w), float32(r.h), c, false)
}

func strokeRect(dst *ebiten.Image, r rect, w float64, c color.Color) {
	vector.StrokeRect(dst, float32(r.x), float32(r.y), float32(r.w), float32(r.h), float32(w), c, false)
}

func line(dst *ebiten.Image, x0, y0, x1, y1, w float64, c color.Color) {
	vector.StrokeLine(dst, float32(x0), float32(y0), float32(x1), float32(y1), float32(w), c, true)
}

func circle(dst *ebiten.Image, x, y, r float64, c color.Color) {
	vector.FillCircle(dst, float32(x), float32(y), float32(r), c, true)
}

func ring(dst *ebiten.Image, x, y, r, w float64, c color.Color) {
	vector.StrokeCircle(dst, float32(x), float32(y), float32(r), float32(w), c, true)
}

func diamond(dst *ebiten.Image, x, y, r float64, c color.Color, filled bool, w float64) {
	var p vector.Path
	p.MoveTo(float32(x), float32(y-r))
	p.LineTo(float32(x+r*0.8), float32(y))
	p.LineTo(float32(x), float32(y+r))
	p.LineTo(float32(x-r*0.8), float32(y))
	p.Close()
	if filled {
		vector.FillPath(dst, &p, nil, &vector.DrawPathOptions{AntiAlias: true, ColorScale: scaleOf(c)})
	} else {
		vector.StrokePath(dst, &p, &vector.StrokeOptions{Width: float32(w), LineJoin: vector.LineJoinMiter}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: scaleOf(c)})
	}
}

func scaleOf(c color.Color) ebiten.ColorScale {
	var s ebiten.ColorScale
	s.ScaleWithColor(c)
	return s
}

func rgb(c render.RGB, a float64) color.Color { return c.C(a) }

func secs(tick int) string { return fmt.Sprintf("%.1f s", float64(tick)/sim.TPS) }

// drawLabels writes who is who above the selves.
func (p *play) drawLabels(dst *ebiten.Image, sc *render.Scene, lay layout) {
	r := p.a.r
	u := lay.u
	for i := range sc.W.Selves {
		me := &sc.W.Selves[i]
		x, y := r.ToScreen(me.P.Add(sc.Shake))
		y -= r.Scale * 0.95
		col := render.SelfColour(i, sc.Me)
		label := fmt.Sprint(i + 1)
		f := semi
		if i == sc.Me {
			label = "YOU"
		}
		if !me.Alive {
			col = render.RGB{R: col.R * 0.6, G: col.G * 0.6, B: col.B * 0.6}
		}
		drawText(dst, label, x+1, y+1, 13*u, f, center, color.RGBA{0, 0, 0, 200})
		drawText(dst, label, x, y, 13*u, f, center, rgb(col, 1))
	}
	// Foes say what they are doing, in plain words, where the player looks.
	if !sc.Ready && p.mode != mWin {
		done := make([]bool, len(sc.W.Foes))
		for i := range sc.W.Foes {
			o := &sc.W.Foes[i]
			t := foeCaption(sc.W, o, sc.Me)
			if t == "" || done[i] || p.nearBigPop(o.P) {
				continue
			}
			// Foes close together doing the same thing share one caption.
			at, n := o.P, 1
			for j := i + 1; j < len(sc.W.Foes); j++ {
				q := &sc.W.Foes[j]
				if !done[j] && q.P.Dist(o.P) < 2 && foeCaption(sc.W, q, sc.Me) == t {
					done[j] = true
					at = at.Add(q.P)
					n++
				}
			}
			if n > 1 {
				at = at.Mul(1 / float64(n))
				t = fmt.Sprintf("%d %s", n, t)
			}
			x, y := r.ToScreen(at.Add(sc.Shake))
			y -= r.Scale * 1.05
			col := render.Foe
			if o.Stun > 0 {
				col = render.RGB{R: 0.6, G: 0.75, B: 1}
			}
			drawText(dst, t, x+1, y+1, 11*u, semi, center, color.RGBA{0, 0, 0, 210})
			drawText(dst, t, x, y, 11*u, semi, center, rgb(col, 0.95))
		}
	}
	for _, q := range p.fx.pops {
		x, y := r.ToScreen(q.p)
		y -= r.Scale*1.6 + q.age*r.Scale*0.9
		a := math.Min(1, (1.6-q.age)*2)
		size, f := 13*u, medium
		if q.big {
			size, f = 19*u, bold
		}
		drawText(dst, q.text, x+1, y+1, size, f, center, color.RGBA{0, 0, 0, uint8(200 * a)})
		drawText(dst, q.text, x, y, size, f, center, rgb(q.col, a))
	}
	// Before a loop starts, name everything in the room, quietly.
	if sc.Ready {
		p.drawNames(dst, sc, u)
	}
	// Before a loop starts, say how each kept self went last time.
	if sc.Ready {
		for i, g := range sc.Ghosts {
			if g.DiedAt < 0 || g.DiedAt >= len(g.Path) {
				continue
			}
			x, y := r.ToScreen(g.Path[g.DiedAt])
			why := strings.ToLower(diedBy(g.DiedBy))
			t := fmt.Sprintf("%d %s at %s", i+1, why, secs(g.DiedAt))
			drawText(dst, t, x, y+r.Scale*0.95, 12*u, medium, center, rgb(render.GhostColour(i), 0.9))
		}
	}
}

// drawHUD draws the bars above and below the arena.
func (p *play) drawHUD(dst *ebiten.Image, lay layout) {
	u := lay.u
	s := p.s
	w := s.W
	switch p.mode {
	case mTake:
		w = p.take
	case mRewind:
		w = p.scene().W
	}
	// Top: the level on the left, the loop's clock in the middle, cores on the right.
	ty := lay.top.y + 46*u
	drawSpaced(dst, "LEVEL "+p.l.ID, 30*u, ty-20*u, 12*u, medium, left, cDim)
	drawText(dst, p.l.Name, 30*u, ty+8*u, 24*u, semi, left, cText)

	// The clock: ten seconds, with marks where selves fell.
	cw := math.Min(560*u, lay.w*0.4)
	cx := lay.w/2 - cw/2
	cy := ty
	line(dst, cx, cy, cx+cw, cy, 3*u, cFaint)
	for sec := 0; sec <= 10; sec++ {
		x := cx + cw*float64(sec)/10
		k := 5 * u
		if sec%5 == 0 {
			k = 9 * u
		}
		line(dst, x, cy-k, x, cy+k, 1.5*u, cLine)
	}
	f := float64(w.Tick) / sim.LoopTicks
	line(dst, cx, cy, cx+cw*f, cy, 3*u, rgb(render.Gold, 1))
	circle(dst, cx+cw*f, cy, 6*u, rgb(render.Gold, 1))
	for i, k := range s.Kept {
		if k.DiedAt >= 0 && p.mode != mTake {
			x := cx + cw*float64(k.DiedAt)/sim.LoopTicks
			c := rgb(render.GhostColour(i), 0.9)
			m := 5 * u
			line(dst, x-m, cy-14*u-m, x+m, cy-14*u+m, 2*u, c)
			line(dst, x-m, cy-14*u+m, x+m, cy-14*u-m, 2*u, c)
		}
	}
	remain := sim.LoopTicks - w.Tick
	rt := fmt.Sprintf("%.1f", float64(remain)/sim.TPS)
	drawText(dst, rt, cx+cw+16*u, cy+8*u, 22*u, semi, left, cText)
	drawText(dst, "s left", cx+cw+22*u+textWidth(rt, 22*u, semi), cy+8*u, 13*u, regular, left, cDim)
	drawSpaced(dst, "LOOP", cx-16*u, cy+5*u, 12*u, medium, right, cDim)

	// Cores.
	total, broken := len(w.Cores), 0
	for _, c := range w.Cores {
		if c.Broken {
			broken++
		}
	}
	rx := lay.w - 30*u
	drawText(dst, fmt.Sprintf("%d / %d", total-broken, total), rx, ty+8*u, 30*u, bold, right, cText)
	drawSpaced(dst, "CORES LEFT", rx, ty-20*u, 12*u, medium, right, cDim)
	dx := rx - textWidth(fmt.Sprintf("%d / %d", total-broken, total), 30*u, bold) - 22*u
	for i := total - 1; i >= 0; i-- {
		c := w.Cores[i]
		if c.Broken {
			diamond(dst, dx, ty-2*u, 9*u, rgb(render.CoreCol, 0.5), false, 1.5*u)
		} else {
			diamond(dst, dx, ty-2*u, 9*u, rgb(render.CoreHot, 1), true, 0)
		}
		dx -= 20 * u
	}

	if p.mode == mTake {
		return
	}
	// Bottom: the selves, the roles, the keys.
	by := lay.bottom.y
	drawSpaced(dst, "SELVES", 30*u, by+28*u, 12*u, medium, left, cDim)
	x := 40 * u
	for i := 0; i < p.l.Slots; i++ {
		y := by + 62*u
		switch {
		case i < len(s.Kept):
			c := render.GhostColour(i)
			circle(dst, x, y, 13*u, rgb(c, 1))
			drawText(dst, fmt.Sprint(i+1), x, y+5*u, 14*u, bold, center, color.RGBA{4, 8, 16, 255})
			drawText(dst, s.Kept[i].Role.String(), x, y+34*u, 11*u, medium, center, rgb(c, 0.9))
		case i == len(s.Kept):
			circle(dst, x, y, 13*u, rgb(render.Gold, 1))
			ring(dst, x, y, 18*u, 2*u, rgb(render.Gold, 0.8))
			drawText(dst, "YOU", x, y+34*u, 11*u, semi, center, rgb(render.Gold, 1))
		default:
			ring(dst, x, y, 12*u, 1.5*u, cFaint)
		}
		x += 50 * u
	}
	par := fmt.Sprintf("Par %d %s · %.1f s", p.l.Par, plural(p.l.Par, "self", "selves"), p.l.ParTime)
	drawText(dst, par, 30*u, by+112*u, 12*u, regular, left, cDim)

	if s.Phase == sim.Ready && p.mode == mPlay && len(p.l.Roles) > 1 {
		p.drawRoleCards(dst, lay)
	} else {
		p.drawKeys(dst, lay)
	}
	if p.msgT > 0 && p.msg != "" && p.mode == mPlay {
		a := math.Min(1, p.msgT*2)
		y := lay.arena.y + 30*u
		wdt := textWidth(p.msg, 17*u, medium) + 40*u
		fillRect(dst, rect{lay.w/2 - wdt/2, y - 24*u, wdt, 36 * u}, color.RGBA{4, 8, 16, uint8(200 * a)})
		drawText(dst, p.msg, lay.w/2, y, 17*u, medium, center, color.RGBA{0xe6, 0xee, 0xfc, uint8(255 * a)})
	} else if c := p.coach(); c != "" && p.mode == mPlay && !p.intro {
		y := lay.arena.y + 30*u
		wdt := textWidth(c, 16*u, medium) + 40*u
		fillRect(dst, rect{lay.w/2 - wdt/2, y - 23*u, wdt, 34 * u}, color.RGBA{4, 8, 16, 190})
		drawText(dst, c, lay.w/2, y, 16*u, medium, center, render.Gold.C(0.95))
	}
}

// coach is a hint for a player who seems stuck, or "" when all is well.
// It only speaks on the first sector's levels, and can be turned off.
func (p *play) coach() string {
	if p.a.st.NoCoach || p.s.Phase == sim.Over || p.s.Phase == sim.Won {
		return ""
	}
	b := p.a.binds
	early := p.idx < levels.Sectors[1].First
	s := p.s
	switch {
	case s.Phase == sim.Ready && p.idleT > 4:
		return fmt.Sprintf("The loop starts when you move (%s).", moveKeys(b))
	case !early:
		return ""
	case s.Phase == sim.Playing && !p.acted && p.noActT > 2.5 && s.W.Selves[s.Me()].Role == sim.Blade:
		return fmt.Sprintf("%s dashes toward the cursor and breaks what it passes through.", b.short(actAct))
	case s.Phase == sim.Playing && !s.W.Selves[s.Me()].Alive && len(s.Kept)+1 < p.l.Slots:
		return fmt.Sprintf("%s ends the loop now and keeps this self.", b.short(actEnd))
	case s.Phase == sim.Ready && len(s.Kept) > 0 && p.idleT > 1.5:
		return "Your past self will do the same again. Plan around it."
	}
	return ""
}

// drawIntro is the card each level opens with: what's new here, in plain words.
func (p *play) drawIntro(dst *ebiten.Image, lay layout) {
	u := lay.u
	fillRect(dst, rect{0, 0, lay.w, lay.h}, color.RGBA{0, 0, 0, 150})
	w := math.Min(720*u, lay.w-80*u)
	lines := wrap(p.l.Intro, 18*u, regular, w-80*u)
	h := 250*u + float64(len(lines))*27*u
	r := rect{(lay.w - w) / 2, (lay.h - h) / 2, w, h}
	panel(dst, r, u)
	x := r.x + 40*u
	sec := levels.Sectors[0]
	for _, s := range levels.Sectors {
		if p.idx >= s.First && p.idx < s.First+s.Count {
			sec = s
		}
	}
	drawSpaced(dst, fmt.Sprintf("LEVEL %s  ·  %s", p.l.ID, upper(sec.Name)), x, r.y+50*u, 13*u, medium, left, cDim)
	drawText(dst, p.l.Name, x, r.y+92*u, 34*u, semi, left, cText)
	y := r.y + 140*u
	for _, ln := range lines {
		drawText(dst, ln, x, y, 18*u, regular, left, color.RGBA{0xc8, 0xd4, 0xea, 0xff})
		y += 27 * u
	}
	y += 22 * u
	// Roles on offer.
	rx := x
	for _, ro := range p.l.Roles {
		t := ro.String()
		tw := textWidth(t, 14*u, semi) + 26*u
		strokeRect(dst, rect{rx, y - 20*u, tw, 30 * u}, 1*u, cLine)
		drawText(dst, t, rx+13*u, y, 14*u, semi, left, cText)
		rx += tw + 10*u
	}
	drawText(dst, fmt.Sprintf("Up to %d %s · par %d · %.1f s", p.l.Slots, plural(p.l.Slots, "self", "selves"), p.l.Par, p.l.ParTime), r.x+r.w-40*u, y, 14*u, regular, right, cDim)
	a := 0.6 + 0.4*math.Sin(p.t*3)
	drawText(dst, "Enter, Space or click to begin", r.x+r.w/2, r.y+r.h-30*u, 15*u, medium, center, render.Gold.C(a))
}

var roleBlurb = [sim.NumRoles]string{
	"Dash to break cores and foes",
	"Hold to raise a shield",
	"Drop a beacon foes chase",
	"Stun every foe nearby",
}

// roleCards are the role buttons shown before a loop starts.
func (p *play) roleCards(lay layout) []rect {
	u := lay.u
	n := float64(len(p.l.Roles))
	cw, gap := 200*u, 12*u
	x := lay.w/2 - (cw*n+gap*(n-1))/2
	out := make([]rect, len(p.l.Roles))
	for i := range p.l.Roles {
		out[i] = rect{x + float64(i)*(cw+gap), lay.bottom.y + 22*u, cw, 76 * u}
	}
	return out
}

func (p *play) roleAt(x, y float64) (sim.Role, bool) {
	if len(p.l.Roles) < 2 {
		return 0, false
	}
	lay := layoutFor(p.a.w, p.a.h)
	for i, r := range p.roleCards(lay) {
		if r.in(x, y) {
			return p.l.Roles[i], true
		}
	}
	return 0, false
}

func (p *play) drawRoleCards(dst *ebiten.Image, lay layout) {
	u := lay.u
	for i, r := range p.roleCards(lay) {
		role := p.l.Roles[i]
		on := role == p.s.Role
		fillRect(dst, r, color.RGBA{8, 14, 26, 255})
		if on {
			strokeRect(dst, r, 2*u, rgb(render.Gold, 1))
		} else {
			strokeRect(dst, r, 1*u, cLine)
		}
		key := p.a.binds.short(actRole1 + action(role))
		kc := cDim
		nc := color.Color(cText)
		if on {
			kc = color.RGBA{0xff, 0xd9, 0x8a, 0xff}
			nc = rgb(render.Gold, 1)
		}
		drawText(dst, key, r.x+16*u, r.y+30*u, 15*u, bold, left, kc)
		drawText(dst, role.String(), r.x+40*u, r.y+30*u, 20*u, semi, left, nc)
		drawText(dst, roleBlurb[role], r.x+16*u, r.y+58*u, 12.5*u, regular, left, cDim)
	}
	drawText(dst, "Choose this self's role, then move to begin", lay.w/2, lay.bottom.y+16*u, 12*u, regular, center, cDim)
}

func (p *play) drawKeys(dst *ebiten.Image, lay layout) {
	u := lay.u
	b := p.a.binds
	act := "Dash"
	switch p.s.Role {
	case sim.Ward:
		act = "Hold the ward"
	case sim.Lure:
		act = "Drop the lure"
	case sim.Pulse:
		act = "Pulse"
	}
	move := b.short(actUp) + b.short(actLeft) + b.short(actDown) + b.short(actRight)
	rows := [][2]string{
		{"Move", move},
		{"Aim", "Mouse"},
		{act, b.short(actAct)},
		{"Retake", b.short(actRetake)},
		{"Drop last self", b.short(actDrop)},
		{"End loop", b.short(actEnd)},
	}
	x := lay.w / 2
	total := 0.0
	for _, r := range rows {
		total += textWidth(r[1], 14*u, bold) + textWidth(r[0], 13*u, regular) + 34*u
	}
	x -= total / 2
	y := lay.bottom.y + 64*u
	for _, r := range rows {
		kw := textWidth(r[1], 14*u, bold) + 14*u
		fillRect(dst, rect{x, y - 18*u, kw, 26 * u}, color.RGBA{14, 22, 38, 255})
		strokeRect(dst, rect{x, y - 18*u, kw, 26 * u}, 1*u, cLine)
		drawText(dst, r[1], x+7*u, y, 14*u, bold, left, cText)
		x += kw + 7*u
		drawText(dst, r[0], x, y, 13*u, regular, left, cDim)
		x += textWidth(r[0], 13*u, regular) + 20*u
	}
	role := fmt.Sprintf("This self: %s", p.s.Role)
	drawText(dst, role, lay.w/2, lay.bottom.y+22*u, 13*u, semi, center, rgb(render.Gold, 0.9))
}

func drawRewindHUD(dst *ebiten.Image, lay layout, f float64) {
	u := lay.u
	a := math.Sin(math.Min(1, f) * math.Pi)
	drawSpaced(dst, "REWIND", lay.w/2, lay.arena.y+lay.arena.h/2+16*u, 44*u, bold, center, color.RGBA{0xb8, 0xd4, 0xff, uint8(220 * a)})
}

func (p *play) drawResults(dst *ebiten.Image, lay layout) {
	u := lay.u
	a := math.Min(1, (p.modeT-1.0)*3)
	fillRect(dst, rect{0, 0, lay.w, lay.h}, color.RGBA{2, 4, 8, uint8(150 * a)})
	pw, ph := 520*u, 330*u
	r := rect{lay.w/2 - pw/2, lay.h/2 - ph/2, pw, ph}
	fillRect(dst, r, cPanel)
	strokeRect(dst, r, 1.5*u, rgb(render.CoreCol, 0.6))
	cx := lay.w / 2
	drawSpaced(dst, "EVERY CORE BROKEN", cx, r.y+56*u, 26*u, bold, center, cText)
	for i := 0; i < 3; i++ {
		x := cx + float64(i-1)*56*u
		if i < p.stars {
			diamond(dst, x, r.y+112*u, 20*u, rgb(render.CoreHot, 1), true, 0)
		} else {
			diamond(dst, x, r.y+112*u, 20*u, rgb(render.CoreCol, 0.5), false, 2*u)
		}
	}
	got := fmt.Sprintf("%d %s · last core at %s", p.selves, plural(p.selves, "self", "selves"), secs(p.wonTick))
	drawText(dst, got, cx, r.y+172*u, 20*u, semi, center, cText)
	par := fmt.Sprintf("Second star: %d %s or fewer. Third star: and by %.1f s.", p.l.Par, plural(p.l.Par, "self", "selves"), p.l.ParTime)
	drawText(dst, par, cx, r.y+202*u, 13*u, regular, center, cDim)
	if p.best {
		drawText(dst, "Your best on this level", cx, r.y+228*u, 13*u, semi, center, rgb(render.Gold, 1))
	}
	hint := fmt.Sprintf("Enter: next level    %s: play again    T: watch the take", p.a.binds.short(actRetake))
	drawText(dst, hint, cx, r.y+290*u, 14*u, medium, center, cText)
}

func (p *play) drawTakeHUD(dst *ebiten.Image, lay layout) {
	u := lay.u
	drawSpaced(dst, "THE TAKE", lay.w/2, lay.bottom.y+50*u, 22*u, bold, center, cText)
	drawText(dst, "Every self of the winning loop, at half speed. Enter to go back.", lay.w/2, lay.bottom.y+80*u, 13*u, regular, center, cDim)
}

func ebitenRGBA(r, g, b uint8) color.Color { return color.RGBA{r, g, b, 255} }

type colorT = color.Color

func colorA(r, g, b, a uint8) color.Color {
	// Premultiplied, as Ebitengine expects.
	f := float64(a) / 255
	return color.RGBA{uint8(float64(r) * f), uint8(float64(g) * f), uint8(float64(b) * f), a}
}

// foeCaption says what a foe is doing right now, or "" when it is idle.
func foeCaption(w *sim.World, o *sim.Foe, me int) string {
	if !o.Alive {
		return ""
	}
	if o.Stun > 0 {
		return "STUNNED"
	}
	who := func() string {
		switch {
		case o.Target < 0:
			return ""
		case o.Target == me:
			return "YOU"
		case o.Target < len(w.Selves):
			return fmt.Sprint(o.Target + 1)
		default:
			return "THE BEACON"
		}
	}
	switch o.Kind {
	case sim.KTurret:
		if o.Lock > 0 && who() != "" {
			return "AIMING AT " + who()
		}
	case sim.KHunter, sim.KSentinel:
		switch {
		case o.Chase && who() != "":
			return "CHASING " + who()
		case o.Chase:
			return "SEARCHING"
		}
	}
	return ""
}

// nearBigPop reports whether a big floating word is showing near p, so
// smaller captions keep out of its way.
func (p *play) nearBigPop(at sim.Vec) bool {
	for _, q := range p.fx.pops {
		if q.big && q.age < 1.4 && q.p.Dist(at) < 3 {
			return true
		}
	}
	return false
}

// moveKeys names the four move keys, such as "WASD".
func moveKeys(b binds) string {
	k := b.short(actUp) + b.short(actLeft) + b.short(actDown) + b.short(actRight)
	if len([]rune(k)) == 4 {
		return k
	}
	return b.short(actUp) + ", " + b.short(actLeft) + ", " + b.short(actDown) + ", " + b.short(actRight)
}

// drawNames writes what each thing in the arena is, under it, while the
// player looks the room over before a loop.
func (p *play) drawNames(dst *ebiten.Image, sc *render.Scene, u float64) {
	r := p.a.r
	put := func(at sim.Vec, below float64, name string, col render.RGB) {
		x, y := r.ToScreen(at)
		drawText(dst, name, x, y+r.Scale*below+4*u, 11*u, medium, center, col.C(0.7))
	}
	w := sc.W
	for _, c := range w.Cores {
		if c.Broken {
			continue
		}
		name := "CORE"
		if c.Kind == sim.KTwin {
			name = "TWIN CORE"
		}
		put(c.P, 0.8, name, render.CoreHot)
	}
	for i := range w.Foes {
		o := &w.Foes[i]
		if !o.Alive {
			continue
		}
		name := map[sim.Kind]string{sim.KTurret: "TURRET", sim.KHunter: "HUNTER", sim.KSentinel: "SENTINEL", sim.KSweeper: "BEAM"}[o.Kind]
		put(o.P, 0.85, name, render.Foe)
	}
	for _, pl := range w.Plates {
		put(pl.P, 0.6, "PLATE", render.Steel)
	}
	// One name for each run of mirror or door cells.
	named := map[[2]int]bool{}
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			c := w.M.Grid[y][x]
			if (c != sim.Mirror && c != sim.Door) || named[[2]int{x, y}] {
				continue
			}
			// Flood the run so it is named once.
			stack, cells := [][2]int{{x, y}}, 0
			var sum sim.Vec
			maxY := 0
			for len(stack) > 0 {
				q := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if q[0] < 0 || q[1] < 0 || q[0] >= sim.GridW || q[1] >= sim.GridH || named[q] || w.M.Grid[q[1]][q[0]] != c {
					continue
				}
				named[q] = true
				cells++
				maxY = max(maxY, q[1])
				sum = sum.Add(sim.Vec{X: float64(q[0]) + 0.5, Y: float64(q[1]) + 0.5})
				stack = append(stack, [2]int{q[0] + 1, q[1]}, [2]int{q[0] - 1, q[1]}, [2]int{q[0], q[1] + 1}, [2]int{q[0], q[1] - 1})
			}
			name := "MIRROR"
			if c == sim.Door {
				name = "DOOR"
			}
			at := sum.Mul(1 / float64(cells))
			at.Y = float64(maxY) + 1.2
			put(at, 0, name, render.Steel)
		}
	}
}

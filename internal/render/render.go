package render

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/recur/internal/sim"
)

// The palette. Selves are warm and cool lights, never red; foes are red and
// magenta; cores are violet-white; doors and plates are steel.
var (
	Gold     = hex(0xffd98a) // the current self: you
	Foe      = hex(0xff2d55)
	FoeHot   = hex(0xff7a4d)
	Bolt     = hex(0xff8a3d)
	CoreCol  = hex(0xb48cff)
	CoreHot  = hex(0xf1e6ff)
	Steel    = hex(0x8fb4e6)
	Stunned  = hex(0x9fd8ff)
	Glass    = hex(0x0a111e)
	Ink      = hex(0x04060b)
	ghostPal = []RGB{hex(0x47e0ff), hex(0x9dff5c), hex(0xb08cff), hex(0x3dffb0), hex(0x6aa0ff), hex(0xf4ff6a), hex(0x5cf7e8), hex(0xd6a6ff)}
)

// SelfColour is the colour of self i: gold for you, a hue of its own for the others.
func SelfColour(i, me int) RGB {
	if i == me {
		return Gold
	}
	return ghostPal[i%len(ghostPal)]
}

// GhostColour is the colour self i will have once kept.
func GhostColour(i int) RGB { return ghostPal[i%len(ghostPal)] }

// Particle is a spark of light.
type Particle struct {
	P, V      sim.Vec
	Age, Life float64 // seconds
	Col       RGB
	Size      float64 // units
	Drag      float64
}

// Ring is an expanding circle of light (a pulse, a break, a collapse).
type Ring struct {
	P         sim.Vec
	Age, Life float64
	Radius    float64 // units at the end
	Col       RGB
	Width     float64
}

// GhostLine is how a kept self went last loop, shown before a loop starts.
type GhostLine struct {
	Path   []sim.Vec
	DiedAt int
}

// Scene is everything one frame shows.
type Scene struct {
	W      *sim.World
	Me     int // the current self, or -1 when watching
	Trails [][]sim.Vec
	Ghosts []GhostLine
	Ready  bool
	T      float64 // seconds, for things that breathe
	Parts  []Particle
	Rings  []Ring
	Shake  sim.Vec // units
	Flash  RGB     // a tint over everything, fading
	FlashA float64
	Calm   bool // fewer flashes
	Dim    float64
}

// Renderer draws scenes into a rectangle of the window.
type Renderer struct {
	sp               *sprites
	w, h             int
	Scale, OX, OY    float64 // pixels per unit and where the arena's corner is
	floor            *ebiten.Image
	floorMap         *sim.Map
	light, half, qtr *ebiten.Image
	eighth           *ebiten.Image
	areaX, areaY     float64
	areaW, areaH     float64
}

// New makes a renderer.
func New() *Renderer { return &Renderer{sp: newSprites()} }

// Fit places the arena in the rectangle x, y, w, h of a window sized ww by wh.
func (r *Renderer) Fit(ww, wh int, x, y, w, h float64) {
	s := math.Floor(math.Min(w/sim.GridW, h/sim.GridH)*4) / 4
	ox := math.Round(x + (w-s*sim.GridW)/2)
	oy := math.Round(y + (h-s*sim.GridH)/2)
	if ww != r.w || wh != r.h || s != r.Scale || ox != r.OX || oy != r.OY {
		r.w, r.h, r.Scale, r.OX, r.OY = ww, wh, s, ox, oy
		r.floor = nil
		for _, img := range []*ebiten.Image{r.light, r.half, r.qtr, r.eighth} {
			if img != nil {
				img.Deallocate()
			}
		}
		r.light = ebiten.NewImage(ww, wh)
		r.half = ebiten.NewImage(max(1, ww/2), max(1, wh/2))
		r.qtr = ebiten.NewImage(max(1, ww/4), max(1, wh/4))
		r.eighth = ebiten.NewImage(max(1, ww/8), max(1, wh/8))
	}
}

// ToScreen turns arena units into window pixels.
func (r *Renderer) ToScreen(p sim.Vec) (float64, float64) {
	return r.OX + p.X*r.Scale, r.OY + p.Y*r.Scale
}

// ToWorld turns window pixels into arena units.
func (r *Renderer) ToWorld(x, y float64) sim.Vec {
	if r.Scale == 0 {
		return sim.Vec{}
	}
	return sim.Vec{X: (x - r.OX) / r.Scale, Y: (y - r.OY) / r.Scale}
}

const wallHeight = 0.32 // how far walls stand up, in units, drawn upward

// paintFloor draws the glass, the grid and the walls once per map and size.
func (r *Renderer) paintFloor(m *sim.Map) {
	if r.floor != nil && r.floorMap == m {
		return
	}
	if r.floor == nil {
		r.floor = ebiten.NewImage(r.w, r.h)
	}
	r.floorMap = m
	f := r.floor
	f.Clear()
	s := r.Scale
	aw, ah := s*sim.GridW, s*sim.GridH
	// The glass: lit from the middle, darker to the edges.
	steps := 24
	for i := steps; i >= 1; i-- {
		t := float64(i) / float64(steps)
		col := Ink.Lerp(Glass.Lerp(hex(0x101b2f), 0.6), 1-t*t)
		cx, cy := r.OX+aw/2, r.OY+ah/2
		put(f, r.sp.disc, cx, cy, math.Max(aw, ah)*1.25*t, 0, col.C(1), false)
	}
	// Grid: fine lines each cell, a little brighter every fourth.
	for x := 0; x <= sim.GridW; x++ {
		a := 0.05
		if x%4 == 0 {
			a = 0.1
		}
		X := float32(r.OX + float64(x)*s)
		vector.StrokeLine(f, X, float32(r.OY), X, float32(r.OY+ah), 1, hex(0x5d86c9).C(a), false)
	}
	for y := 0; y <= sim.GridH; y++ {
		a := 0.05
		if y%4 == 0 {
			a = 0.1
		}
		Y := float32(r.OY + float64(y)*s)
		vector.StrokeLine(f, float32(r.OX), Y, float32(r.OX+aw), Y, 1, hex(0x5d86c9).C(a), false)
	}
	// Small crosses where the major lines meet.
	for y := 0; y <= sim.GridH; y += 4 {
		for x := 0; x <= sim.GridW; x += 4 {
			X, Y := float32(r.OX+float64(x)*s), float32(r.OY+float64(y)*s)
			k := float32(s * 0.12)
			vector.StrokeLine(f, X-k, Y, X+k, Y, 1, hex(0x8fb4e6).C(0.25), true)
			vector.StrokeLine(f, X, Y-k, X, Y+k, 1, hex(0x8fb4e6).C(0.25), true)
		}
	}
	solid := func(x, y int) bool {
		if x < 0 || y < 0 || x >= sim.GridW || y >= sim.GridH {
			return true
		}
		c := m.Grid[y][x]
		return c == sim.Wall || c == sim.Mirror
	}
	h := wallHeight * s
	// Shadows on the floor to the south-east of every wall.
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if solid(x, y) {
				X, Y := float32(r.OX+float64(x)*s), float32(r.OY+float64(y)*s)
				vector.FillRect(f, X+float32(s*0.15), Y+float32(s*0.2), float32(s), float32(s), color.RGBA{0, 0, 0, 90}, false)
			}
		}
	}
	// Sides, then tops, so neighbouring walls join up.
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if !solid(x, y) || solid(x, y+1) {
				continue
			}
			X, Y := float32(r.OX+float64(x)*s), float32(r.OY+float64(y+1)*s)
			side := hex(0x16213a)
			if m.Grid[y][x] == sim.Mirror {
				side = hex(0x243a52)
			}
			vector.FillRect(f, X, Y-float32(h), float32(s), float32(h), side.C(1), false)
			vector.StrokeLine(f, X, Y-0.5, X+float32(s), Y-0.5, 1, hex(0x5d86c9).C(0.35), false)
		}
	}
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if !solid(x, y) {
				continue
			}
			X, Y := float32(r.OX+float64(x)*s), float32(r.OY+float64(y)*s-h)
			top := hex(0x1c2944)
			if m.Grid[y][x] == sim.Mirror {
				top = hex(0x3e5f80)
			}
			vector.FillRect(f, X, Y, float32(s)+0.5, float32(s)+0.5, top.C(1), false)
			edge := hex(0x7fa6e0).C(0.55)
			if m.Grid[y][x] == sim.Mirror {
				edge = hex(0xd8f0ff).C(0.9)
				vector.StrokeLine(f, X+float32(s*0.2), Y+float32(s*0.8), X+float32(s*0.8), Y+float32(s*0.2), float32(math.Max(1, s*0.06)), hex(0xffffff).C(0.35), true)
			}
			w := float32(math.Max(1, s*0.05))
			if !solid(x, y-1) {
				vector.StrokeLine(f, X, Y+w/2, X+float32(s), Y+w/2, w, edge, false)
			}
			if !solid(x-1, y) {
				vector.StrokeLine(f, X+w/2, Y, X+w/2, Y+float32(s), w, edge, false)
			}
			if !solid(x+1, y) {
				vector.StrokeLine(f, X+float32(s)-w/2, Y, X+float32(s)-w/2, Y+float32(s), w, edge, false)
			}
			if !solid(x, y+1) {
				vector.StrokeLine(f, X, Y+float32(s)-w/2, X+float32(s), Y+float32(s)-w/2, w, edge, false)
			}
		}
	}
	// The arena's frame.
	vector.StrokeRect(f, float32(r.OX)-1, float32(r.OY)-1, float32(aw)+2, float32(ah)+2, 2, hex(0x7fa6e0).C(0.3), false)
}

// Draw paints a scene.
func (r *Renderer) Draw(dst *ebiten.Image, sc *Scene) {
	w := sc.W
	r.paintFloor(w.M)
	sx, sy := sc.Shake.X*r.Scale, sc.Shake.Y*r.Scale
	{
		o := &ebiten.DrawImageOptions{}
		o.GeoM.Translate(sx, sy)
		dst.DrawImage(r.floor, o)
	}
	ox, oy := r.OX, r.OY
	r.OX += sx
	r.OY += sy
	defer func() { r.OX, r.OY = ox, oy }()

	r.light.Clear()
	r.drawDoorsAndPlates(dst, sc)
	if sc.Ready {
		r.drawGhostLines(sc)
	}
	r.drawTrails(sc)
	r.drawCores(dst, sc)
	r.drawFoes(dst, sc)
	r.drawBeacons(sc)
	r.drawBolts(sc)
	r.drawSelves(dst, sc)
	r.drawEffects(sc)

	// Light, then bloom from smaller and smaller copies of it.
	add := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter}
	dst.DrawImage(r.light, add)
	r.half.Clear()
	r.qtr.Clear()
	r.eighth.Clear()
	down := func(src, to *ebiten.Image) {
		o := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		o.GeoM.Scale(float64(to.Bounds().Dx())/float64(src.Bounds().Dx()), float64(to.Bounds().Dy())/float64(src.Bounds().Dy()))
		to.DrawImage(src, o)
	}
	down(r.light, r.half)
	down(r.half, r.qtr)
	down(r.qtr, r.eighth)
	up := func(src *ebiten.Image, a float32) {
		o := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
		o.GeoM.Scale(float64(r.w)/float64(src.Bounds().Dx()), float64(r.h)/float64(src.Bounds().Dy()))
		o.ColorScale.ScaleAlpha(a)
		dst.DrawImage(src, o)
	}
	up(r.half, 0.35)
	up(r.qtr, 0.45)
	up(r.eighth, 0.6)

	if sc.FlashA > 0.01 {
		a := sc.FlashA
		if sc.Calm {
			a *= 0.3
		}
		// Brighten what is lit rather than wash a colour over everything.
		o := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter}
		o.ColorScale.ScaleWithColor(sc.Flash.C(a * 0.5))
		dst.DrawImage(r.light, o)
		vector.FillRect(dst, 0, 0, float32(r.w), float32(r.h), sc.Flash.C(a*0.06), false)
	}
	if sc.Dim > 0 {
		vector.FillRect(dst, 0, 0, float32(r.w), float32(r.h), color.RGBA{0, 0, 0, uint8(sc.Dim * 255)}, false)
	}
}

func (r *Renderer) px(p sim.Vec) (float64, float64) { return r.ToScreen(p) }

func (r *Renderer) drawDoorsAndPlates(dst *ebiten.Image, sc *Scene) {
	w := sc.W
	s := r.Scale
	for _, p := range w.Plates {
		x, y := r.px(p.P)
		a := 0.35
		if p.Pressed {
			a = 1
			put(r.light, r.sp.glow, x, y, s*2.2, 0, Steel.C(0.5), true)
		}
		put(dst, r.sp.square, x, y, s*0.9, 0, Steel.C(a), false)
		put(dst, r.sp.square, x, y, s*0.5, 0, Steel.C(a*0.6), false)
	}
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if w.M.Grid[y][x] != sim.Door {
				continue
			}
			open := w.DoorsOpen[w.M.DoorOf[y][x]]
			X, Y := r.OX+float64(x)*s, r.OY+float64(y)*s
			if open {
				vector.StrokeRect(dst, float32(X+2), float32(Y+2), float32(s-4), float32(s-4), 1, Steel.C(0.25), false)
				continue
			}
			vector.FillRect(dst, float32(X), float32(Y), float32(s), float32(s), hex(0x14243d).C(0.9), false)
			// Energy bars across the doorway.
			for k := 0; k < 3; k++ {
				f := (float64(k) + 0.5) / 3
				wob := 0.08 * math.Sin(sc.T*6+float64(x+y+k))
				bar(r.light, r.sp.line, X, Y+s*(f+wob*0.3), X+s, Y+s*(f-wob*0.3), s*0.25, Steel.C(0.6), true)
			}
		}
	}
}

func (r *Renderer) drawGhostLines(sc *Scene) {
	for i, g := range sc.Ghosts {
		col := GhostColour(i)
		n := len(g.Path)
		for k := 6; k < n; k += 6 {
			a := 0.22
			if g.DiedAt >= 0 && k > g.DiedAt {
				break
			}
			ax, ay := r.px(g.Path[k-6])
			bx, by := r.px(g.Path[k])
			bar(r.light, r.sp.line, ax, ay, bx, by, r.Scale*0.22, col.C(a), true)
		}
		if g.DiedAt >= 0 && g.DiedAt < n {
			x, y := r.px(g.Path[g.DiedAt])
			k := r.Scale * 0.3
			vector.StrokeLine(r.light, float32(x-k), float32(y-k), float32(x+k), float32(y+k), 2, col.C(0.9), true)
			vector.StrokeLine(r.light, float32(x-k), float32(y+k), float32(x+k), float32(y-k), 2, col.C(0.9), true)
		}
	}
}

func (r *Renderer) drawTrails(sc *Scene) {
	for i, tr := range sc.Trails {
		if i >= len(sc.W.Selves) {
			break
		}
		col := SelfColour(i, sc.Me)
		n := len(tr)
		for k := 1; k < n; k++ {
			t := float64(k) / float64(n)
			ax, ay := r.px(tr[k-1])
			bx, by := r.px(tr[k])
			bar(r.light, r.sp.line, ax, ay, bx, by, r.Scale*(0.25+0.55*t), col.C(0.5*t*t), true)
		}
	}
}

func (r *Renderer) drawCores(dst *ebiten.Image, sc *Scene) {
	w := sc.W
	s := r.Scale
	// Twins are joined by a thread of light.
	var twins []sim.Vec
	for _, c := range w.Cores {
		if c.Kind == sim.KTwin {
			twins = append(twins, c.P)
		}
	}
	clock := w.TwinClock()
	for i := 1; i < len(twins); i++ {
		ax, ay := r.px(twins[i-1])
		bx, by := r.px(twins[i])
		a := 0.18 + 0.06*math.Sin(sc.T*3)
		col := CoreCol
		if clock >= 0 {
			a = 0.6
			col = CoreHot
		}
		bar(r.light, r.sp.line, ax, ay, bx, by, s*0.18, col.C(a), true)
	}
	for _, c := range w.Cores {
		x, y := r.px(c.P)
		if c.Broken {
			put(dst, r.sp.diamond, x, y, s*0.7, 0, CoreCol.C(0.18), false)
			if c.Kind == sim.KTwin && clock >= 0 {
				// The heal is coming: a ring that closes as time runs out.
				f := float64(clock) / sim.TwinWindow
				put(r.light, r.sp.ring, x, y, s*(0.8+1.4*f), 0, CoreHot.C(0.8), true)
			}
			continue
		}
		pulse := 0.5 + 0.5*math.Sin(sc.T*2*math.Pi*96/60) // on the beat
		put(r.light, r.sp.glow, x, y, s*(2.6+0.4*pulse), 0, CoreCol.C(0.55), true)
		put(dst, r.sp.diamond, x, y, s*1.0, 0, CoreCol.Lerp(CoreHot, 0.3).C(1), false)
		put(dst, r.sp.diamond, x, y, s*0.55, 0, CoreHot.C(1), false)
		if c.Kind == sim.KTwin {
			put(dst, r.sp.ring, x, y, s*1.25, 0, CoreHot.C(0.7), false)
		}
	}
}

// rayEnd follows a line from p at angle a until a solid cell.
func rayEnd(w *sim.World, p sim.Vec, a float64, reach float64) sim.Vec {
	d := sim.FromAngle(a)
	end := p
	for t := 0.0; t < reach; t += 0.1 {
		q := p.Add(d.Mul(t))
		if w.Solid(int(math.Floor(q.X)), int(math.Floor(q.Y))) {
			break
		}
		end = q
	}
	return end
}

func (r *Renderer) drawFoes(dst *ebiten.Image, sc *Scene) {
	w := sc.W
	s := r.Scale
	for _, f := range w.Foes {
		x, y := r.px(f.P)
		col := Foe
		if f.Stun > 0 {
			col = Stunned
		}
		if !f.Alive {
			put(dst, r.sp.hex, x, y, s*0.9, 0, hex(0x3a1420).C(0.8), false)
			continue
		}
		switch f.Kind {
		case sim.KTurret:
			if f.Lock > 0 && f.Stun == 0 {
				end := rayEnd(w, f.P, f.Angle, sim.TurretRange)
				ex, ey := r.px(end)
				t := float64(f.Lock) / sim.TurretLock
				if f.Lock > sim.TurretTrack {
					// Frozen: about to fire. A hard bright line.
					bar(r.light, r.sp.line, x, y, ex, ey, s*0.35, FoeHot.C(0.9), true)
					bar(dst, r.sp.core, x, y, ex, ey, math.Max(1, s*0.05), FoeHot.C(1), false)
				} else {
					bar(r.light, r.sp.line, x, y, ex, ey, s*0.2, Foe.C(0.15+0.35*t), true)
				}
			}
			put(r.light, r.sp.glow, x, y, s*2.4, 0, col.C(0.45), true)
			put(dst, r.sp.hex, x, y, s*1.15, 0, hex(0x2a0b16).C(1), false)
			put(dst, r.sp.hex, x, y, s*0.85, 0, col.C(1), false)
			put(dst, r.sp.hex, x, y, s*0.5, 0, hex(0x2a0b16).C(1), false)
			d := sim.FromAngle(f.Angle)
			bar(dst, r.sp.core, x, y, x+d.X*s*0.85, y+d.Y*s*0.85, s*0.2, col.Lerp(FoeHot, 0.5).C(1), false)
		case sim.KHunter:
			put(r.light, r.sp.glow, x, y, s*2.2, 0, col.C(0.5), true)
			put(dst, r.sp.chevron, x, y, s*1.0, f.Angle, col.C(1), false)
			if f.Chase && f.Target >= 0 && f.Stun == 0 {
				tx, ty := r.px(f.Seen)
				r.dashed(r.light, x, y, tx, ty, s*0.35, s*0.06, col.C(0.5), sc.T)
			}
		case sim.KSentinel:
			put(r.light, r.sp.glow, x, y, s*2.6, 0, col.C(0.45), true)
			put(dst, r.sp.disc, x, y, s*1.0, 0, hex(0x2a0b16).C(1), false)
			put(dst, r.sp.disc, x, y, s*0.55, 0, col.C(1), false)
			put(dst, r.sp.arc, x, y, s*1.6, f.Angle, col.Lerp(FoeHot, 0.4).C(1), false)
			put(r.light, r.sp.arc, x, y, s*1.7, f.Angle, col.C(0.7), true)
			if f.Chase && f.Target >= 0 && f.Stun == 0 {
				tx, ty := r.px(f.Seen)
				r.dashed(r.light, x, y, tx, ty, s*0.35, s*0.06, col.C(0.4), sc.T)
			}
		case sim.KSweeper:
			put(dst, r.sp.hex, x, y, s*1.1, sc.T*0.5, hex(0x2a0b16).C(1), false)
			put(dst, r.sp.hex, x, y, s*0.6, sc.T*0.5, col.C(1), false)
			if f.BeamOn() {
				ex, ey := r.px(f.BeamTo)
				bar(r.light, r.sp.line, x, y, ex, ey, s*0.9, col.C(0.55), true)
				bar(r.light, r.sp.line, x, y, ex, ey, s*0.3, FoeHot.Lerp(RGB{1, 1, 1}, 0.4).C(1), true)
				put(r.light, r.sp.glow, ex, ey, s*1.2, 0, FoeHot.C(0.8), true)
			} else {
				ex, ey := r.px(f.BeamTo)
				r.dashed(r.light, x, y, ex, ey, s*0.5, s*0.05, Stunned.C(0.25), sc.T)
			}
		}
		if f.Stun > 0 {
			// Stunned: sparks circle it.
			for k := 0; k < 3; k++ {
				a := sc.T*5 + float64(k)*2.1
				put(r.light, r.sp.glow, x+math.Cos(a)*s*0.7, y+math.Sin(a)*s*0.7, s*0.5, 0, Stunned.C(0.9), true)
			}
		}
	}
}

// dashed draws a dashed line that crawls toward its end.
func (r *Renderer) dashed(dst *ebiten.Image, ax, ay, bx, by, dash, width float64, col color.Color, t float64) {
	dx, dy := bx-ax, by-ay
	l := math.Hypot(dx, dy)
	if l < 1 {
		return
	}
	ux, uy := dx/l, dy/l
	off := math.Mod(t*dash*4, dash*2)
	for d := off; d < l; d += dash * 2 {
		e := math.Min(l, d+dash)
		bar(dst, r.sp.core, ax+ux*d, ay+uy*d, ax+ux*e, ay+uy*e, math.Max(1, width), col, true)
	}
}

func (r *Renderer) drawBeacons(sc *Scene) {
	s := r.Scale
	for _, b := range sc.W.Beacons {
		x, y := r.px(b.P)
		col := SelfColour(b.Self, sc.Me)
		k := 0.5 + 0.5*math.Sin(sc.T*10)
		put(r.light, r.sp.glow, x, y, s*(2+k), 0, col.C(0.7), true)
		f := math.Mod(sc.T*1.5, 1)
		put(r.light, r.sp.ring, x, y, s*(0.6+3*f), 0, col.C(0.6*(1-f)), true)
		put(r.light, r.sp.diamond, x, y, s*0.5, sc.T*2, col.C(1), true)
	}
}

func (r *Renderer) drawBolts(sc *Scene) {
	s := r.Scale
	for _, b := range sc.W.Bolts {
		x, y := r.px(b.P)
		tx, ty := r.px(b.P.Sub(b.V.Mul(5)))
		bar(r.light, r.sp.line, tx, ty, x, y, s*0.45, Bolt.C(0.7), true)
		put(r.light, r.sp.glow, x, y, s*1.3, 0, Bolt.C(0.9), true)
		put(r.light, r.sp.disc, x, y, s*0.28, 0, RGB{1, 0.9, 0.8}.C(1), true)
	}
}

func (r *Renderer) drawSelves(dst *ebiten.Image, sc *Scene) {
	s := r.Scale
	for i := range sc.W.Selves {
		me := &sc.W.Selves[i]
		x, y := r.px(me.P)
		col := SelfColour(i, sc.Me)
		if !me.Alive {
			put(dst, r.sp.ring, x, y, s*0.8, 0, col.C(0.3), false)
			k := s * 0.22
			vector.StrokeLine(dst, float32(x-k), float32(y-k), float32(x+k), float32(y+k), float32(math.Max(1, s*0.06)), col.C(0.5), true)
			vector.StrokeLine(dst, float32(x-k), float32(y+k), float32(x+k), float32(y-k), float32(math.Max(1, s*0.06)), col.C(0.5), true)
			continue
		}
		glow := 0.6
		if me.Dashing() {
			glow = 1
		}
		put(r.light, r.sp.glow, x, y, s*2.8, 0, col.C(glow), true)
		put(dst, r.sp.disc, x, y, s*sim.SelfR*2, 0, col.C(1), false)
		put(dst, r.sp.disc, x, y, s*sim.SelfR*1.1, 0, col.Lerp(RGB{1, 1, 1}, 0.7).C(1), false)
		if i == sc.Me {
			put(dst, r.sp.ring, x, y, s*1.35, 0, col.C(0.9), false)
			// Where you aim.
			d := me.Aim.Sub(me.P).Norm()
			if d != (sim.Vec{}) {
				ax, ay := x+d.X*s*0.95, y+d.Y*s*0.95
				put(dst, r.sp.chevron, ax, ay, s*0.38, d.Angle(), col.C(1), false)
			}
			if me.Role == sim.Blade && me.Cool > 0 {
				f := 1 - float64(me.Cool)/sim.DashCool
				r.arcBar(dst, x, y, s*0.85, f, col.C(0.6))
			}
		}
		switch me.Role {
		case sim.Ward:
			if a, b, ok := me.WardSeg(); ok {
				ax, ay := r.px(a)
				bx, by := r.px(b)
				bar(r.light, r.sp.line, ax, ay, bx, by, s*0.6, col.C(0.9), true)
				bar(dst, r.sp.core, ax, ay, bx, by, math.Max(2, s*0.1), col.Lerp(RGB{1, 1, 1}, 0.5).C(1), false)
			}
		case sim.Lure:
			put(r.light, r.sp.ring, x, y, s*(1.6+0.2*math.Sin(sc.T*8)), 0, col.C(0.35), true)
		case sim.Pulse:
			if me.Charge > 0 {
				f := float64(me.Charge) / sim.PulseCharge
				put(r.light, r.sp.ring, x, y, s*sim.PulseRadius*2*(1-f*0.85), 0, col.C(0.3+0.6*f), true)
			}
		}
	}
}

// arcBar draws a part-filled ring (a cooldown).
func (r *Renderer) arcBar(dst *ebiten.Image, x, y, radius, f float64, col color.Color) {
	var p vector.Path
	p.Arc(float32(x), float32(y), float32(radius), -math.Pi/2, float32(-math.Pi/2+2*math.Pi*f), vector.Clockwise)
	o := &vector.StrokeOptions{Width: float32(math.Max(1.5, r.Scale*0.07)), LineCap: vector.LineCapRound}
	vector.StrokePath(dst, &p, o, &vector.DrawPathOptions{AntiAlias: true, ColorScale: colorScale(col)})
}

func colorScale(c color.Color) ebiten.ColorScale {
	var cs ebiten.ColorScale
	cs.ScaleWithColor(c)
	return cs
}

func (r *Renderer) drawEffects(sc *Scene) {
	s := r.Scale
	for _, p := range sc.Parts {
		t := p.Age / p.Life
		if t >= 1 {
			continue
		}
		x, y := r.px(p.P)
		a := (1 - t)
		put(r.light, r.sp.glow, x, y, s*p.Size*(1-0.5*t), 0, p.Col.C(a), true)
		tx, ty := r.px(p.P.Sub(p.V.Mul(0.03)))
		bar(r.light, r.sp.line, tx, ty, x, y, s*p.Size*0.3, p.Col.C(a), true)
	}
	for _, g := range sc.Rings {
		t := g.Age / g.Life
		if t >= 1 {
			continue
		}
		x, y := r.px(g.P)
		e := 1 - (1-t)*(1-t)
		put(r.light, r.sp.ring, x, y, s*g.Radius*2*e, 0, g.Col.C((1-t)*0.9), true)
	}
}

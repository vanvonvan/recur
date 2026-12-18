package render

import (
	_ "embed"
	"image"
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
	DiedBy sim.Kind
}

// Scene is everything one frame shows.
type Scene struct {
	W        *sim.World
	Me       int // the current self, or -1 when watching
	Trails   [][]sim.Vec
	Ghosts   []GhostLine
	Ready    bool
	T        float64 // seconds, for things that breathe
	Parts    []Particle
	Rings    []Ring
	Shake    sim.Vec // units
	Flash    RGB     // a tint over everything, fading
	FlashA   float64
	Calm     bool // fewer flashes
	Dim      float64
	Progress float64 // how much of the loop has run, for the clock ring
	Rewind   float64 // 0 to 1 while the world runs backward
	Hurt     float64 // 0 to 1 just after you fall
}

//go:embed floor.kage
var floorSrc []byte

//go:embed catch.kage
var catchSrc []byte

//go:embed post.kage
var postSrc []byte

func mustShader(src []byte) *ebiten.Shader {
	s, err := ebiten.NewShader(src)
	if err != nil {
		panic(err) // the shaders are part of the program
	}
	return s
}

// Renderer draws scenes into a rectangle of the window.
type Renderer struct {
	sp                       *sprites
	floorSh, catchSh, postSh *ebiten.Shader
	w, h                     int
	Scale, OX, OY            float64       // pixels per unit and where the arena's corner is
	floor                    *ebiten.Image // walls and their shadows, painted once per map and size
	mask                     *ebiten.Image // where the walls' tops are
	floorMap                 *sim.Map
	scene                    *ebiten.Image
	light, half, qtr         *ebiten.Image
	eighth, blur             *ebiten.Image
	glowA, glowB             *ebiten.Image
}

// New makes a renderer.
func New() *Renderer {
	return &Renderer{sp: newSprites(), floorSh: mustShader(floorSrc), catchSh: mustShader(catchSrc), postSh: mustShader(postSrc)}
}

// Fit places the arena in the rectangle x, y, w, h of a window sized ww by wh.
func (r *Renderer) Fit(ww, wh int, x, y, w, h float64) {
	// The border cells are the edge of the world and are not shown, so the
	// playable glass inside them fills the rectangle.
	const iw, ih = sim.GridW - 2, sim.GridH - 2
	s := math.Floor(math.Min(w/iw, h/ih)*4) / 4
	ox := math.Round(x+(w-s*iw)/2) - s
	oy := math.Round(y+(h-s*ih)/2) - s
	if ww != r.w || wh != r.h || s != r.Scale || ox != r.OX || oy != r.OY {
		r.w, r.h, r.Scale, r.OX, r.OY = ww, wh, s, ox, oy
		for _, img := range []*ebiten.Image{r.light, r.half, r.qtr, r.eighth, r.blur, r.scene, r.floor, r.mask} {
			if img != nil {
				img.Deallocate()
			}
		}
		r.floor, r.mask = nil, nil
		r.scene = ebiten.NewImage(ww, wh)
		r.blur = ebiten.NewImage(ww, wh)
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

// paintFloor draws the walls once per map and size: slabs of frosted
// glass standing on the floor, with their shadows, and a mask of their tops
// for the light to catch.
func (r *Renderer) paintFloor(m *sim.Map) {
	if r.floor != nil && r.floorMap == m {
		return
	}
	if r.floor == nil {
		r.floor = ebiten.NewImage(r.w, r.h)
		r.mask = ebiten.NewImage(r.w, r.h)
	}
	r.floorMap = m
	f := r.floor
	f.Clear()
	r.mask.Clear()
	s := r.Scale
	solid := func(x, y int) bool {
		if x < 0 || y < 0 || x >= sim.GridW || y >= sim.GridH {
			return true
		}
		c := m.Grid[y][x]
		return c == sim.Wall || c == sim.Mirror
	}
	// The border is the edge of the world, not a wall: it is drawn as a rim.
	border := func(x, y int) bool { return x <= 0 || y <= 0 || x >= sim.GridW-1 || y >= sim.GridH-1 }
	slab := func(x, y int) bool { return solid(x, y) && !border(x, y) }
	h := wallHeight * s
	X := func(x int) float32 { return float32(r.OX + float64(x)*s) }
	Y := func(y int) float32 { return float32(r.OY + float64(y)*s) }
	// Soft shadows on the floor, cast down and to the right.
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if !slab(x, y) {
				continue
			}
			for k := 3; k >= 1; k-- {
				o := float32(s * 0.12 * float64(k))
				vector.FillRect(f, X(x)+o*0.6, Y(y)+o, float32(s), float32(s), color.RGBA{0, 0, 0, uint8(40 + 10*(3-k))}, false)
			}
		}
	}
	// The front faces of the slabs, where the floor below is open.
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if !slab(x, y) || solid(x, y+1) {
				continue
			}
			side, edge := hex(0x0f1a2e), hex(0x5d86c9)
			if m.Grid[y][x] == sim.Mirror {
				side, edge = hex(0x1d3550), hex(0xbfe4ff)
			}
			top := Y(y+1) - float32(h)
			vector.FillRect(f, X(x), top, float32(s), float32(h), side.C(1), false)
			// The glass's thickness catches a line of light along its foot.
			vector.FillRect(f, X(x), Y(y+1)-1.5, float32(s), 1.5, edge.C(0.45), false)
		}
	}
	// The tops: frosted glass, lit from the upper left, edged in light.
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if !slab(x, y) {
				continue
			}
			x0, y0 := X(x), Y(y)-float32(h)
			mirror := m.Grid[y][x] == sim.Mirror
			a, b := hex(0x22324f), hex(0x18243b)
			if mirror {
				a, b = hex(0x6d8fb3), hex(0x3a5776)
			}
			// A gradient by position in the arena, so long walls shade evenly.
			t := (float64(x)/sim.GridW + float64(y)/sim.GridH) / 2
			vector.FillRect(f, x0, y0, float32(s)+0.5, float32(s)+0.5, a.Lerp(b, t).C(0.82), false)
			vector.FillRect(r.mask, x0, y0, float32(s)+0.5, float32(s)+0.5, color.White, false)
			if mirror {
				// A diagonal sheen.
				vector.StrokeLine(f, x0+float32(s*0.15), y0+float32(s*0.85), x0+float32(s*0.85), y0+float32(s*0.15), float32(math.Max(1, s*0.08)), hex(0xffffff).C(0.35), true)
				vector.StrokeLine(f, x0+float32(s*0.45), y0+float32(s*0.85), x0+float32(s*0.85), y0+float32(s*0.45), float32(math.Max(1, s*0.04)), hex(0xffffff).C(0.2), true)
			}
			edge := hex(0x8fb4e6).C(0.6)
			hi := hex(0xd0e4ff).C(0.75)
			if mirror {
				edge, hi = hex(0xd8f0ff).C(0.9), hex(0xffffff).C(1)
			}
			w := float32(math.Max(1, s*0.05))
			if !solid(x, y-1) {
				vector.FillRect(f, x0, y0, float32(s)+0.5, w, hi, false)
			}
			if !solid(x-1, y) {
				vector.FillRect(f, x0, y0, w, float32(s)+0.5, hi, false)
			}
			if !solid(x+1, y) {
				vector.FillRect(f, x0+float32(s)-w, y0, w, float32(s)+0.5, edge, false)
			}
			if !solid(x, y+1) {
				vector.FillRect(f, x0, y0+float32(s)-w, float32(s)+0.5, w, edge, false)
			}
		}
	}
}

// rim draws the edge of the world: a line of light round the playable
// glass, and darkness beyond it.
func (r *Renderer) rim(dst *ebiten.Image) {
	s := r.Scale
	x0, y0 := float32(r.OX+s), float32(r.OY+s)
	w, h := float32(s*(sim.GridW-2)), float32(s*(sim.GridH-2))
	vector.StrokeRect(dst, x0, y0, w, h, float32(math.Max(1.5, s*0.06)), hex(0x8fb4e6).C(0.55), true)
	bar(r.light, r.sp.line, float64(x0), float64(y0), float64(x0+w), float64(y0), s*0.5, hex(0x5d86c9).C(0.25), true)
	bar(r.light, r.sp.line, float64(x0), float64(y0+h), float64(x0+w), float64(y0+h), s*0.5, hex(0x5d86c9).C(0.25), true)
	bar(r.light, r.sp.line, float64(x0), float64(y0), float64(x0), float64(y0+h), s*0.5, hex(0x5d86c9).C(0.25), true)
	bar(r.light, r.sp.line, float64(x0+w), float64(y0), float64(x0+w), float64(y0+h), s*0.5, hex(0x5d86c9).C(0.25), true)
}

// Draw paints a scene.
func (r *Renderer) Draw(dst *ebiten.Image, sc *Scene) {
	w := sc.W
	r.paintFloor(w.M)
	sx, sy := sc.Shake.X*r.Scale, sc.Shake.Y*r.Scale
	ox, oy := r.OX, r.OY
	r.OX += sx
	r.OY += sy
	defer func() { r.OX, r.OY = ox, oy }()

	sceneImg := r.scene
	sceneImg.Clear()
	{
		o := &ebiten.DrawRectShaderOptions{}
		o.Uniforms = map[string]any{
			"Origin":   []float32{float32(r.OX + r.Scale), float32(r.OY + r.Scale)},
			"Cell":     float32(r.Scale),
			"Cells":    []float32{sim.GridW - 2, sim.GridH - 2},
			"Time":     float32(sc.T),
			"Progress": float32(sc.Progress),
			"Rewind":   float32(sc.Rewind),
		}
		sceneImg.DrawRectShader(r.w, r.h, r.floorSh, o)
		fo := &ebiten.DrawImageOptions{}
		fo.GeoM.Translate(sx, sy)
		// Slabs stand up from the floor, but never past the edge of the world.
		in := image.Rect(int(r.OX+r.Scale), int(r.OY+r.Scale), int(r.OX+r.Scale*(sim.GridW-1)+0.5), int(r.OY+r.Scale*(sim.GridH-1)+0.5))
		sceneImg.SubImage(in).(*ebiten.Image).DrawImage(r.floor, fo)
	}

	r.light.Clear()
	r.rim(sceneImg)
	r.drawDoorsAndPlates(sceneImg, sc)
	if sc.Ready {
		r.drawGhostLines(sc)
	}
	r.drawTrails(sc)
	r.drawCores(sceneImg, sc)
	r.drawFoes(sceneImg, sc)
	r.drawBeacons(sc)
	r.drawBolts(sc)
	r.drawSelves(sceneImg, sc)
	r.drawEffects(sc)

	// Light, then bloom from smaller and smaller copies of it.
	add := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter}
	sceneImg.DrawImage(r.light, add)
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
	up := func(to, src *ebiten.Image, a float32) {
		o := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
		o.GeoM.Scale(float64(r.w)/float64(src.Bounds().Dx()), float64(r.h)/float64(src.Bounds().Dy()))
		o.ColorScale.ScaleAlpha(a)
		to.DrawImage(src, o)
	}
	up(sceneImg, r.half, 0.35)
	up(sceneImg, r.qtr, 0.45)
	up(sceneImg, r.eighth, 0.6)

	// The glass catches the light: wall tops glow near lights, and the
	// floor reflects them.
	r.blur.Clear()
	up(r.blur, r.qtr, 1)
	up(r.blur, r.eighth, 1)
	{
		o := &ebiten.DrawRectShaderOptions{Blend: ebiten.BlendLighter}
		o.Images[0] = r.blur
		o.Images[1] = r.mask
		o.Uniforms = map[string]any{
			"Reflect":   float32(r.Scale * 0.6),
			"WallGain":  float32(0.9),
			"FloorGain": float32(0.22),
		}
		sceneImg.DrawRectShader(r.w, r.h, r.catchSh, o)
	}

	if sc.FlashA > 0.01 {
		a := sc.FlashA
		if sc.Calm {
			a *= 0.3
		}
		// Brighten what is lit rather than wash a colour over everything.
		o := &ebiten.DrawImageOptions{Blend: ebiten.BlendLighter}
		o.ColorScale.ScaleWithColor(sc.Flash.C(a * 0.5))
		sceneImg.DrawImage(r.light, o)
		vector.FillRect(sceneImg, 0, 0, float32(r.w), float32(r.h), sc.Flash.C(a*0.06), false)
	}

	// The lens.
	{
		o := &ebiten.DrawRectShaderOptions{}
		o.Images[0] = sceneImg
		aberr := r.Scale * 0.05
		if sc.Calm {
			aberr *= 0.5
		}
		o.Uniforms = map[string]any{
			"Aberr":  float32(aberr),
			"Time":   float32(sc.T),
			"Rewind": float32(sc.Rewind),
			"Hurt":   float32(sc.Hurt),
		}
		dst.DrawRectShader(r.w, r.h, r.postSh, o)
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
		a := 0.55
		if p.Pressed {
			a = 1
			put(r.light, r.sp.glow, x, y, s*2.6, 0, Steel.C(0.6), true)
		} else {
			// A slow breath, and a faint thread of light to the door it opens.
			b := 0.5 + 0.5*math.Sin(sc.T*2.5)
			put(r.light, r.sp.glow, x, y, s*1.6, 0, Steel.C(0.12+0.12*b), true)
			if d, ok := r.doorOf(w.M, p.Link); ok {
				dx, dy := r.px(d)
				n := int(math.Hypot(dx-x, dy-y) / (s * 0.5))
				for k := 1; k < n; k++ {
					f := float64(k) / float64(n)
					ph := math.Mod(f*float64(n)*0.25-sc.T*1.5, 1)
					put(r.light, r.sp.disc, x+(dx-x)*f, y+(dy-y)*f, s*0.09, 0, Steel.C(0.08+0.22*ph*ph), true)
				}
			}
		}
		put(dst, r.sp.square, x, y, s*0.95, 0, Steel.C(a), false)
		put(dst, r.sp.square, x, y, s*0.6, 0, hex(0x0a1220).C(0.9), false)
		put(dst, r.sp.square, x, y, s*0.36, 0, Steel.C(a*0.8), false)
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

// doorOf finds the middle of the door that plate link opens.
func (r *Renderer) doorOf(m *sim.Map, link int) (sim.Vec, bool) {
	var sum sim.Vec
	n := 0
	for y := 0; y < sim.GridH; y++ {
		for x := 0; x < sim.GridW; x++ {
			if m.Grid[y][x] == sim.Door && int(m.DoorOf[y][x]) == link {
				sum = sum.Add(sim.Vec{X: float64(x) + 0.5, Y: float64(y) + 0.5})
				n++
			}
		}
	}
	if n == 0 {
		return sim.Vec{}, false
	}
	return sum.Mul(1 / float64(n)), true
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
			bar(r.light, r.sp.line, ax, ay, bx, by, r.Scale*(0.2+0.7*t), col.C(0.75*t), true)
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

// Backdrop fills dst with the arena's glass, dimmed, for menus to sit on.
func (r *Renderer) Backdrop(dst *ebiten.Image, t float64) {
	w, h := dst.Bounds().Dx(), dst.Bounds().Dy()
	cell := float64(h) / 16
	o := &ebiten.DrawRectShaderOptions{}
	o.Uniforms = map[string]any{
		"Origin":   []float32{0, 0},
		"Cell":     float32(cell),
		"Cells":    []float32{float32(float64(w) / cell), 16},
		"Time":     float32(t),
		"Progress": float32(0),
		"Rewind":   float32(0),
	}
	dst.DrawRectShader(w, h, r.floorSh, o)
	vector.FillRect(dst, 0, 0, float32(w), float32(h), color.RGBA{0, 0, 0, 120}, false)
}

// Glow draws a soft light behind something already drawn into src, onto dst.
func (r *Renderer) Glow(dst, src *ebiten.Image, x, y float64, col RGB, a float64) {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if r.glowA == nil || r.glowA.Bounds().Dx() != sw/4+1 || r.glowA.Bounds().Dy() != sh/4+1 {
		if r.glowA != nil {
			r.glowA.Deallocate()
			r.glowB.Deallocate()
		}
		r.glowA = ebiten.NewImage(sw/4+1, sh/4+1)
		r.glowB = ebiten.NewImage(sw/8+1, sh/8+1)
	}
	r.glowA.Clear()
	r.glowB.Clear()
	o := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	o.GeoM.Scale(0.25, 0.25)
	r.glowA.DrawImage(src, o)
	o = &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	o.GeoM.Scale(0.5, 0.5)
	r.glowB.DrawImage(r.glowA, o)
	for _, im := range []struct {
		img *ebiten.Image
		k   float64
		a   float64
	}{{r.glowA, 4, 1.1}, {r.glowB, 8, 1.6}} {
		o := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
		o.GeoM.Scale(im.k, im.k)
		o.GeoM.Translate(x, y)
		o.ColorScale.ScaleWithColor(col.C(a * im.a))
		dst.DrawImage(im.img, o)
	}
}

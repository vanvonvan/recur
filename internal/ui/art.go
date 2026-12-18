package ui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/render"
)

// PaintArt paints the icon ("icon"), the README's banner ("banner") or the
// repository's social preview ("social-preview") into img.
func PaintArt(name string, img *ebiten.Image) {
	if name == "icon" {
		paintIcon(img)
		return
	}
	// The banner: a real moment of the last level on the right, the name on
	// the left. Painted at twice the size, then made small, so it is sharp.
	b := img.Bounds()
	if b.Dx() < 2400 {
		big := ebiten.NewImage(b.Dx()*2, b.Dy()*2)
		PaintArt(name, big)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		op.GeoM.Scale(0.5, 0.5)
		img.DrawImage(big, op)
		return
	}
	w, h := float64(b.Dx()), float64(b.Dy())
	a := stageApp(b.Dx(), b.Dy())
	idx := 0
	for i, l := range levels.All {
		if l.ID == demoLevel {
			idx = i
		}
	}
	p := newPlay(a, idx)
	sol := levels.Solutions[demoLevel]
	for _, pl := range sol[:len(sol)-1] {
		p.keepWith(pl)
	}
	last := sol[len(sol)-1]
	p.s.SetRole(last.Role)
	p.drive(&last, 250)
	img.Fill(render.Ink.C(1))
	ax := w * 0.36
	if name == "social-preview" {
		ax = w * 0.4
	}
	a.r.Fit(b.Dx(), b.Dy(), ax, h*0.04, w-ax-h*0.04, h*0.92)
	sc := p.scene()
	sc.Me = -1
	a.r.Draw(img, sc)
	// Fade the left into the dark for the words.
	for i := 0; i < 60; i++ {
		f := float64(i) / 60
		fillRect(img, rect{f * ax * 1.15, 0, ax * 1.15 / 60, h}, color0(math.Pow(1-f, 1.5)))
	}
	s := h / 500
	size := 120 * s
	x := w * 0.05
	y := h*0.5 + size*0.1
	logo := ebiten.NewImage(int(textWidth("R E C U R", size, bold)+size), int(size*1.6))
	pad := size * 0.4
	drawSpaced(logo, "RECUR", pad, size*1.05, size, bold, left, render.RGB{R: 1, G: 0.93, B: 0.8}.C(1))
	a.r.Glow(img, logo, x-pad, y-size*1.05, render.Gold, 1)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(x-pad, y-size*1.05)
	img.DrawImage(logo, op)
	drawText(img, "Ten seconds. Every self you keep lives them again.", x+4*s, y+size*0.5, size*0.2, regular, left, cDim)
}

// paintIcon draws the loop: a ring of gold light, three selves riding it,
// and a core in the middle, on dark glass with the margin macOS expects.
func paintIcon(img *ebiten.Image) {
	const mg = 100
	b := img.Bounds()
	side := b.Dx() - 2*mg
	sd := float64(side)
	pic := ebiten.NewImage(side, side)
	// Glass: dark blue, lighter in the middle.
	for i := 0; i < 48; i++ {
		f := float64(i) / 48
		r := sd * 0.75 * (1 - f)
		c := render.RGB{R: 0.02, G: 0.035, B: 0.07}.Lerp(render.RGB{R: 0.06, G: 0.1, B: 0.18}, f)
		vector.FillCircle(pic, float32(sd/2), float32(sd/2), float32(r), c.C(1), true)
	}
	light := ebiten.NewImage(side, side)
	c := sd / 2
	R := sd * 0.33
	// The ring: most of the loop gone by, brightening toward its head.
	const start = -math.Pi / 2
	run := 1.62 * math.Pi
	arc := func(a0, a1, width float64, col color.Color, round bool) {
		var p vector.Path
		p.Arc(float32(c), float32(c), float32(R), float32(a0), float32(a1), vector.Clockwise)
		var cs ebiten.ColorScale
		cs.ScaleWithColor(col)
		cap := vector.LineCapButt
		if round {
			cap = vector.LineCapRound
		}
		vector.StrokePath(light, &p, &vector.StrokeOptions{Width: float32(width), LineCap: cap}, &vector.DrawPathOptions{AntiAlias: true, ColorScale: cs})
	}
	arc(start+run, start+2*math.Pi, sd*0.012, render.Steel.C(0.4), true)
	const pieces = 24
	for k := 0; k < pieces; k++ {
		f := (float64(k) + 1) / pieces
		arc(start+run*float64(k)/pieces, start+run*float64(k+1)/pieces, sd*0.03, render.Gold.C(0.15+0.6*f*f), false)
	}
	// The selves on it: you at the head, past selves behind, each with a tail.
	selves := []struct {
		at  float64
		col render.RGB
		r   float64
	}{{run, render.Gold, 0.06}, {run - 1.3, render.GhostColour(0), 0.045}, {run - 2.6, render.GhostColour(1), 0.045}}
	for _, s := range selves {
		for k := 1; k < 22; k++ {
			a := start + s.at - float64(k)*0.03
			f := 1 - float64(k)/22
			vector.FillCircle(light, float32(c+R*math.Cos(a)), float32(c+R*math.Sin(a)), float32(sd*s.r*0.7*f), s.col.C(0.25*f), true)
		}
		a := start + s.at
		x, y := c+R*math.Cos(a), c+R*math.Sin(a)
		vector.FillCircle(light, float32(x), float32(y), float32(sd*s.r), s.col.C(1), true)
		vector.FillCircle(light, float32(x), float32(y), float32(sd*s.r*0.45), s.col.Lerp(render.RGB{R: 1, G: 1, B: 1}, 0.7).C(1), true)
	}
	// The core.
	var p vector.Path
	k := sd * 0.1
	p.MoveTo(float32(c), float32(c-k))
	p.LineTo(float32(c+k*0.8), float32(c))
	p.LineTo(float32(c), float32(c+k))
	p.LineTo(float32(c-k*0.8), float32(c))
	p.Close()
	var cs ebiten.ColorScale
	cs.ScaleWithColor(render.CoreCol.Lerp(render.RGB{R: 1, G: 1, B: 1}, 0.35).C(1))
	vector.FillPath(light, &p, nil, &vector.DrawPathOptions{AntiAlias: true, ColorScale: cs})
	rr := render.New()
	rr.Glow(pic, light, 0, 0, render.RGB{R: 1, G: 1, B: 1}, 0.55)
	pic.DrawImage(light, nil)
	// Cut to a rounded square.
	var q vector.Path
	r, s := float32(sd)*0.225, float32(sd)
	q.MoveTo(r, 0)
	q.ArcTo(s, 0, s, s, r)
	q.ArcTo(s, s, 0, s, r)
	q.ArcTo(0, s, 0, 0, r)
	q.ArcTo(0, 0, s, 0, r)
	q.Close()
	mask := ebiten.NewImage(side, side)
	vector.FillPath(mask, &q, nil, &vector.DrawPathOptions{AntiAlias: true})
	mask.DrawImage(pic, &ebiten.DrawImageOptions{Blend: ebiten.BlendSourceIn})
	img.Fill(color.Transparent)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(mg, mg)
	img.DrawImage(mask, op)
}


// Package render draws the arena: the glass floor and its walls, the selves
// as comets of light, the foes in hot red, and the bloom over all of it.
package render

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Sprites are white shapes, drawn once and tinted when used.
type sprites struct {
	glow    *ebiten.Image // soft radial light
	disc    *ebiten.Image // a crisp filled circle
	ring    *ebiten.Image // a crisp circle outline
	line    *ebiten.Image // a horizontal bar, soft above and below
	core    *ebiten.Image // a hard line, for thin crisp strokes
	diamond *ebiten.Image
	hex     *ebiten.Image
	chevron *ebiten.Image // hunter, pointing right
	arc     *ebiten.Image // sentinel's armour, facing right
	square  *ebiten.Image // a plate's outline
	pixel   *ebiten.Image
}

const spriteSize = 128

func newSprites() *sprites {
	s := &sprites{}
	n := spriteSize
	c := float32(n) / 2

	s.glow = ebiten.NewImage(n, n)
	pix := make([]byte, n*n*4)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := (float64(x) + 0.5 - float64(n)/2) / (float64(n) / 2)
			dy := (float64(y) + 0.5 - float64(n)/2) / (float64(n) / 2)
			r2 := dx*dx + dy*dy
			a := math.Exp(-r2*4.5) * math.Max(0, 1-r2) // falls to zero at the edge
			v := byte(math.Round(a * 255))
			i := (y*n + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = v, v, v, v
		}
	}
	s.glow.WritePixels(pix)

	s.disc = ebiten.NewImage(n, n)
	vector.FillCircle(s.disc, c, c, c-2, color.White, true)

	s.ring = ebiten.NewImage(n, n)
	vector.StrokeCircle(s.ring, c, c, c-6, 8, color.White, true)

	s.line = ebiten.NewImage(64, 32)
	lp := make([]byte, 64*32*4)
	for y := 0; y < 32; y++ {
		d := (float64(y) + 0.5 - 16) / 16
		a := math.Exp(-d*d*5) * math.Max(0, 1-d*d)
		v := byte(math.Round(a * 255))
		for x := 0; x < 64; x++ {
			i := (y*64 + x) * 4
			lp[i], lp[i+1], lp[i+2], lp[i+3] = v, v, v, v
		}
	}
	s.line.WritePixels(lp)

	s.core = ebiten.NewImage(8, 8)
	s.core.Fill(color.White)
	s.pixel = s.core.SubImage(image.Rect(2, 2, 3, 3)).(*ebiten.Image)

	poly := func(pts [][2]float32) *ebiten.Image {
		img := ebiten.NewImage(n, n)
		var p vector.Path
		for i, q := range pts {
			if i == 0 {
				p.MoveTo(q[0], q[1])
			} else {
				p.LineTo(q[0], q[1])
			}
		}
		p.Close()
		vector.FillPath(img, &p, nil, &vector.DrawPathOptions{AntiAlias: true})
		return img
	}
	s.diamond = poly([][2]float32{{c, 4}, {float32(n) - 14, c}, {c, float32(n) - 4}, {14, c}})
	var hex [][2]float32
	for i := 0; i < 6; i++ {
		a := float64(i)*math.Pi/3 + math.Pi/6
		hex = append(hex, [2]float32{c + float32(math.Cos(a))*(c-3), c + float32(math.Sin(a))*(c-3)})
	}
	s.hex = poly(hex)
	s.chevron = poly([][2]float32{{float32(n) - 6, c}, {10, 10}, {38, c}, {10, float32(n) - 10}})

	s.arc = ebiten.NewImage(n, n)
	var ap vector.Path
	ap.Arc(c, c, c-8, -1.05, 1.05, vector.Clockwise)
	sop := &vector.StrokeOptions{Width: 14, LineCap: vector.LineCapRound}
	vector.StrokePath(s.arc, &ap, sop, &vector.DrawPathOptions{AntiAlias: true})

	s.square = ebiten.NewImage(n, n)
	vector.StrokeRect(s.square, 8, 8, float32(n)-16, float32(n)-16, 8, color.White, true)
	return s
}

// put draws a sprite centred at x, y, size pixels across, turned by angle.
func put(dst, img *ebiten.Image, x, y, size, angle float64, col color.Color, add bool) {
	b := img.Bounds()
	o := &ebiten.DrawImageOptions{}
	o.GeoM.Translate(-float64(b.Dx())/2, -float64(b.Dy())/2)
	k := size / float64(b.Dx())
	o.GeoM.Scale(k, k)
	o.GeoM.Rotate(angle)
	o.GeoM.Translate(x, y)
	o.ColorScale.ScaleWithColor(col)
	o.Filter = ebiten.FilterLinear
	if add {
		o.Blend = ebiten.BlendLighter
	}
	dst.DrawImage(img, o)
}

// bar draws a sprite stretched from a to b, width pixels thick.
func bar(dst, img *ebiten.Image, ax, ay, bx, by, width float64, col color.Color, add bool) {
	dx, dy := bx-ax, by-ay
	l := math.Hypot(dx, dy)
	if l < 0.01 {
		return
	}
	bnd := img.Bounds()
	o := &ebiten.DrawImageOptions{}
	o.GeoM.Translate(0, -float64(bnd.Dy())/2)
	o.GeoM.Scale(l/float64(bnd.Dx()), width/float64(bnd.Dy()))
	o.GeoM.Rotate(math.Atan2(dy, dx))
	o.GeoM.Translate(ax, ay)
	o.ColorScale.ScaleWithColor(col)
	o.Filter = ebiten.FilterLinear
	if add {
		o.Blend = ebiten.BlendLighter
	}
	dst.DrawImage(img, o)
}

// RGB is a colour with float parts, for mixing light.
type RGB struct{ R, G, B float64 }

// C turns a light colour into a drawable one at strength a (premultiplied).
func (c RGB) C(a float64) color.Color {
	a = math.Max(0, math.Min(1, a))
	f := func(v float64) uint8 { return uint8(math.Max(0, math.Min(255, v*a*255))) }
	return color.RGBA{f(c.R), f(c.G), f(c.B), uint8(a * 255)}
}

// Lerp mixes two colours.
func (c RGB) Lerp(d RGB, t float64) RGB {
	return RGB{c.R + (d.R-c.R)*t, c.G + (d.G-c.G)*t, c.B + (d.B-c.B)*t}
}

func hex(v uint32) RGB {
	return RGB{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}
}

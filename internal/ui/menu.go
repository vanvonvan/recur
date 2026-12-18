package ui

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/render"
)

// item is one line of a menu: a button, or a setting that left and right
// change.
type item struct {
	label string
	value func() string // shown on the right, for settings
	note  string        // a quieter line under the label
	do    func()        // Enter or a click
	step  func(d int)   // left and right, for settings
	off   bool          // shown, but can't be chosen
	gap   bool          // leave a little room above it
}

// menu is a column of items the keys and the mouse move through.
type menu struct {
	items []item
	cur   int
	rects []rect // where each item was last drawn, for the mouse
	hover float64
}

func (m *menu) move(d int, a *App) {
	n := len(m.items)
	for k := 1; k <= n; k++ {
		i := ((m.cur+d*k)%n + n) % n
		if !m.items[i].off {
			if i != m.cur {
				a.ears.ui("move")
			}
			m.cur = i
			return
		}
	}
}

// update moves and chooses, and reports whether an item was used.
func (m *menu) update(in *input, a *App) bool {
	if m.items[m.cur].off {
		m.move(1, a)
	}
	if in.up {
		m.move(-1, a)
	}
	if in.down {
		m.move(1, a)
	}
	for i, r := range m.rects {
		if i < len(m.items) && !m.items[i].off && r.in(in.mx, in.my) {
			if in.moved && m.cur != i {
				m.cur = i
				a.ears.ui("move")
			}
			if in.click {
				m.cur = i
				return m.use(a, 0)
			}
		}
	}
	it := m.items[m.cur]
	if it.step != nil && (in.left || in.right) {
		d := 1
		if in.left {
			d = -1
		}
		it.step(d)
		a.ears.ui("move")
		return true
	}
	if in.confirm || in.space {
		return m.use(a, 0)
	}
	return false
}

func (m *menu) use(a *App, _ int) bool {
	it := m.items[m.cur]
	switch {
	case it.do != nil:
		a.ears.ui("select")
		it.do()
		return true
	case it.step != nil:
		it.step(1)
		a.ears.ui("move")
		return true
	}
	return false
}

// draw lays the items out from x, y (their left edge), w wide.
func (m *menu) draw(dst *ebiten.Image, x, y, w float64, u float64) float64 {
	m.rects = m.rects[:0]
	for i, it := range m.items {
		if it.gap {
			y += 16 * u
		}
		h := 52 * u
		if it.note != "" {
			h = 66 * u
		}
		r := rect{x, y, w, h - 6*u}
		m.rects = append(m.rects, r)
		sel := i == m.cur && !it.off
		var col color.Color = cText
		if it.off {
			col = cFaint
		}
		if sel {
			fillRect(dst, r, color.RGBA{0x10, 0x1a, 0x2e, 0xf0})
			fillRect(dst, rect{r.x, r.y, 3 * u, r.h}, render.Gold.C(1))
			col = color.RGBA{0xff, 0xe2, 0xa8, 0xff}
		}
		ty := r.y + 30*u
		if it.note != "" {
			ty = r.y + 27*u
		}
		drawText(dst, it.label, r.x+22*u, ty, 19*u, semi, left, col)
		if it.note != "" {
			drawText(dst, it.note, r.x+22*u, r.y+49*u, 13*u, regular, left, cDim)
		}
		if it.value != nil {
			v := it.value()
			var vc color.Color = cDim
			if sel {
				vc = cText
			}
			vx := r.x + r.w - 22*u
			if it.step != nil && sel {
				drawText(dst, "›", vx, ty, 19*u, medium, right, vc)
				vx -= 22 * u
			}
			drawText(dst, v, vx, ty, 17*u, medium, right, vc)
			if it.step != nil && sel {
				drawText(dst, "‹", vx-textWidth(v, 17*u, medium)-10*u, ty, 19*u, medium, right, vc)
			}
		}
		y += h
	}
	return y
}

// panel draws the frame every menu sits in.
func panel(dst *ebiten.Image, r rect, u float64) {
	fillRect(dst, r, cPanel)
	strokeRect(dst, r, 1*u, cLine)
	fillRect(dst, rect{r.x, r.y, r.w, 2 * u}, render.Gold.C(0.55))
}

// heading draws a screen's title and a line under it.
func heading(dst *ebiten.Image, title, sub string, x, y, u float64, a align) {
	drawSpaced(dst, title, x, y, 30*u, bold, a, cText)
	if sub != "" {
		drawText(dst, sub, x, y+34*u, 15*u, regular, a, cDim)
	}
}

// onOff writes a setting.
func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

// glowText draws words with a soft light around them.
func glowText(dst *ebiten.Image, s string, x, y, size float64, f font, a align, col render.RGB, spaced bool) {
	draw := drawText
	if spaced {
		draw = drawSpaced
	}
	for k := 3; k >= 1; k-- {
		d := float64(k) * size * 0.035
		al := 0.06 * float64(4-k)
		for _, o := range [][2]float64{{d, 0}, {-d, 0}, {0, d}, {0, -d}} {
			draw(dst, s, x+o[0], y+o[1], size, f, a, col.C(al))
		}
	}
	draw(dst, s, x, y, size, f, a, col.C(1))
}

// fade is 0 to 1 over the first secs seconds of t.
func fade(t, secs float64) float64 { return math.Min(1, t/secs) }

// height is how tall draw will make the menu.
func (m *menu) height(u float64) float64 {
	h := 0.0
	for _, it := range m.items {
		if it.gap {
			h += 16 * u
		}
		if it.note != "" {
			h += 66 * u
		} else {
			h += 52 * u
		}
	}
	return h
}

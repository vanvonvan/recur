package ui

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/render"
	"github.com/vanvonvan/recur/internal/sim"
)

func levelID(i int) string { return levels.All[i].ID }

// sel is the list of levels.
type sel struct {
	a   *App
	cur int
}

func newSelect(a *App) *sel {
	s := &sel{a: a}
	for i, l := range levels.All {
		if l.ID == a.st.Last {
			s.cur = i
		}
	}
	return s
}

func (s *sel) rows(lay layout) []rect {
	u := lay.u
	out := make([]rect, len(levels.All))
	for i := range out {
		out[i] = rect{lay.w/2 - 300*u, 200*u + float64(i)*56*u, 600 * u, 48 * u}
	}
	return out
}

func (s *sel) update(in *input) {
	lay := layoutFor(s.a.w, s.a.h)
	if in.up && s.cur > 0 {
		s.cur--
	}
	if in.down && s.cur < len(levels.All)-1 {
		s.cur++
	}
	for i, r := range s.rows(lay) {
		if r.in(in.mx, in.my) {
			if in.moved {
				s.cur = i
			}
			if in.click {
				s.a.startLevel(i)
				return
			}
		}
	}
	if in.confirm {
		s.a.startLevel(s.cur)
	}
}

func (s *sel) draw(dst *ebiten.Image) {
	lay := layoutFor(dst.Bounds().Dx(), dst.Bounds().Dy())
	u := lay.u
	drawSpaced(dst, "RECUR", lay.w/2, 120*u, 48*u, bold, center, cText)
	for i, r := range s.rows(lay) {
		l := levels.All[i]
		if i == s.cur {
			fillRect(dst, r, ebitenRGBA(14, 22, 38))
			strokeRect(dst, r, 1.5*u, rgb(render.Gold, 0.9))
		}
		drawText(dst, l.ID, r.x+20*u, r.y+31*u, 16*u, medium, left, cDim)
		drawText(dst, l.Name, r.x+80*u, r.y+31*u, 20*u, semi, left, cText)
		b, ok := s.a.st.Levels[l.ID]
		for k := 0; k < 3; k++ {
			x := r.x + r.w - 80*u + float64(k)*24*u
			if ok && k < b.Stars {
				diamond(dst, x, r.y+24*u, 8*u, rgb(render.CoreHot, 1), true, 0)
			} else {
				diamond(dst, x, r.y+24*u, 8*u, rgb(render.CoreCol, 0.4), false, 1.5*u)
			}
		}
	}
	drawText(dst, fmt.Sprintf("%d stars", s.a.st.Stars()), lay.w/2, lay.h-40*u, 14*u, regular, center, cDim)
}

func allLevels() []*sim.Level { return levels.All }

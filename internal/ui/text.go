package ui

import (
	"bytes"
	_ "embed"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

//go:embed fonts/ChakraPetch-Light.ttf
var lightTTF []byte

//go:embed fonts/ChakraPetch-Regular.ttf
var regularTTF []byte

//go:embed fonts/ChakraPetch-Medium.ttf
var mediumTTF []byte

//go:embed fonts/ChakraPetch-SemiBold.ttf
var semiTTF []byte

//go:embed fonts/ChakraPetch-Bold.ttf
var boldTTF []byte

type font int

const (
	light font = iota
	regular
	medium
	semi
	bold
)

var fontSources = func() (out [5]*text.GoTextFaceSource) {
	for i, raw := range [][]byte{lightTTF, regularTTF, mediumTTF, semiTTF, boldTTF} {
		var err error
		if out[i], err = text.NewGoTextFaceSource(bytes.NewReader(raw)); err != nil {
			panic(err) // the fonts are part of the program
		}
	}
	return
}()

type align int

const (
	left align = iota
	center
	right
)

// curly sets apostrophes the way a printer would.
func curly(s string) string { return strings.ReplaceAll(s, "'", "’") }

type faceKey struct {
	size float64
	f    font
}

var faces = map[faceKey]*text.GoTextFace{}

func face(size float64, f font) *text.GoTextFace {
	size = math.Round(size*2) / 2
	k := faceKey{size, f}
	if fc, ok := faces[k]; ok {
		return fc
	}
	fc := &text.GoTextFace{Source: fontSources[f], Size: size}
	faces[k] = fc
	return fc
}

// drawText draws one line with its baseline at y. Sizes are in pixels.
func drawText(dst *ebiten.Image, s string, x, y, size float64, f font, a align, col color.Color) {
	if s == "" {
		return
	}
	if _, _, _, al := col.RGBA(); al == 0 {
		return
	}
	fc := face(size, f)
	o := &text.DrawOptions{}
	o.PrimaryAlign = text.Align(a)
	o.GeoM.Translate(math.Round(x), math.Round(y-fc.Metrics().HAscent))
	o.ColorScale.ScaleWithColor(col)
	text.Draw(dst, curly(s), fc, o)
}

// drawSpaced draws capitals with extra room between letters, for labels.
func drawSpaced(dst *ebiten.Image, s string, x, y, size float64, f font, a align, col color.Color) {
	sp := size * 0.12
	w := spacedWidth(s, size, f)
	switch a {
	case center:
		x -= w / 2
	case right:
		x -= w
	}
	for _, r := range s {
		ch := string(r)
		drawText(dst, ch, x, y, size, f, left, col)
		x += textWidth(ch, size, f) + sp
	}
}

func spacedWidth(s string, size float64, f font) float64 {
	sp := size * 0.12
	w := 0.0
	n := 0
	for _, r := range s {
		w += textWidth(string(r), size, f)
		n++
	}
	if n > 1 {
		w += sp * float64(n-1)
	}
	return w
}

// textWidth is the width of s in pixels.
func textWidth(s string, size float64, f font) float64 {
	return text.Advance(curly(s), face(size, f))
}

// wrap breaks s into lines no wider than width.
func wrap(s string, size float64, f font, width float64) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(para) {
			try := w
			if line != "" {
				try = line + " " + w
			}
			if line != "" && textWidth(try, size, f) > width {
				lines = append(lines, line)
				line = w
			} else {
				line = try
			}
		}
		lines = append(lines, line)
	}
	return lines
}

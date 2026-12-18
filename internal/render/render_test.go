package render

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestShadersCompile(t *testing.T) {
	for name, src := range map[string][]byte{"floor": floorSrc, "catch": catchSrc, "post": postSrc} {
		if _, err := ebiten.NewShader(src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

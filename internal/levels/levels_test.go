package levels

import (
	"testing"

	"github.com/vanvonvan/recur/internal/sim"
)

func TestEveryLevelParses(t *testing.T) {
	seen := map[string]bool{}
	for i, l := range All {
		if _, err := l.Parse(); err != nil {
			t.Error(err)
		}
		if seen[l.ID] {
			t.Errorf("%s twice", l.ID)
		}
		seen[l.ID] = true
		if l.Name == "" || l.Intro == "" {
			t.Errorf("%s has no name or intro", l.ID)
		}
		s := Sectors[l.Sector]
		if i < s.First || i >= s.First+s.Count {
			t.Errorf("%s is outside its sector's range", l.ID)
		}
	}
	n := 0
	for i, s := range Sectors {
		if s.First != n {
			t.Errorf("sector %d starts at %d, want %d", i, s.First, n)
		}
		n += s.Count
		if i > 0 && s.Need <= Sectors[i-1].Need {
			t.Errorf("sector %d needs no more stars than the one before", i)
		}
		if s.Need > 3*s.First {
			t.Errorf("sector %d needs %d stars, only %d can be won before it", i, s.Need, 3*s.First)
		}
	}
	if n != len(All) {
		t.Errorf("sectors cover %d levels, have %d", n, len(All))
	}
}

// Each level's scripted solution wins it within its par selves and time,
// so three stars can be had on every level.
func TestSolutionsWinWithinPar(t *testing.T) {
	for _, l := range All {
		sol, ok := Solutions[l.ID]
		if !ok {
			t.Errorf("%s has no solution", l.ID)
			continue
		}
		pilots := append([]sim.Pilot{}, sol...)
		s, err := sim.Record(l, pilots)
		if err != nil {
			t.Errorf("%s: %v", l.ID, err)
			continue
		}
		if s.Phase != sim.Won {
			t.Errorf("%s: the solution doesn't win (%d cores left)", l.ID, s.W.CoresLeft())
			continue
		}
		if got := sim.Stars(l, s.Selves(), s.W.WonAt); got != 3 {
			t.Errorf("%s: the solution earns %d stars (%d selves, %.2f s)", l.ID, got, s.Selves(), float64(s.W.WonAt)/sim.TPS)
		}
		if s.Selves() > l.Slots {
			t.Errorf("%s: more selves than slots", l.ID)
		}
	}
}

// Doing nothing never wins, however many loops are kept.
func TestIdleLosesEveryLevel(t *testing.T) {
	for _, l := range All {
		s, err := sim.NewSession(l)
		if err != nil {
			t.Fatal(err)
		}
		for s.CanKeep() || s.Phase == sim.Ready {
			s.FastForward()
			if s.Phase == sim.Won {
				t.Errorf("%s: won by standing still", l.ID)
				break
			}
			if s.Keep() != nil {
				break
			}
		}
	}
}

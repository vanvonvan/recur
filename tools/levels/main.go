// Command levels plays each level's scripted solution and says what
// happened: who fell to what and when, which cores broke, and the stars.
//
//	go run ./tools/levels          every level
//	go run ./tools/levels 2-3 2-4  some
package main

import (
	"fmt"
	"os"

	"github.com/vanvonvan/recur/internal/levels"
	"github.com/vanvonvan/recur/internal/sim"
)

func main() {
	want := map[string]bool{}
	for _, a := range os.Args[1:] {
		want[a] = true
	}
	bad := 0
	for _, l := range levels.All {
		if len(want) > 0 && !want[l.ID] {
			continue
		}
		sol, ok := levels.Solutions[l.ID]
		if !ok {
			fmt.Printf("%-4s %-24s NO SOLUTION\n", l.ID, l.Name)
			bad++
			continue
		}
		s, err := sim.Record(l, sol)
		if err != nil {
			fmt.Printf("%-4s %-24s error %v\n", l.ID, l.Name, err)
			bad++
			continue
		}
		takes := append(append([]sim.Take{}, s.Kept...), sim.Take{Role: s.Role, Inputs: s.Cur})
		res := sim.Replay(s.M, takes)
		w := s.W
		verdict := "LOST"
		if s.Phase == sim.Won {
			verdict = fmt.Sprintf("won at %.2f s, %d selves, %d stars", float64(w.WonAt)/sim.TPS, s.Selves(), sim.Stars(l, s.Selves(), w.WonAt))
		} else {
			bad++
		}
		fmt.Printf("%-4s %-24s %s (par %d, %.1f s)\n", l.ID, l.Name, verdict, l.Par, l.ParTime)
		for i, t := range res {
			fate := "lived"
			if t.DiedAt >= 0 {
				fate = fmt.Sprintf("fell to a %v at %.2f s at %.1f,%.1f", t.DiedBy, float64(t.DiedAt)/sim.TPS, t.Path[t.DiedAt].X, t.Path[t.DiedAt].Y)
			}
			end := t.Path[len(t.Path)-1]
			fmt.Printf("       self %d %-6v %s (ends at %.1f,%.1f)\n", i+1, t.Role, fate, end.X, end.Y)
		}
		for i, c := range w.Cores {
			by := "a bolt"
			if c.By >= 0 {
				by = fmt.Sprintf("self %d", c.By+1)
			}
			if c.Broken {
				fmt.Printf("       core %d (%v) broke at %.2f s by %s\n", i+1, c.Kind, float64(c.BrokenAt)/sim.TPS, by)
			} else {
				fmt.Printf("       core %d (%v) WHOLE\n", i+1, c.Kind)
			}
		}
		for i, f := range w.Foes {
			if !f.Alive {
				fmt.Printf("       foe %d (%v) broke at %.2f s\n", i, f.Kind, float64(f.DiedAt)/sim.TPS)
			}
		}
	}
	if bad > 0 {
		os.Exit(1)
	}
}

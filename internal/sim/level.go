package sim

import (
	"fmt"
	"strings"
)

// Arena size in cells.
const (
	GridW = 32
	GridH = 20
)

// Cell is what fills one square of the arena's grid.
type Cell uint8

const (
	Floor Cell = iota
	Wall
	Mirror // a solid block whose faces reflect bolts
	Door   // solid while closed; opened by a plate with the same letter
	Pillar // the solid base of a sweeper
)

// Role is what a self can do with its action.
type Role uint8

const (
	Blade Role = iota // dash through things to break them
	Ward              // hold up a shield that stops bolts and beams
	Lure              // drop a beacon every enemy prefers to chase
	Pulse             // stun every enemy nearby
	NumRoles
)

var roleNames = [NumRoles]string{"Blade", "Ward", "Lure", "Pulse"}

func (r Role) String() string {
	if r < NumRoles {
		return roleNames[r]
	}
	return "?"
}

// Level is one arena as designed: a map of characters and its rules.
//
//	#  wall              S  where every self starts
//	C  core              T  twin core (all twins must break within a second)
//	t  turret            h  hunter        n  sentinel     w  sweeper (beam)
//	M  mirror block      a-d plate        A-D door opened by that plate
type Level struct {
	ID      string
	Name    string
	Sector  int
	Slots   int     // most selves the level allows
	Par     int     // selves for the second star
	ParTime float64 // seconds into the loop for the third star
	Roles   []Role  // roles on offer
	Intro   string  // what is new here, in plain words
	Rows    []string
	Sweep   []float64 // turn speed of each sweeper in reading order, radians a second
}

// Thing is a parsed object on a level.
type Thing struct {
	Kind Kind
	P    Vec
	Link int // plates and doors: 0..3 for a..d
}

// Kind is the type of a thing in the arena.
type Kind uint8

const (
	KNone Kind = iota
	KCore
	KTwin
	KTurret
	KHunter
	KSentinel
	KSweeper
	KPlate
	KBolt // only as a cause of a collapse
	KBeam
	numKinds
)

var kindNames = [numKinds]string{"", "core", "twin core", "turret", "hunter", "sentinel", "sweeper", "plate", "bolt", "beam"}

func (k Kind) String() string {
	if k < numKinds {
		return kindNames[k]
	}
	return "?"
}

// Map is a level made ready to play.
type Map struct {
	Grid   [GridH][GridW]Cell
	DoorOf [GridH][GridW]int8 // which plate opens each door cell, -1 if none
	Start  Vec
	Things []Thing
	Sweep  []float64
}

// Parse checks a level and builds its map.
func (l *Level) Parse() (*Map, error) {
	if len(l.Rows) != GridH {
		return nil, fmt.Errorf("%s: %d rows, want %d", l.ID, len(l.Rows), GridH)
	}
	m := &Map{}
	starts, sweepers := 0, 0
	for y, row := range l.Rows {
		if len(row) != GridW {
			return nil, fmt.Errorf("%s: row %d is %d wide, want %d", l.ID, y, len(row), GridW)
		}
		for x, ch := range row {
			m.DoorOf[y][x] = -1
			c := Vec{float64(x) + 0.5, float64(y) + 0.5}
			edge := x == 0 || y == 0 || x == GridW-1 || y == GridH-1
			if edge && ch != '#' {
				return nil, fmt.Errorf("%s: the border at %d,%d must be wall", l.ID, x, y)
			}
			switch {
			case ch == '#':
				m.Grid[y][x] = Wall
			case ch == '.' || ch == ' ':
			case ch == 'S':
				m.Start = c
				starts++
			case ch == 'C':
				m.Things = append(m.Things, Thing{Kind: KCore, P: c})
			case ch == 'T':
				m.Things = append(m.Things, Thing{Kind: KTwin, P: c})
			case ch == 't':
				m.Things = append(m.Things, Thing{Kind: KTurret, P: c})
			case ch == 'h':
				m.Things = append(m.Things, Thing{Kind: KHunter, P: c})
			case ch == 'n':
				m.Things = append(m.Things, Thing{Kind: KSentinel, P: c})
			case ch == 'w':
				m.Grid[y][x] = Pillar
				m.Things = append(m.Things, Thing{Kind: KSweeper, P: c})
				sweepers++
			case ch == 'M':
				m.Grid[y][x] = Mirror
			case ch >= 'a' && ch <= 'd':
				m.Things = append(m.Things, Thing{Kind: KPlate, P: c, Link: int(ch - 'a')})
			case ch >= 'A' && ch <= 'D':
				m.Grid[y][x] = Door
				m.DoorOf[y][x] = int8(ch - 'A')
			default:
				return nil, fmt.Errorf("%s: unknown %q at %d,%d", l.ID, ch, x, y)
			}
		}
	}
	if starts != 1 {
		return nil, fmt.Errorf("%s: %d starts, want 1", l.ID, starts)
	}
	cores := 0
	for _, t := range m.Things {
		if t.Kind == KCore || t.Kind == KTwin {
			cores++
		}
	}
	if cores == 0 {
		return nil, fmt.Errorf("%s: no cores", l.ID)
	}
	if l.Slots < 1 || l.Par < 1 || l.Par > l.Slots {
		return nil, fmt.Errorf("%s: slots %d par %d", l.ID, l.Slots, l.Par)
	}
	if len(l.Roles) == 0 {
		return nil, fmt.Errorf("%s: no roles", l.ID)
	}
	m.Sweep = make([]float64, sweepers)
	for i := range m.Sweep {
		m.Sweep[i] = 1.2
		if i < len(l.Sweep) {
			m.Sweep[i] = l.Sweep[i]
		}
	}
	return m, nil
}

// MustParse is Parse for levels known to be good.
func (l *Level) MustParse() *Map {
	m, err := l.Parse()
	if err != nil {
		panic(err)
	}
	return m
}

// Sketch draws a level from rows written with any indentation, for tests.
func Sketch(s string) []string {
	var rows []string
	for _, r := range strings.Split(strings.TrimSpace(s), "\n") {
		rows = append(rows, strings.TrimSpace(r))
	}
	return rows
}

package sound

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/vanvonvan/recur/internal/sim"
)

// loud is the RMS of secs of sound.
func loud(e *Engine, secs float64) float64 {
	buf := make([]float32, int(secs*Rate)*2)
	e.Render(buf)
	var s float64
	for _, v := range buf {
		if math.IsNaN(float64(v)) || math.Abs(float64(v)) > 1 {
			return math.Inf(1)
		}
		s += float64(v) * float64(v)
	}
	return math.Sqrt(s / float64(len(buf)))
}

// quiet is an engine with no music, at full volume.
func quiet() *Engine {
	e := New(1)
	e.SetMusic(false)
	loud(e, 6) // let the music fade out
	return e
}

func TestSilenceWithNoMusicAndNoEvents(t *testing.T) {
	if v := loud(quiet(), 0.5); v > 1e-6 {
		t.Errorf("silence was %v", v)
	}
}

var allEvents = []sim.EventKind{sim.EvDash, sim.EvBreak, sim.EvKill, sim.EvCollapse, sim.EvFire, sim.EvLock,
	sim.EvBlock, sim.EvReflect, sim.EvClang, sim.EvPulseCharge, sim.EvPulse, sim.EvLure, sim.EvHeal,
	sim.EvDoorOpen, sim.EvDoorClose, sim.EvWin, sim.EvSpot, sim.EvWall}

func TestEveryEventIsHeardAndEnds(t *testing.T) {
	for _, k := range allEvents {
		e := quiet()
		e.event(sim.Event{Kind: k, P: sim.Vec{X: 16, Y: 10}, Self: 0, Foe: -1}, 0)
		if v := loud(e, 0.3); v < 0.002 || math.IsInf(v, 1) {
			t.Errorf("event %d: level %v", k, v)
		}
		loud(e, 8)
		if v := loud(e, 0.5); v > 2e-4 {
			t.Errorf("event %d never ends: %v", k, v)
		}
	}
}

func TestYourFallIsTheLoudestThing(t *testing.T) {
	peak := func(k sim.EventKind, self int) float64 {
		e := quiet()
		e.event(sim.Event{Kind: k, P: sim.Vec{X: 16, Y: 10}, Self: self, Foe: -1}, 0)
		return loud(e, 0.4)
	}
	mine := peak(sim.EvCollapse, 0)
	for _, k := range allEvents {
		if k == sim.EvCollapse {
			continue
		}
		if v := peak(k, 0); v >= mine {
			t.Errorf("event %d (%v) is as loud as your own fall (%v)", k, v, mine)
		}
	}
	if other := peak(sim.EvCollapse, 1); other >= mine*0.7 {
		t.Errorf("a past self's fall (%v) is nearly as loud as yours (%v)", other, mine)
	}
}

func TestEveryUISoundIsHeard(t *testing.T) {
	for _, n := range []string{"move", "select", "role", "back", "denied", "pause", "retake", "drop", "saved", "lost", "rewind", "win"} {
		e := quiet()
		e.UI(n)
		if v := loud(e, 0.2); v < 0.002 {
			t.Errorf("%s is silent: %v", n, v)
		}
	}
}

func TestMasterZeroIsSilence(t *testing.T) {
	e := New(1)
	e.SetMaster(0)
	loud(e, 0.3)
	e.UI("win")
	if v := loud(e, 0.5); v > 1e-6 {
		t.Errorf("muted engine made %v", v)
	}
}

// running feeds the engine a loop at tick, with alive selves, for secs.
func running(e *Engine, alive int, secs float64) float64 {
	w := &sim.World{Selves: make([]sim.Self, 5)}
	for i := range w.Selves {
		w.Selves[i].Alive = i < alive
	}
	var sum float64
	n := int(secs * sim.TPS)
	for i := 0; i < n; i++ {
		w.Tick = i
		e.World(w, 0)
		v := loud(e, 1.0/sim.TPS)
		sum += v * v
	}
	return math.Sqrt(sum / float64(n))
}

func TestMoreSelvesMeanMoreMusic(t *testing.T) {
	var last float64
	for alive := 0; alive <= 4; alive++ {
		v := running(New(1), alive, 2.5)
		if v <= last {
			t.Errorf("%d selves alive: %v, not louder than %v", alive, v, last)
		}
		last = v
	}
}

func TestTheLoopsMusicRepeatsExactly(t *testing.T) {
	a, b := New(1), New(1)
	running(a, 2, 1)
	running(b, 2, 1)
	x, y := make([]float32, 4800), make([]float32, 4800)
	a.Render(x)
	b.Render(y)
	for i := range x {
		if x[i] != y[i] {
			t.Fatalf("sample %d differs: %v vs %v", i, x[i], y[i])
		}
	}
}

func TestMusicStopsWhenTheGameDoes(t *testing.T) {
	e := New(1)
	running(e, 3, 1)
	loud(e, 0.5) // nobody says anything: the loop's music stops
	at := e.step
	loud(e, 2)
	if e.step != at {
		t.Errorf("the music went on from step %d to %d with no game", at, e.step)
	}
}

func TestReadGivesFloatStereo(t *testing.T) {
	e := New(1)
	e.UI("win")
	p := make([]byte, 8*256)
	n, err := e.Read(p)
	if err != nil || n != len(p) {
		t.Fatalf("read %d, %v", n, err)
	}
	nonzero := false
	for i := 0; i < len(p); i += 4 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(p[i:]))
		if math.IsNaN(float64(v)) || v > 1 || v < -1 {
			t.Fatalf("bad sample %v", v)
		}
		nonzero = nonzero || v != 0
	}
	if !nonzero {
		t.Fatal("all zero")
	}
}

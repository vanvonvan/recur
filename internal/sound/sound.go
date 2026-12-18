// Package sound is the game's synthesizer: music that keeps time with the
// loop, a layer for every self alive in it, and a sound for everything that
// happens. It makes every sample itself, so the same events always sound
// the same, and it needs no files.
package sound

import (
	"encoding/binary"
	"math"
	"sync"

	"github.com/vanvonvan/recur/internal/sim"
)

// The loop is 16 beats at 96 a minute: ten seconds, four bars.
const (
	bpm      = 96
	stepLen  = 60.0 / bpm / 4 // a sixteenth note, in seconds
	steps    = 64             // sixteenths in a loop
	rootHz   = 73.42          // D2
	maxVoice = 96
)

// chords is the loop's progression, one a bar, as semitones above D:
// D minor, B flat, F, C.
var chords = [4][3]int{{0, 3, 7}, {-4, 0, 3}, {3, 7, 10}, {-2, 2, 5}}

// melody is the bell line, one note a sixteenth (-99 is a rest), in
// semitones above D4.
var melody = [steps]int{
	7, -99, -99, 5, -99, -99, 3, -99, 2, -99, -99, -99, 0, -99, 2, -99,
	3, -99, -99, 2, -99, -99, 0, -99, -2, -99, -99, -99, 2, -99, -99, -99,
	5, -99, -99, 7, -99, -99, 10, -99, 9, -99, -99, -99, 7, -99, 5, -99,
	4, -99, -99, 5, -99, -99, 7, -99, 9, -99, 7, -99, 5, -99, 4, -99,
}

func hz(semis int, base float64) float64 { return base * math.Pow(2, float64(semis)/12) }

// Engine makes the sound. Its methods are safe to call while it plays.
type Engine struct {
	mu    sync.Mutex
	vol   float64
	music bool
	queue []func()

	// What the game last said about the loop.
	tick    int
	playing bool
	alive   int // selves alive, which sets how many layers play
	fresh   bool
	since   float64 // seconds since the game last said anything

	r        rng
	master   smooth
	musicOn  smooth
	bed      smooth
	bedPh    [3]float64
	t        float64   // music time, seconds into the loop
	step     int       // the sixteenth last played, -1 for none
	layers   [5]smooth // .v is 1 while the layer plays
	voices   []voice
	limit    float64
	buf      []float32
	echo     [2][]float32
	echoAt   [2]int
	pending  []func()
	gotTick  int
	gotPlay  bool
	gotAlive int
}

// New makes an engine. The same seed always makes the same sound.
func New(seed uint64) *Engine {
	e := &Engine{r: newRNG(seed), limit: 1, music: true, step: -1, vol: 1}
	e.master = newSmooth(0.05)
	e.musicOn = newSmooth(0.6)
	e.musicOn.v = 1
	e.bed = newSmooth(1.2)
	e.echo[0] = make([]float32, Rate*3/8)
	e.echo[1] = make([]float32, Rate*1/2)
	return e
}

// SetMaster sets the overall volume, 0 to 1. Zero is silence.
func (e *Engine) SetMaster(v float64) { e.mu.Lock(); e.vol = v; e.mu.Unlock() }

// SetMusic turns the music on or off; the other sounds stay.
func (e *Engine) SetMusic(on bool) { e.mu.Lock(); e.music = on; e.mu.Unlock() }

func (e *Engine) push(f func()) {
	e.mu.Lock()
	if len(e.queue) < 128 {
		e.queue = append(e.queue, f)
	}
	e.mu.Unlock()
}

// World is called once a tick while a loop runs: it keeps the music in
// time with the loop and turns what happened into sound.
func (e *Engine) World(w *sim.World, me int) {
	alive := 0
	for i := range w.Selves {
		if w.Selves[i].Alive {
			alive++
		}
	}
	e.mu.Lock()
	e.tick, e.playing, e.alive, e.fresh = w.Tick, !w.Won, alive, true
	e.mu.Unlock()
	for _, ev := range w.Events {
		ev := ev
		e.push(func() { e.event(ev, me) })
	}
}

// UI plays the sound of a menu or the game's flow.
func (e *Engine) UI(name string) { e.push(func() { e.ui(name) }) }

// Read gives sound as 32-bit float stereo, so the engine can be the
// speaker's source.
func (e *Engine) Read(p []byte) (int, error) {
	n := len(p) / 8
	if cap(e.buf) < n*2 {
		e.buf = make([]float32, n*2)
	}
	b := e.buf[:n*2]
	e.Render(b)
	for i, v := range b {
		binary.LittleEndian.PutUint32(p[i*4:], math.Float32bits(v))
	}
	return n * 8, nil
}

// Render fills out with interleaved stereo samples.
func (e *Engine) Render(out []float32) {
	e.mu.Lock()
	target := e.vol
	music := e.music
	if e.fresh {
		e.gotTick, e.gotPlay, e.gotAlive = e.tick, e.playing, e.alive
		e.fresh = false
		e.since = 0
	}
	e.pending = append(e.pending[:0], e.queue...)
	e.queue = e.queue[:0]
	e.mu.Unlock()

	// Keep time with the game: if the music has drifted from the loop's
	// clock, jump to it.
	if e.since < 0.1 && e.gotPlay {
		want := float64(e.gotTick) / sim.TPS
		if math.Abs(e.t-want) > 0.06 {
			e.t = want
			e.step = int(e.t/stepLen) - 1
		}
	}
	for _, f := range e.pending {
		f()
	}
	for i := 0; i+1 < len(out); i += 2 {
		e.since += 1.0 / Rate
		running := e.gotPlay && e.since < 0.25
		var l, r, el, er float64
		on := 0.0
		if music {
			on = 1
		}
		mOn := e.musicOn.next(on)
		// The bed: a soft open fifth on D that is there between loops and
		// dips while one runs.
		bedLevel := 1.0
		if running {
			bedLevel = 0.35
		}
		bl := e.bed.next(bedLevel) * mOn
		if bl > 0.001 {
			for k, mul := range [3]float64{1, 1.5, 2.004} {
				e.bedPh[k] += rootHz * mul / Rate
				e.bedPh[k] -= math.Floor(e.bedPh[k])
			}
			d := math.Sin(2*math.Pi*e.bedPh[0])*0.5 + math.Sin(2*math.Pi*e.bedPh[1])*0.3 + math.Sin(2*math.Pi*e.bedPh[2])*0.15
			d *= 0.045 * bl * (0.8 + 0.2*math.Sin(2*math.Pi*0.1*e.t))
			l += d
			r += d
		}
		// The loop's music: a step every sixteenth, layers by selves alive.
		for k := range e.layers {
			e.layers[k].v = 0
			if running && k < e.gotAlive+1 {
				e.layers[k].v = 1
			}
		}
		if running {
			e.t += 1.0 / Rate
			s := int(e.t / stepLen)
			if s != e.step && s < steps {
				e.step = s
				if mOn > 0.01 {
					e.playStep(s, mOn)
				}
			}
		}
		for j := 0; j < len(e.voices); {
			v := &e.voices[j]
			s, done := v.next(&e.r)
			if done {
				e.voices = append(e.voices[:j], e.voices[j+1:]...)
				continue
			}
			l += s * v.gl
			r += s * v.gr
			el += s * v.gl * v.echo
			er += s * v.gr * v.echo
			j++
		}
		// A ping-pong echo a dotted eighth and a quarter long.
		for c := range 2 {
			buf, at := e.echo[c], e.echoAt[c]
			old := float64(buf[at])
			in := el
			if c == 1 {
				in = er
			}
			buf[at] = float32(in*0.45 + old*0.4)
			e.echoAt[c] = (at + 1) % len(buf)
			if c == 0 {
				r += old * 0.45
			} else {
				l += old * 0.45
			}
		}
		g := e.master.next(target)
		l, r = e.limiter(l*g, r*g)
		out[i], out[i+1] = float32(l), float32(r)
	}
}

// playStep starts the notes of one sixteenth. Layer 0 is always there while
// a loop runs; each self alive adds the next.
func (e *Engine) playStep(s int, mOn float64) {
	bar, in := s/16, s%16
	ch := chords[bar]
	lv := func(k int) float64 { return e.layers[k].v * mOn }
	// 0: the pulse. A soft kick on the beat, a bass note on 1 and 3.
	if g := lv(0); g > 0.01 {
		if in%4 == 0 {
			e.add(voice{shape: sine, f0: 120, f1: 42, slide: 0.05, attack: 0.002, decay: 0.28, gain: 0.32 * g})
		}
		if in == 0 || in == 8 || in == 14 {
			f := hz(ch[0], rootHz)
			e.add(voice{shape: fat, f0: f, f1: f, c0: 420, c1: 160, slide: 0.3, q: 1.2, attack: 0.006, hold: 0.12, decay: 0.35, gain: 0.16 * g})
		}
	}
	// 1: ticks on the off-beats, like the loop's clock.
	if g := lv(1); g > 0.01 && in%2 == 1 {
		e.add(voice{shape: sine, noise: 1, c0: 7000, c1: 9000, q: 2, attack: 0.001, decay: 0.05, gain: 0.06 * g, pan: 0.3})
	}
	// 2: an arpeggio up the chord, two octaves above the bass.
	if g := lv(2); g > 0.01 {
		n := ch[in%3] + 24 + 12*((in/3)%2)
		f := hz(n, rootHz)
		e.add(voice{shape: glass, f0: f, f1: f, attack: 0.002, decay: 0.22, gain: 0.045 * g, pan: -0.35 + 0.7*float64(in%4)/3, echo: 0.5})
	}
	// 3: a pad that holds each chord for its bar.
	if g := lv(3); g > 0.01 && in == 0 {
		for k, n := range ch {
			f := hz(n+12, rootHz)
			e.add(voice{shape: fat, f0: f, f1: f, c0: 900, c1: 1400, slide: 2, q: 0.7, attack: 0.5, hold: 1.4, decay: 0.9, gain: 0.04 * g, pan: float64(k-1) * 0.5, echo: 0.3})
		}
	}
	// 4: the bell melody, and a snare on two and four.
	if g := lv(4); g > 0.01 {
		if m := melody[s]; m != -99 {
			f := hz(m+36, rootHz)
			e.add(voice{shape: bell, f0: f, f1: f, attack: 0.003, decay: 0.9, gain: 0.06 * g, pan: 0.15, echo: 0.6})
		}
		if in == 4 || in == 12 {
			e.add(voice{shape: sine, f0: 220, f1: 180, noise: 0.75, c0: 2400, c1: 1800, q: 0.9, attack: 0.001, decay: 0.14, gain: 0.12 * g})
		}
	}
}

// panAt is where a place in the arena sits, left to right.
func panAt(p sim.Vec) float64 { return (p.X/sim.GridW*2 - 1) * 0.7 }

func (e *Engine) event(ev sim.Event, me int) {
	p := panAt(ev.P)
	mine := ev.Self == me && ev.Self >= 0
	far := 1.0 // past selves are a little quieter than you
	if ev.Self >= 0 && !mine {
		far = 0.6
	}
	switch ev.Kind {
	case sim.EvDash:
		e.add(voice{shape: sine, noise: 0.9, c0: 900, c1: 4200, slide: 0.12, q: 1.4, attack: 0.01, decay: 0.16, gain: 0.2 * far, pan: p})
		e.add(voice{shape: sine, f0: 300, f1: 900, slide: 0.1, attack: 0.004, decay: 0.12, gain: 0.05 * far, pan: p})
	case sim.EvBreak:
		// A core breaking: struck glass on the chord, bright and long.
		for k, n := range []int{0, 7, 12, 15} {
			f := hz(n+36, rootHz)
			e.add(voice{shape: glass, f0: f, f1: f, attack: 0.002, decay: 1.6, gain: 0.11, pan: p, echo: 0.7, wait: float64(k) * 0.018})
		}
		e.add(voice{shape: sine, noise: 1, c0: 5000, c1: 1500, slide: 0.3, attack: 0.001, decay: 0.3, gain: 0.12, pan: p})
	case sim.EvKill:
		e.add(voice{shape: saw, f0: 180, f1: 50, c0: 1600, c1: 200, slide: 0.18, q: 1.5, attack: 0.002, decay: 0.3, gain: 0.2, pan: p})
		e.add(voice{shape: sine, noise: 1, c0: 2600, c1: 600, slide: 0.2, attack: 0.001, decay: 0.2, gain: 0.14, pan: p})
	case sim.EvCollapse:
		if mine {
			// Your own fall is the loudest thing in the game: a deep hit,
			// a crack, and everything sliding down.
			e.add(voice{shape: sine, f0: 160, f1: 30, slide: 0.35, attack: 0.001, hold: 0.05, decay: 0.9, gain: 0.55})
			e.add(voice{shape: saw, f0: 440, f1: 55, c0: 3000, c1: 200, slide: 0.6, q: 2, attack: 0.001, decay: 0.8, gain: 0.22, echo: 0.5})
			e.add(voice{shape: sine, noise: 1, c0: 4000, c1: 300, slide: 0.4, attack: 0.001, decay: 0.45, gain: 0.3})
		} else {
			f := hz(7+24, rootHz)
			e.add(voice{shape: bell, f0: f, f1: f * 0.5, slide: 0.6, attack: 0.002, decay: 0.9, gain: 0.14, pan: p, echo: 0.6})
		}
	case sim.EvFire:
		e.add(voice{shape: saw, f0: 1400, f1: 300, c0: 4000, c1: 900, slide: 0.08, q: 1.2, attack: 0.001, decay: 0.12, gain: 0.08, pan: p})
	case sim.EvLock:
		// The warning: a rising whine while the turret aims.
		e.add(voice{shape: sine, f0: 600, f1: 1300, slide: 0.5, attack: 0.05, hold: 0.25, decay: 0.15, gain: 0.04, pan: p, trem: 22})
	case sim.EvBlock:
		e.add(voice{shape: bell, f0: 1500, f1: 1500, attack: 0.001, decay: 0.25, gain: 0.1, pan: p})
	case sim.EvReflect:
		e.add(voice{shape: glass, f0: 2100, f1: 2600, slide: 0.05, attack: 0.001, decay: 0.3, gain: 0.07, pan: p, echo: 0.4})
	case sim.EvWall:
		e.add(voice{shape: sine, f0: 900, f1: 500, noise: 0.6, c0: 1800, c1: 900, slide: 0.05, attack: 0.001, decay: 0.08, gain: 0.12, pan: p})
	case sim.EvClang:
		e.add(voice{shape: bell, f0: 380, f1: 380, attack: 0.001, decay: 0.5, gain: 0.16, pan: p})
		e.add(voice{shape: bell, f0: 537, f1: 537, attack: 0.001, decay: 0.4, gain: 0.1, pan: p})
	case sim.EvPulseCharge:
		e.add(voice{shape: fat, f0: 110, f1: 440, c0: 300, c1: 2400, slide: 0.6, q: 2, attack: 0.05, hold: 0.4, decay: 0.12, gain: 0.08 * far, pan: p})
	case sim.EvPulse:
		e.add(voice{shape: sine, f0: 200, f1: 45, slide: 0.25, attack: 0.002, decay: 0.6, gain: 0.35 * far, pan: p})
		e.add(voice{shape: sine, noise: 0.6, c0: 1200, c1: 200, slide: 0.5, attack: 0.002, decay: 0.5, gain: 0.15 * far, pan: p, echo: 0.5})
	case sim.EvLure:
		for k, n := range []int{12, 19, 24} {
			f := hz(n+24, rootHz)
			e.add(voice{shape: glass, f0: f, f1: f, attack: 0.002, decay: 0.3, gain: 0.07 * far, pan: p, wait: float64(k) * 0.06, echo: 0.4})
		}
	case sim.EvHeal:
		e.add(voice{shape: glass, f0: 700, f1: 1400, slide: 0.4, attack: 0.15, decay: 0.3, gain: 0.08, pan: p, trem: 12})
	case sim.EvDoorOpen:
		e.add(voice{shape: fat, f0: 90, f1: 140, c0: 300, c1: 900, slide: 0.25, attack: 0.01, decay: 0.3, gain: 0.12, pan: p})
	case sim.EvDoorClose:
		e.add(voice{shape: fat, f0: 140, f1: 70, c0: 900, c1: 250, slide: 0.2, attack: 0.005, decay: 0.25, gain: 0.12, pan: p})
	case sim.EvSpot:
		e.add(voice{shape: saw, f0: 700, f1: 1100, c0: 2000, c1: 3000, slide: 0.08, q: 3, attack: 0.005, decay: 0.12, gain: 0.05, pan: p})
	case sim.EvWin:
		e.win()
	}
}

func (e *Engine) win() {
	for k, n := range []int{0, 7, 12, 15, 19, 24} {
		f := hz(n+24, rootHz)
		e.add(voice{shape: glass, f0: f, f1: f, attack: 0.003, decay: 2.4, gain: 0.08, pan: -0.5 + float64(k)*0.2, wait: float64(k) * 0.07, echo: 0.8})
	}
	e.add(voice{shape: fat, f0: rootHz, f1: rootHz, c0: 300, c1: 1200, slide: 1.5, attack: 0.3, hold: 1, decay: 1.5, gain: 0.12})
}

func (e *Engine) ui(name string) {
	switch name {
	case "move":
		e.add(voice{shape: glass, f0: 1760, f1: 1760, attack: 0.001, decay: 0.06, gain: 0.035})
	case "select", "role":
		e.add(voice{shape: glass, f0: 1175, f1: 1175, attack: 0.001, decay: 0.18, gain: 0.06})
		e.add(voice{shape: glass, f0: 1760, f1: 1760, attack: 0.001, decay: 0.2, gain: 0.05, wait: 0.05})
	case "back":
		e.add(voice{shape: glass, f0: 1175, f1: 880, slide: 0.05, attack: 0.001, decay: 0.15, gain: 0.05})
	case "denied":
		e.add(voice{shape: saw, f0: 160, f1: 140, c0: 700, c1: 500, attack: 0.002, hold: 0.06, decay: 0.12, gain: 0.08})
	case "pause":
		e.add(voice{shape: fat, f0: 220, f1: 220, c0: 600, c1: 300, slide: 0.3, attack: 0.02, decay: 0.4, gain: 0.07})
	case "retake", "drop":
		e.add(voice{shape: sine, noise: 0.7, c0: 3000, c1: 400, slide: 0.25, attack: 0.002, decay: 0.3, gain: 0.1})
	case "saved":
		// The past changed for the better: a rising pair.
		for k, n := range []int{12, 19} {
			f := hz(n+24, rootHz)
			e.add(voice{shape: bell, f0: f, f1: f, attack: 0.002, decay: 1.0, gain: 0.09, wait: float64(k) * 0.09, echo: 0.6})
		}
	case "lost":
		for k, n := range []int{15, 8} {
			f := hz(n+24, rootHz)
			e.add(voice{shape: bell, f0: f, f1: f, attack: 0.002, decay: 0.8, gain: 0.08, wait: float64(k) * 0.1, echo: 0.5})
		}
	case "rewind":
		// Tape running backward: everything slides down and away.
		e.add(voice{shape: saw, f0: 880, f1: 60, c0: 3000, c1: 150, slide: 0.7, q: 1.5, attack: 0.01, hold: 0.3, decay: 0.4, gain: 0.12, echo: 0.6})
		e.add(voice{shape: sine, noise: 1, c0: 6000, c1: 300, slide: 0.8, attack: 0.05, hold: 0.3, decay: 0.3, gain: 0.08})
		e.t, e.step = 0, -1
	case "win":
		e.win()
	}
}

func (e *Engine) add(v voice) {
	if len(e.voices) >= maxVoice {
		e.voices = e.voices[1:]
	}
	if v.q == 0 {
		v.q = 0.8
	}
	if v.c0 > 0 {
		v.f.set(v.c0, v.q)
	}
	l, r := pan(v.pan)
	v.gl, v.gr = l*v.gain, r*v.gain
	e.voices = append(e.voices, v)
}

// limiter keeps peaks under 1 smoothly.
func (e *Engine) limiter(l, r float64) (float64, float64) {
	peak := math.Max(math.Abs(l), math.Abs(r))
	want := 1.0
	if peak*e.limit > 0.9 {
		want = 0.9 / peak
	}
	if want < e.limit {
		e.limit = want
	} else {
		e.limit += (want - e.limit) * 0.0005
	}
	return math.Tanh(l * e.limit), math.Tanh(r * e.limit)
}

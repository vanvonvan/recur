// Package ui is the window: input, screens, sound, and the levels between them.
package ui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/vanvonvan/recur/internal/render"
	"github.com/vanvonvan/recur/internal/sim"
	"github.com/vanvonvan/recur/internal/store"
)

// input is one tick of what the player did.
type input struct {
	mx, my    float64
	moved     bool
	click     bool // left button went down
	mouseHeld bool
	held      [numActions]bool
	hit       [numActions]bool
	confirm   bool // Enter
	back      bool // Escape
	up, down  bool // menu navigation
	mute      bool
	full      bool
	pressed   []string
	focused   bool
}

func (in *input) pressedName(n string) bool {
	for _, p := range in.pressed {
		if p == n {
			return true
		}
	}
	return false
}

// Ears plays the sound: the synth, or nothing.
type Ears interface {
	UI(name string)
	World(w *sim.World, me int)
	SetMaster(v float64)
}

type earsOrDeaf struct{ e Ears }

func (d earsOrDeaf) ui(n string) {
	if d.e != nil {
		d.e.UI(n)
	}
}

func (d earsOrDeaf) world(w *sim.World, me int) {
	if d.e != nil {
		d.e.World(w, me)
	}
}

type screen interface {
	update(in *input)
	draw(dst *ebiten.Image)
}

// App is the whole program as Ebitengine sees it.
type App struct {
	st      *store.Store
	r       *render.Renderer
	binds   binds
	ears    earsOrDeaf
	scr     screen
	w, h    int
	lastX   float64
	lastY   float64
	full    bool
	quit    bool
	saveErr string
}

// NewApp opens the game. st holds settings and progress; ears plays the
// sound, or is nil for silence. startErr, if any, is shown on the title.
func NewApp(st *store.Store, ears Ears, startErr error) *App {
	ebiten.SetWindowTitle("Recur")
	w, h := 1440, 900
	if st.Width > 0 && st.Height > 0 {
		w, h = st.Width, st.Height
	}
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowSizeLimits(960, 600, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)
	a := newApp(st, ears)
	if startErr != nil {
		a.saveErr = startErr.Error()
	}
	a.full = st.Fullscreen
	ebiten.SetFullscreen(a.full)
	return a
}

func newApp(st *store.Store, ears Ears) *App {
	a := &App{st: st, r: render.New(), binds: loadBinds(st.Controls), ears: earsOrDeaf{ears}, w: 1440, h: 900}
	a.toSelect()
	return a
}

func (a *App) save() {
	if err := a.st.Save(); err != nil {
		a.saveErr = "Your progress couldn't be saved: " + err.Error()
	}
}

func (a *App) startLevel(i int) {
	a.st.Last = levelID(i)
	a.scr = newPlay(a, i)
}

func (a *App) toSelect() { a.scr = newSelect(a) }

// cursor is where the mouse is, in screen pixels: LayoutF gives every
// device pixel, and so does the cursor. Tests replace it.
var cursor = ebiten.CursorPositionF

func (a *App) read() *input {
	mx, my := cursor()
	in := &input{mx: mx, my: my, moved: mx != a.lastX || my != a.lastY,
		click:     inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		mouseHeld: ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
		confirm:   inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter),
		back:      inpututil.IsKeyJustPressed(ebiten.KeyEscape),
		up:        inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) || inpututil.IsKeyJustPressed(ebiten.KeyW),
		down:      inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) || inpututil.IsKeyJustPressed(ebiten.KeyS),
		mute:      inpututil.IsKeyJustPressed(ebiten.KeyM),
		full: inpututil.IsKeyJustPressed(ebiten.KeyF11) ||
			ebiten.IsKeyPressed(ebiten.KeyMeta) && ebiten.IsKeyPressed(ebiten.KeyControl) && inpututil.IsKeyJustPressed(ebiten.KeyF),
		pressed: justPressedNames(),
		focused: ebiten.IsFocused(),
	}
	for act := range numActions {
		in.held[act] = a.binds.held(act)
		in.hit[act] = a.binds.hit(act)
	}
	a.lastX, a.lastY = mx, my
	return in
}

// Update reads the keys and plays one tick.
func (a *App) Update() error {
	if ebiten.IsWindowBeingClosed() || ebiten.IsKeyPressed(ebiten.KeyMeta) && inpututil.IsKeyJustPressed(ebiten.KeyQ) {
		a.close()
		return ebiten.Termination
	}
	if full := ebiten.IsFullscreen(); full != a.full {
		a.full = full
		a.st.Fullscreen = full
		a.save()
	}
	in := a.read()
	if in.full {
		a.full = !a.full
		a.st.Fullscreen = a.full
		ebiten.SetFullscreen(a.full)
		a.save()
	}
	a.scr.update(in)
	if a.quit {
		a.close()
		return ebiten.Termination
	}
	return nil
}

func (a *App) close() {
	if !a.full {
		a.st.Width, a.st.Height = ebiten.WindowSize()
	}
	a.save()
}

// Draw draws the screen.
func (a *App) Draw(dst *ebiten.Image) {
	a.w, a.h = dst.Bounds().Dx(), dst.Bounds().Dy()
	dst.Fill(render.Ink.C(1))
	a.scr.draw(dst)
}

// LayoutF gives every device pixel, so text and lines are sharp.
func (a *App) LayoutF(w, h float64) (float64, float64) {
	s := ebiten.Monitor().DeviceScaleFactor()
	return w * s, h * s
}

// Layout is not used: LayoutF is.
func (a *App) Layout(int, int) (int, int) { panic("LayoutF is used instead") }

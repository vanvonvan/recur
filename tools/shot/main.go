// Command shot runs the real renderer without a visible window and saves
// pictures of the game's screens.
//
//	go run ./tools/shot                          every screen (ui.Stages)
//	go run ./tools/shot -out build/shots fight   one screen
//	go run ./tools/shot -w 2880 -h 1800 fight    at Retina size
//	go run ./tools/shot -perf fight              time a frame
//	go run ./tools/shot -out assets art:icon     the icon (also banner, social-preview)
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/ui"
)

type host struct {
	out  string
	w, h int
	perf bool
	only []string
	done bool
}

func (h *host) Update() error {
	if h.done {
		return ebiten.Termination
	}
	h.done = true
	for _, name := range h.only {
		if strings.HasPrefix(name, "art:") {
			w, ht := h.w, h.h
			switch name[4:] {
			case "icon":
				w, ht = 1024, 1024
			case "banner":
				w, ht = 1600, 500
			case "social-preview":
				w, ht = 1280, 640
			}
			img := ebiten.NewImage(w, ht)
			ui.PaintArt(name[4:], img)
			h.save(img, name[4:])
			continue
		}
		img := ebiten.NewImage(h.w, h.h)
		if h.perf {
			draw, err := ui.StageDrawer(name, h.w, h.h)
			if err != nil {
				log.Fatal(err)
			}
			px := make([]byte, 4)
			sync := func() { img.SubImage(image.Rect(0, 0, 1, 1)).(*ebiten.Image).ReadPixels(px) }
			draw(img)
			sync()
			const n = 40
			start := time.Now()
			for range n {
				draw(img)
			}
			cpu := time.Since(start)
			sync()
			log.Printf("%s at %dx%d: %.2f ms a frame (CPU %.2f)", name, h.w, h.h,
				float64(time.Since(start).Microseconds())/1000/n, float64(cpu.Microseconds())/1000/n)
			continue
		}
		if err := ui.Stage(name, img); err != nil {
			log.Fatal(err)
		}
		h.save(img, name)
		img.Deallocate()
	}
	return ebiten.Termination
}

func (h *host) save(img *ebiten.Image, name string) {
	pix := image.NewRGBA(img.Bounds())
	img.ReadPixels(pix.Pix)
	path := filepath.Join(h.out, name+".png")
	os.MkdirAll(h.out, 0o755)
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, pix); err != nil {
		log.Fatal(err)
	}
}

func (h *host) Draw(*ebiten.Image)          {}
func (h *host) Layout(w, h2 int) (int, int) { return w, h2 }

func main() {
	h := &host{}
	flag.StringVar(&h.out, "out", "build/shots", "folder for the pictures")
	flag.IntVar(&h.w, "w", 1600, "width in pixels")
	flag.IntVar(&h.h, "h", 1000, "height in pixels")
	flag.BoolVar(&h.perf, "perf", false, "time drawing instead of saving pictures")
	flag.Parse()
	h.only = flag.Args()
	if len(h.only) == 0 {
		h.only = ui.Stages
	}
	ebiten.SetWindowVisible(false)
	if err := ebiten.RunGame(h); err != nil {
		log.Fatal(err)
	}
}

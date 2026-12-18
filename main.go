// Recur is an action puzzle about a ten-second loop: each loop you play
// alongside every self you were before, and together you break every core.
package main

import (
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/vanvonvan/recur/internal/store"
	"github.com/vanvonvan/recur/internal/ui"
)

// Version is set by the build.
var Version = "dev"

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Println("Recur", Version)
		return
	}
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
		fmt.Println("Recur: an action puzzle about a ten-second loop.")
		fmt.Println()
		fmt.Println("Run it with no options to play. Everything else is in the game's menus.")
		fmt.Println("  recur --version   show the version")
		return
	}
	var st *store.Store
	var startErr error
	if path, err := store.Path(); err != nil {
		st = store.Fresh("")
		startErr = fmt.Errorf("Recur can't find a place to save your progress, so nothing will be saved this time.")
	} else {
		st, startErr = store.Open(path)
	}
	if err := ebiten.RunGame(ui.NewApp(st, nil, startErr)); err != nil {
		fmt.Fprintln(os.Stderr, "Recur stopped:", err)
		os.Exit(1)
	}
}

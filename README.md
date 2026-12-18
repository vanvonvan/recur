<p align="center">
  <img src="assets/banner.png" alt="Recur" width="100%">
</p>

<p align="center">
  <b>An action puzzle about a ten-second loop. Every self you keep lives those ten seconds again, beside you.</b><br>
  Break every core before the loop runs out. You can't do it alone, but you don't have to: when a loop
  ends, the self who lived it is kept, and in the next loop it does exactly what you did. Five selves at
  once, one of them you, and the past can still be changed.
</p>

<p align="center">
  <img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-e8b04a">
  <img alt="Ebitengine 2.10" src="https://img.shields.io/badge/Ebitengine-2.10-3ac0e8">
  <img alt="macOS and Linux" src="https://img.shields.io/badge/macOS%20%7C%20Linux-ready%20to%20run-8a5cf0">
  <img alt="No image or audio files in the game" src="https://img.shields.io/badge/Image%20%26%20audio%20files-none-0b1220">
  <img alt="License GPL-2.0-or-later" src="https://img.shields.io/badge/License-GPL--2.0--or--later-blue">
</p>

---

## The loop

<p align="center">
  <img src="assets/at-3-3-150.png" alt="Level 3-3, Decoy: five turrets fire on a cyan Lure while a green Ward holds its shield up beside it, and you, in gold, run between the cores behind their backs; the loop's clock ring fills around the room" width="100%">
</p>

<p align="center">
  <img src="assets/at-4-3-200.png" alt="Level 4-3, The Vault: four selves at work; a lure leads the sentinel away, a blade has broken the first core, and behind the door a red beam sweeps the vault" width="49%">
  <img src="assets/fall.png" alt="Your self caught by a hunter: the screen's edges burn red and the words say what happened and what to do" width="49%">
  <img src="assets/rewind.png" alt="The rewind: the world runs backward to the start, rippling, before the next loop" width="49%">
  <img src="assets/win.png" alt="Every core broken: three stars, the number of selves and the time, and your best" width="49%">
  <img src="assets/levels.png" alt="The level select: four sectors, Echo, Ward, Lure and Pulse, with stars on every level and the last sector still locked" width="49%">
  <img src="assets/intro.png" alt="A level's card: what is new here, in plain words, the roles on offer and the par" width="49%">
</p>

<p align="center">
  <sub>Taken by <code>tools/shot</code>, which plays the real game without a window.</sub>
</p>

## Features

- 🔁 **Ten seconds, again and again.** Each level is one loop. When it ends, keep the self who lived it:
  next loop it repeats your every key and click while you play alongside, and the loop after that there
  are three of you.
- 🕰️ **The past can change.** Kept selves repeat your keys, not their fate. Kill the turret that shot one
  and it lives; stand on the plate that opens its door and it gets through; walk into its path and it may
  fall. Every change is announced where it happens: *1 SAVED*, *2 FELL*.
- 🗡️ **Four roles.** A **Blade** dashes through cores, turrets and hunters and can't be hurt mid-dash. A
  **Ward** raises a shield that stops shots and beams for anyone behind it. A **Lure** drops a beacon that
  hunters and turrets go for first. A **Pulse** stuns everything nearby. Choose a role for each self.
- 🎯 **Foes that say what they're doing.** Turrets aim a line before they fire, and lead you; hunters chase
  what they see; sentinels are armoured in front; beams sweep the room; mirrors throw shots back. Each one
  says in plain words over its head who it is after, and before every loop everything in the room is named.
- ⭐ **Seventeen levels in four sectors**, each solved by a scripted player in the tests. Clear a level for
  one star, use no more than its par of selves for two, and be quick as well for three. Stars open the next
  sectors.
- 🎞️ **Watch the take.** After a win, see every self of the winning loop together at half speed.
- 🎵 **Music that keeps time with the loop.** Sixteen beats, four bars, the same every loop, and each self
  alive adds a layer: you hear your past selves, and you hear one fall. Every sound is synthesised live.
- 💥 **Falling is loud.** Your own fall stops time for a moment, burns the screen's edges red and says what
  got you, so you know what to fix next loop.
- 🧭 **A coach, help with a plan for winning, and rebindable controls.** Every action takes two keys or
  mouse buttons of your choice, saved, with a reset.
- 🖥️ **Sharp at any size**, from a small window to full screen on a Retina display.

## Download

Get the file for your computer from the [latest release](https://github.com/vanvonvan/recur/releases/latest).
There is nothing else to install.

| Computer | File |
|---|---|
| Mac, Apple Silicon or Intel, macOS 13 or newer | `Recur-…-macos.zip` |
| Linux, most PCs | `Recur-…-linux-x86_64.tar.gz` |
| Linux on ARM | `Recur-…-linux-arm64.tar.gz` |

**On a Mac**

1. Double-click the zip, and drag **Recur** to your Applications folder.
2. Open it. The first time, macOS says it can't check the app, because it isn't registered with Apple.
   Click **Done**.
3. Open **System Settings → Privacy & Security**, scroll down, and click **Open Anyway** next to Recur.
   You only do this once.

**On Linux**

```sh
tar xzf Recur-*-linux-*.tar.gz
cd Recur-*-linux-*/
./recur
```

Recur needs a desktop with OpenGL. Without working sound it plays silently.

<sub>Tested on an Apple Silicon Mac, with the Intel version started through Rosetta, and on Debian in a virtual machine without a graphics card: the ARM version natively and the x86-64 version under emulation, each started, played into a loop with keys, paused, muted and closed, with the settings saved.</sub>

## Build it yourself

You need [Go](https://go.dev/dl) 1.27 or newer and `make`. On a Mac, `brew install go` and
`xcode-select --install` provide them.

```sh
git clone https://github.com/vanvonvan/recur.git
cd recur

make run                              # play without installing
make install                          # put Recur.app in /Applications (macOS)
make install APPDIR=~/Applications    # or somewhere else
```

To update, run `git pull` and `make install` again. Your settings and progress are kept.

## How to play

A loop is ten seconds. Break every **core** (the violet diamonds) before it ends.

1. **Choose a role** for this self (1 to 4, or click a card), then **move** to start the loop.
2. **Act** with the left mouse button or Space: a Blade dashes toward the cursor, a Ward holds up its
   shield, a Lure drops its beacon, a Pulse charges and stuns.
3. When the loop ends, the world **rewinds** and this self is kept. Press **E** to end a loop early.
4. Play the next self alongside the ones you kept. **R** retakes the loop you're in; **Backspace** forgets
   the last kept self.

A good plan: look the room over first, give each self one job (*break the left core*, *stand on the
plate*, *lure the hunters away*), and when a kept self falls, use the next one to make that moment safe.
Twin cores must all break within a second of each other, so they need selves working together.

| Key | |
|---|---|
| W A S D or arrows | Move |
| Mouse | Aim |
| Left click or Space | Act |
| 1 2 3 4, or click | Choose a role before the loop |
| E or Tab | End the loop now and keep this self |
| R | Retake this loop |
| Backspace or Z | Drop the last kept self |
| Esc or P | Pause |
| M | Mute |
| F11 or Ctrl Cmd F | Full screen |

Every action can be given other keys or mouse buttons, two each, under **Settings → Controls**. Your
choices are saved, and the hints at the bottom of the screen show your keys.

## Uninstall

On a Mac, drag Recur from Applications to the Trash, or run `make uninstall`. On Linux, delete the folder.

Your settings and progress stay in `~/Library/Application Support/Recur` on a Mac and `~/.config/Recur`
on Linux. Delete that folder to forget them.

## How it works

**The simulation** (`internal/sim`) knows nothing about the screen. It runs at a fixed 60 ticks a second,
and a loop is 600 ticks. Each self is a list of inputs, one per tick; kept selves are replayed from their
inputs into a fresh world every loop, so the world they meet can differ from the one they lived, and their
fate with it. Everything is deterministic: the same inputs make the same loop, bit for bit, which the
tests check. Foes are small state machines with line-of-sight tests against the grid; shots step in
sub-ticks so a fast shot can't pass through a shield.

**The levels** (`internal/levels`) are drawn on a 32 × 20 grid of characters. Each has a scripted
solution, a set of "pilots" that steer selves with waypoints, and the tests play every one to check it
wins with three stars and that doing nothing loses.

**The picture** (`internal/render`) is drawn by Kage shaders: a glass floor with the loop's clock etched
into it, lights that catch on the walls and reflect in the floor, a bloom chain, and a lens pass that
parts colours toward the edges, ripples on the rewind and burns red when you fall. A 2880 × 1800 frame
takes about 8 ms on an Apple Silicon Mac.

**What you hear** (`internal/sound`) is a small synthesiser. The music is written for the loop, sixteen
beats at 96 a minute in D minor, and keeps time with the simulation's clock; each self alive adds a layer.

Recur doesn't use the network. Its settings and progress are one JSON file.

## Development

```sh
make test         # the simulation, every level's solution, saving, the sound and every screen
make e2e          # start the finished game, play it with real keys, look at it and listen to it
make check        # formatting, vet, and the tests with the race detector
make dist         # make the downloads for a release (on macOS)
make screenshot   # take the README's pictures again
make art          # paint the icon, banner and social preview
```

`go run ./tools/levels` plays every level's solution and says how each self fared. `go run ./tools/shot`
draws every screen into `build/shots`; `go run ./tools/shot at-2-4-300` shows level 2-4's solution at
tick 300, and `-perf` times a frame. The tests never touch your progress. Set `RECUR_DATA` to a folder to
make the game keep its file there.

## Project layout

```
main.go              starts the game
internal/sim         the loop: selves, roles, foes, shots, doors, sessions, replay, pilots
internal/levels      the seventeen levels, their sectors and their solutions
internal/render      the shaders and the arena's drawing
internal/sound       the synthesiser and the loop's music
internal/speaker     sends the sound to the speakers, and stays quiet without them
internal/store       settings, controls and progress
internal/ui          the screens, menus, HUD, controls, and the icon and banner
tools/               screenshots and art, the level checker, and the end-to-end test
packaging/           scripts that make the Mac app and the downloads
assets/              README art and the app icon
```

## License

GPL-2.0-or-later. See [LICENSE](LICENSE). The font, Chakra Petch, is under the SIL Open Font License,
included in `internal/ui/fonts`.

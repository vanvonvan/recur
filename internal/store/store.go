// Package store keeps Sigil's settings, codex, records and the run in
// progress in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/vanvonvan/recur/internal/rules"
)

// Daily is the best try at a day's page.
type Daily struct {
	Score int  `json:"score"`
	Won   bool `json:"won"`
	Tries int  `json:"tries"`
}

// Data is everything that is saved.
type Data struct {
	Version    int                 `json:"version"`
	Volume     float64             `json:"volume"` // 0 to 1
	Muted      bool                `json:"muted"`
	NoMusic    bool                `json:"noMusic"`
	Calm       bool                `json:"calm"` // fewer flashes
	NoHints    bool                `json:"noHints"`
	Fullscreen bool                `json:"fullscreen"`
	Width      int                 `json:"width,omitempty"`
	Height     int                 `json:"height,omitempty"`
	SeenHelp   bool                `json:"seenHelp"`
	Controls   map[string][]string `json:"controls,omitempty"`

	Known [rules.NumSigils]bool `json:"known"` // the codex
	Run   *rules.Run            `json:"run,omitempty"`

	Runs      int              `json:"runs"`
	Wins      int              `json:"wins"`
	Best      int              `json:"best"` // best score
	BestFloor int              `json:"bestFloor"`
	Days      map[string]Daily `json:"days,omitempty"`
}

const version = 1

// Store is the saved data and where it lives.
type Store struct {
	Data
	path string
}

// Path returns where the file is kept. SIGIL_DATA overrides the folder.
func Path() (string, error) {
	if dir := os.Getenv("SIGIL_DATA"); dir != "" {
		return filepath.Join(dir, "sigil.json"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Sigil", "sigil.json"), nil
}

// Fresh returns a store with default settings that saves to path ("" never saves).
func Fresh(path string) *Store {
	return &Store{path: path, Data: Data{Version: version, Volume: 0.8, Days: map[string]Daily{}}}
}

// Open reads the file. It always returns a usable store. A damaged file is
// set aside, not deleted, and the error says so in plain words.
func Open(path string) (*Store, error) {
	s := Fresh(path)
	if path == "" {
		return s, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		s.path = ""
		return s, fmt.Errorf("Your saved game can't be read, so nothing will be saved this time.")
	}
	if err := json.Unmarshal(raw, &s.Data); err != nil {
		s = Fresh(path)
		if os.Rename(path, path+".damaged") != nil {
			s.path = ""
		}
		return s, fmt.Errorf("Your saved game was damaged, so Sigil is starting fresh. The old file was kept beside the new one.")
	}
	if s.Version > version {
		s.path = ""
		return s, fmt.Errorf("Your saved game is from a newer Sigil. It won't be changed.")
	}
	s.tidy()
	return s, nil
}

// tidy mends anything out of range.
func (s *Store) tidy() {
	s.Version = version
	if !(s.Volume >= 0 && s.Volume <= 1) {
		s.Volume = 0.8
	}
	if s.Width < 0 || s.Height < 0 || s.Width > 20000 || s.Height > 20000 {
		s.Width, s.Height = 0, 0
	}
	if s.Days == nil {
		s.Days = map[string]Daily{}
	}
	if r := s.Run; r != nil && !r.Valid() {
		s.Run = nil
	}
}

// EndRun records a finished run and forgets it.
func (s *Store) EndRun(r *rules.Run) {
	s.Runs++
	if r.Won {
		s.Wins++
	}
	s.Best = max(s.Best, r.Score())
	s.BestFloor = max(s.BestFloor, r.Act*rules.Floors+r.Floor+1)
	for i, k := range r.Known {
		s.Known[i] = s.Known[i] || k
	}
	if r.Daily != "" {
		d := s.Days[r.Daily]
		d.Tries++
		d.Score = max(d.Score, r.Score())
		d.Won = d.Won || r.Won
		s.Days[r.Daily] = d
		for len(s.Days) > 60 {
			first := ""
			for k := range s.Days {
				if first == "" || k < first {
					first = k
				}
			}
			delete(s.Days, first)
		}
	}
	s.Run = nil
}

// Save writes the file. It writes a new file and swaps it in, so a crash
// can't leave half a file behind.
func (s *Store) Save() error {
	if s.path == "" {
		return nil
	}
	raw, err := json.Marshal(s.Data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".new"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Today is the date in the form records use.
func Today(t time.Time) string { return t.Format("2006-01-02") }

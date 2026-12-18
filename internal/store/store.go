// Package store keeps Recur's settings and progress in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Best is the best clear of one level.
type Best struct {
	Stars  int `json:"stars"`
	Selves int `json:"selves"`
	Tick   int `json:"tick"` // when the last core broke
}

// Data is everything that is saved.
type Data struct {
	Version    int                 `json:"version"`
	Volume     float64             `json:"volume"` // 0 to 1
	Muted      bool                `json:"muted"`
	NoMusic    bool                `json:"noMusic"`
	Calm       bool                `json:"calm"` // fewer flashes and shakes
	NoCoach    bool                `json:"noCoach"`
	Fullscreen bool                `json:"fullscreen"`
	Width      int                 `json:"width,omitempty"`
	Height     int                 `json:"height,omitempty"`
	SeenHelp   bool                `json:"seenHelp"`
	Controls   map[string][]string `json:"controls,omitempty"`
	Levels     map[string]Best     `json:"levels,omitempty"`
	Last       string              `json:"last,omitempty"` // the level played last
}

const version = 1

// Store is the saved data and where it lives.
type Store struct {
	Data
	path string
}

// Path returns where the file is kept. RECUR_DATA overrides the folder.
func Path() (string, error) {
	if dir := os.Getenv("RECUR_DATA"); dir != "" {
		return filepath.Join(dir, "recur.json"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Recur", "recur.json"), nil
}

// Fresh returns a store with default settings that saves to path ("" never saves).
func Fresh(path string) *Store {
	return &Store{path: path, Data: Data{Version: version, Volume: 0.8, Levels: map[string]Best{}}}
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
		return s, fmt.Errorf("Your saved progress can't be read, so nothing will be saved this time.")
	}
	if err := json.Unmarshal(raw, &s.Data); err != nil {
		s = Fresh(path)
		if os.Rename(path, path+".damaged") != nil {
			s.path = ""
		}
		return s, fmt.Errorf("Your saved progress was damaged, so Recur is starting fresh. The old file was kept beside the new one.")
	}
	if s.Version > version {
		s.path = ""
		return s, fmt.Errorf("Your saved progress is from a newer Recur. It won't be changed.")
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
	if s.Levels == nil {
		s.Levels = map[string]Best{}
	}
	for id, b := range s.Levels {
		if b.Stars < 1 || b.Stars > 3 || b.Selves < 1 || b.Tick < 0 {
			delete(s.Levels, id)
		}
	}
}

// Record keeps a clear if it beats the best one, and reports whether it did.
func (s *Store) Record(id string, b Best) bool {
	old, ok := s.Levels[id]
	better := !ok || b.Stars > old.Stars ||
		b.Stars == old.Stars && (b.Selves < old.Selves || b.Selves == old.Selves && b.Tick < old.Tick)
	if better {
		s.Levels[id] = b
	}
	return better
}

// Stars is the number of stars won over all levels.
func (s *Store) Stars() int {
	n := 0
	for _, b := range s.Levels {
		n += b.Stars
	}
	return n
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

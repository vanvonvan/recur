package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "recur.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Volume = 0.3
	s.Controls = map[string][]string{"act": {"Space"}}
	s.Record("1-1", Best{Stars: 2, Selves: 2, Tick: 300})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Volume != 0.3 || s2.Levels["1-1"].Stars != 2 || s2.Controls["act"][0] != "Space" {
		t.Fatalf("got %+v", s2.Data)
	}
}

func TestRecordKeepsTheBest(t *testing.T) {
	s := Fresh("")
	if !s.Record("a", Best{Stars: 1, Selves: 3, Tick: 500}) {
		t.Fatal("first clear not kept")
	}
	if s.Record("a", Best{Stars: 1, Selves: 3, Tick: 600}) {
		t.Fatal("slower clear kept")
	}
	if !s.Record("a", Best{Stars: 1, Selves: 2, Tick: 600}) {
		t.Fatal("fewer selves not kept")
	}
	if !s.Record("a", Best{Stars: 3, Selves: 2, Tick: 100}) {
		t.Fatal("more stars not kept")
	}
	if s.Record("a", Best{Stars: 2, Selves: 1, Tick: 50}) {
		t.Fatal("fewer stars kept")
	}
	s.Record("b", Best{Stars: 2, Selves: 1, Tick: 50})
	if s.Stars() != 5 {
		t.Fatalf("stars %d", s.Stars())
	}
}

func TestDamagedFileIsSetAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recur.json")
	os.WriteFile(path, []byte("{nope"), 0o644)
	s, err := Open(path)
	if err == nil || s == nil {
		t.Fatal("no error for a damaged file")
	}
	if _, err := os.Stat(path + ".damaged"); err != nil {
		t.Fatal("damaged file not kept")
	}
}

func TestTidyMendsNonsense(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recur.json")
	os.WriteFile(path, []byte(`{"version":1,"volume":7,"width":-3,"levels":{"x":{"stars":9,"selves":1}}}`), 0o644)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Volume != 0.8 || s.Width != 0 || len(s.Levels) != 0 {
		t.Fatalf("not mended: %+v", s.Data)
	}
}

func TestNewerFileIsLeftAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recur.json")
	os.WriteFile(path, []byte(`{"version":99}`), 0o644)
	s, err := Open(path)
	if err == nil || s.path != "" {
		t.Fatal("newer file would be overwritten")
	}
}

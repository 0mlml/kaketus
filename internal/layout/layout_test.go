package layout

import (
	"io"
	"log/slog"
	"testing"
)

func TestBuiltinsValid(t *testing.T) {
	ids := map[string]bool{}
	for _, l := range Builtins() {
		if ids[l.ID] {
			t.Errorf("duplicate builtin %s", l.ID)
		}
		ids[l.ID] = true
	}
	if !ids[DefaultID] {
		t.Fatalf("default layout %q missing", DefaultID)
	}
}

func TestValidateRejects(t *testing.T) {
	base := func() *Layout {
		return &Layout{ID: "x", Name: "X", Controls: []Control{
			{ID: "a", Type: TypeButton, Binding: "a", X: 0.5, Y: 0.5, W: 0.2, H: 0.2},
		}}
	}
	cases := map[string]func(l *Layout){
		"bad id":        func(l *Layout) { l.ID = "Bad ID" },
		"no name":       func(l *Layout) { l.Name = "" },
		"bad profile":   func(l *Layout) { l.Profile = "nope" },
		"bad binding":   func(l *Layout) { l.Controls[0].Binding = "lstick" },
		"stick binding": func(l *Layout) { l.Controls[0].Type = TypeStick },
		"out of bounds": func(l *Layout) { l.Controls[0].X = 1.2 },
		"tiny":          func(l *Layout) { l.Controls[0].W = 0.001 },
		"bad color":     func(l *Layout) { l.Controls[0].Color = "red" },
		"dup": func(l *Layout) {
			l.Controls = append(l.Controls, l.Controls[0])
		},
	}
	if err := base().Validate(); err != nil {
		t.Fatalf("base invalid: %v", err)
	}
	for name, mut := range cases {
		l := base()
		mut(l)
		if err := l.Validate(); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestStore(t *testing.T) {
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s, err := Open(dir, log)
	if err != nil {
		t.Fatal(err)
	}
	var notified []string
	s.Subscribe(func(id string) { notified = append(notified, id) })

	full, _ := s.Get("full")
	if _, err := s.Save(full); err != ErrBuiltin {
		t.Fatalf("saving builtin: %v", err)
	}
	full.ID = s.NewID("My Game!")
	if full.ID != "my-game" {
		t.Fatalf("NewID = %q", full.ID)
	}
	saved, err := s.Save(full)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Version != 1 || saved.Builtin {
		t.Fatalf("saved = v%d builtin=%v", saved.Version, saved.Builtin)
	}
	saved, _ = s.Save(saved)
	if saved.Version != 2 {
		t.Fatalf("version not bumped: %d", saved.Version)
	}
	if s.NewID("my game") != "my-game-2" {
		t.Fatal("NewID collision not handled")
	}

	s2, err := Open(dir, log)
	if err != nil {
		t.Fatal(err)
	}
	if l, ok := s2.Get("my-game"); !ok || l.Version != 2 {
		t.Fatal("layout not persisted")
	}
	if err := s2.Delete("my-game"); err != nil {
		t.Fatal(err)
	}
	if s2.Exists("my-game") {
		t.Fatal("not deleted")
	}
	if len(notified) != 2 {
		t.Fatalf("notified = %v", notified)
	}
}

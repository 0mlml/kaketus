package layout

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/0mlml/kaketus/internal/fsutil"
)

var (
	ErrNotFound = errors.New("layout not found")
	ErrBuiltin  = errors.New("built-in layouts are read-only; duplicate it first")
)

// Store holds the built-in layouts plus user layouts saved as JSON files in
// a directory.
type Store struct {
	dir string
	log *slog.Logger

	mu       sync.RWMutex
	builtins []*Layout
	user     map[string]*Layout
	subs     []func(id string)
}

// Open loads every *.json layout in dir, creating dir if needed. Files that
// fail validation are skipped with a warning.
func Open(dir string, log *slog.Logger) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, log: log, builtins: Builtins(), user: map[string]*Layout{}}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		var l Layout
		if err := fsutil.ReadJSON(f, &l); err != nil {
			log.Warn("skipping unreadable layout", "file", f, "err", err)
			continue
		}
		l.Builtin = false
		if err := l.Validate(); err != nil {
			log.Warn("skipping invalid layout", "file", f, "err", err)
			continue
		}
		if s.builtin(l.ID) != nil {
			log.Warn("skipping layout that shadows a built-in", "file", f, "id", l.ID)
			continue
		}
		s.user[l.ID] = &l
	}
	return s, nil
}

func (s *Store) builtin(id string) *Layout {
	for _, l := range s.builtins {
		if l.ID == id {
			return l
		}
	}
	return nil
}

// Subscribe registers fn to be called (without locks held) with the ID of
// every layout that is saved or deleted.
func (s *Store) Subscribe(fn func(id string)) {
	s.mu.Lock()
	s.subs = append(s.subs, fn)
	s.mu.Unlock()
}

func (s *Store) notify(id string) {
	s.mu.RLock()
	subs := append([]func(string){}, s.subs...)
	s.mu.RUnlock()
	for _, fn := range subs {
		fn(id)
	}
}

// List returns all layouts: built-ins first, then user layouts by name.
func (s *Store) List() []*Layout {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Layout, 0, len(s.builtins)+len(s.user))
	for _, l := range s.builtins {
		out = append(out, l.Clone())
	}
	var user []*Layout
	for _, l := range s.user {
		user = append(user, l.Clone())
	}
	sort.Slice(user, func(i, j int) bool {
		return strings.ToLower(user[i].Name) < strings.ToLower(user[j].Name)
	})
	return append(out, user...)
}

// Get returns a copy of the layout with id.
func (s *Store) Get(id string) (*Layout, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if l := s.builtin(id); l != nil {
		return l.Clone(), true
	}
	if l, ok := s.user[id]; ok {
		return l.Clone(), true
	}
	return nil, false
}

// Exists reports whether id names a layout.
func (s *Store) Exists(id string) bool {
	_, ok := s.Get(id)
	return ok
}

// Save validates and stores l, bumping its version. It returns the stored copy.
func (s *Store) Save(l *Layout) (*Layout, error) {
	l = l.Clone()
	l.Builtin = false
	if err := l.Validate(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.builtin(l.ID) != nil {
		s.mu.Unlock()
		return nil, ErrBuiltin
	}
	l.Version = 1
	if old, ok := s.user[l.ID]; ok {
		l.Version = old.Version + 1
	}
	l.UpdatedAt = time.Now().UTC().Truncate(time.Second)
	if err := fsutil.WriteJSON(s.path(l.ID), l); err != nil {
		s.mu.Unlock()
		return nil, fmt.Errorf("save layout: %w", err)
	}
	s.user[l.ID] = l
	s.mu.Unlock()
	s.notify(l.ID)
	return l.Clone(), nil
}

// Delete removes a user layout.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	if s.builtin(id) != nil {
		s.mu.Unlock()
		return ErrBuiltin
	}
	if _, ok := s.user[id]; !ok {
		s.mu.Unlock()
		return ErrNotFound
	}
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.mu.Unlock()
		return err
	}
	delete(s.user, id)
	s.mu.Unlock()
	s.notify(id)
	return nil
}

// NewID derives an unused layout ID from a display name.
func (s *Store) NewID(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "layout"
	}
	id := base
	for i := 2; s.Exists(id); i++ {
		id = fmt.Sprintf("%s-%d", base, i)
	}
	return id
}

func (s *Store) path(id string) string { return filepath.Join(s.dir, id+".json") }

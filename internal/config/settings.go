package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sync"

	"github.com/0mlml/kaketus/internal/fsutil"
)

// Settings are runtime options editable from the admin page. They are saved
// to settings.json in the data directory.
type Settings struct {
	ActiveLayout string `json:"activeLayout"`
	JoinLocked   bool   `json:"joinLocked"`
	MaxPlayers   int    `json:"maxPlayers"`
	PIN          string `json:"pin"`
	// JoinURL overrides the auto-detected address phones are told to open.
	// Empty means auto (or KAKETUS_PUBLIC_URL).
	JoinURL string `json:"joinUrl,omitempty"`
}

// Pinned lists settings fixed by the environment.
type Pinned struct {
	PIN        bool `json:"pin"`
	MaxPlayers bool `json:"maxPlayers"`
	JoinURL    bool `json:"joinUrl"`
}

// ErrPinned is returned when changing a setting fixed by the environment.
var ErrPinned = errors.New("this setting is fixed by an environment variable")

// SettingsStore persists Settings.
type SettingsStore struct {
	path   string
	cfg    *Config
	mu     sync.RWMutex
	s      Settings
	pinned Pinned
	subs   []func(Settings)
}

// OpenSettings loads settings.json from cfg.DataDir, filling defaults and
// applying values pinned by the environment.
func OpenSettings(cfg *Config, defaultLayout string) (*SettingsStore, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		return nil, err
	}
	st := &SettingsStore{path: filepath.Join(cfg.DataDir, "settings.json"), cfg: cfg}
	err := fsutil.ReadJSON(st.path, &st.s)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	if st.s.ActiveLayout == "" {
		st.s.ActiveLayout = defaultLayout
		if cfg.DefaultLayout != "" {
			st.s.ActiveLayout = cfg.DefaultLayout
		}
	}
	if st.s.MaxPlayers < 1 || st.s.MaxPlayers > MaxPlayersLimit {
		st.s.MaxPlayers = DefaultMaxPlayers
	}
	if !ValidPIN(st.s.PIN) {
		st.s.PIN = RandomPIN()
	}
	if cfg.PIN != "" {
		st.s.PIN, st.pinned.PIN = cfg.PIN, true
	}
	if cfg.MaxPlayers != 0 {
		st.s.MaxPlayers, st.pinned.MaxPlayers = cfg.MaxPlayers, true
	}
	st.pinned.JoinURL = cfg.PublicURL != ""
	return st, fsutil.WriteJSON(st.path, st.s)
}

// Get returns the current settings.
func (st *SettingsStore) Get() Settings {
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.s
}

// Pinned reports which settings the environment fixes.
func (st *SettingsStore) Pinned() Pinned { return st.pinned }

// Subscribe registers fn to run (without locks held) after every change.
func (st *SettingsStore) Subscribe(fn func(Settings)) {
	st.mu.Lock()
	st.subs = append(st.subs, fn)
	st.mu.Unlock()
}

// Update applies fn to a copy of the settings, validates and saves it.
func (st *SettingsStore) Update(fn func(*Settings) error) (Settings, error) {
	st.mu.Lock()
	next := st.s
	if err := fn(&next); err != nil {
		st.mu.Unlock()
		return st.s, err
	}
	switch {
	case next.PIN != st.s.PIN && st.pinned.PIN,
		next.MaxPlayers != st.s.MaxPlayers && st.pinned.MaxPlayers,
		next.JoinURL != st.s.JoinURL && st.pinned.JoinURL:
		st.mu.Unlock()
		return st.s, ErrPinned
	case !ValidPIN(next.PIN):
		st.mu.Unlock()
		return st.s, errors.New("PIN must be 4-8 digits")
	case next.MaxPlayers < 1 || next.MaxPlayers > MaxPlayersLimit:
		st.mu.Unlock()
		return st.s, fmt.Errorf("max players must be 1-%d", MaxPlayersLimit)
	}
	if err := fsutil.WriteJSON(st.path, next); err != nil {
		st.mu.Unlock()
		return st.s, err
	}
	st.s = next
	subs := append([]func(Settings){}, st.subs...)
	st.mu.Unlock()
	for _, f := range subs {
		f(next)
	}
	return next, nil
}

// RandomPIN returns a random 4-digit PIN.
func RandomPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%04d", n.Int64())
}

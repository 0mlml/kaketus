// Package config loads boot-time configuration from the environment (and an
// optional .env file) and persists runtime settings changed from the admin
// page.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config is the boot-time configuration. Every field maps to a KAKETUS_*
// environment variable; see .env.example.
type Config struct {
	Listen              string        // KAKETUS_LISTEN
	DataDir             string        // KAKETUS_DATA_DIR
	Driver              string        // KAKETUS_DRIVER: auto | uinput | vigem | fake
	PublicURL           string        // KAKETUS_PUBLIC_URL
	AdminPassword       string        // KAKETUS_ADMIN_PASSWORD
	AdminLocalOnly      bool          // KAKETUS_ADMIN_LOCAL_ONLY
	AdminTrustLocalhost bool          // KAKETUS_ADMIN_TRUST_LOCALHOST
	DefaultLayout       string        // KAKETUS_DEFAULT_LAYOUT (first run only)
	ReconnectGrace      time.Duration // KAKETUS_RECONNECT_GRACE
	TLSCert, TLSKey     string        // KAKETUS_TLS_CERT, KAKETUS_TLS_KEY
	LogLevel            slog.Level    // KAKETUS_LOG_LEVEL

	// Pinned runtime settings. When set in the environment they override the
	// saved settings and cannot be changed from the admin page.
	PIN        string // KAKETUS_PIN
	MaxPlayers int    // KAKETUS_MAX_PLAYERS (0 = not pinned)
}

// Hard limits.
const (
	MaxPlayersLimit   = 16
	DefaultMaxPlayers = 8
)

// Load reads envFile (if it exists; a missing file is not an error) and then
// the process environment. Variables already set in the environment win over
// the file.
func Load(envFile string) (*Config, error) {
	if envFile != "" {
		if err := godotenv.Load(envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read %s: %w", envFile, err)
		}
	}
	c := &Config{
		Listen:              env("KAKETUS_LISTEN", ":8080"),
		DataDir:             env("KAKETUS_DATA_DIR", defaultDataDir()),
		Driver:              env("KAKETUS_DRIVER", "auto"),
		PublicURL:           strings.TrimRight(env("KAKETUS_PUBLIC_URL", ""), "/"),
		AdminPassword:       env("KAKETUS_ADMIN_PASSWORD", ""),
		DefaultLayout:       env("KAKETUS_DEFAULT_LAYOUT", ""),
		TLSCert:             env("KAKETUS_TLS_CERT", ""),
		TLSKey:              env("KAKETUS_TLS_KEY", ""),
		PIN:                 env("KAKETUS_PIN", ""),
		AdminLocalOnly:      true,
		AdminTrustLocalhost: true,
		ReconnectGrace:      60 * time.Second,
	}
	var errs []error
	parseBool := func(key string, dst *bool) {
		if v := os.Getenv(key); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", key, err))
			}
			*dst = b
		}
	}
	parseBool("KAKETUS_ADMIN_LOCAL_ONLY", &c.AdminLocalOnly)
	parseBool("KAKETUS_ADMIN_TRUST_LOCALHOST", &c.AdminTrustLocalhost)
	if v := os.Getenv("KAKETUS_RECONNECT_GRACE"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			errs = append(errs, fmt.Errorf("KAKETUS_RECONNECT_GRACE: invalid duration %q", v))
		}
		c.ReconnectGrace = d
	}
	if v := os.Getenv("KAKETUS_MAX_PLAYERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxPlayersLimit {
			errs = append(errs, fmt.Errorf("KAKETUS_MAX_PLAYERS: must be 1-%d", MaxPlayersLimit))
		}
		c.MaxPlayers = n
	}
	if v := os.Getenv("KAKETUS_LOG_LEVEL"); v != "" {
		if err := c.LogLevel.UnmarshalText([]byte(v)); err != nil {
			errs = append(errs, fmt.Errorf("KAKETUS_LOG_LEVEL: %w", err))
		}
	}
	if c.PIN != "" && !ValidPIN(c.PIN) {
		errs = append(errs, errors.New("KAKETUS_PIN: must be 4-8 digits"))
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		errs = append(errs, errors.New("KAKETUS_TLS_CERT and KAKETUS_TLS_KEY must be set together"))
	}
	switch c.Driver {
	case "auto", "uinput", "vigem", "fake":
	default:
		errs = append(errs, fmt.Errorf("KAKETUS_DRIVER: unknown driver %q (auto, uinput, vigem, fake)", c.Driver))
	}
	return c, errors.Join(errs...)
}

// TLS reports whether HTTPS is configured.
func (c *Config) TLS() bool { return c.TLSCert != "" }

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// defaultDataDir is %LOCALAPPDATA%\kaketus on Windows and
// $XDG_DATA_HOME/kaketus elsewhere, falling back to ./data.
func defaultDataDir() string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "kaketus")
		}
	} else if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "kaketus")
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".local", "share", "kaketus")
	}
	return "data"
}

// ValidPIN reports whether s is 4-8 ASCII digits.
func ValidPIN(s string) bool {
	if len(s) < 4 || len(s) > 8 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

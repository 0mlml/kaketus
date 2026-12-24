//go:build !linux

package uinput

import (
	"fmt"
	"log/slog"
	"runtime"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// DefaultPath is the uinput device node.
const DefaultPath = "/dev/uinput"

// Driver is unavailable outside Linux.
type Driver struct {
	Path string
	Log  *slog.Logger
}

func (d *Driver) Name() string { return "uinput" }

func (d *Driver) Check() error {
	return fmt.Errorf("%w: uinput is Linux-only (running on %s); use KAKETUS_DRIVER=fake", gamepad.ErrUnavailable, runtime.GOOS)
}

func (d *Driver) Create(*gamepad.Profile, string) (gamepad.Device, error) { return nil, d.Check() }

//go:build !windows

package vigem

import (
	"fmt"
	"log/slog"
	"runtime"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// Driver is unavailable outside Windows.
type Driver struct {
	Log *slog.Logger
}

func (d *Driver) Name() string { return "vigem" }

func (d *Driver) Check() error {
	return fmt.Errorf("%w: ViGEmBus is Windows-only (running on %s)", gamepad.ErrUnavailable, runtime.GOOS)
}

func (d *Driver) Create(*gamepad.Profile, string) (gamepad.Device, error) { return nil, d.Check() }

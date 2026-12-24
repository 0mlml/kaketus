// Package fake provides an in-memory gamepad driver. It is used in tests and
// on hosts without a real backend, so the web side can be developed anywhere.
package fake

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// Driver creates in-memory devices.
type Driver struct {
	Log *slog.Logger // optional; logs device lifecycle when set

	mu      sync.Mutex
	next    int
	devices []*Device
}

func (d *Driver) Name() string { return "fake" }

func (d *Driver) Create(p *gamepad.Profile, name string) (gamepad.Device, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.next++
	dev := &Device{
		ID:      d.next,
		Name:    name,
		Profile: p,
		rumble:  make(chan gamepad.Rumble, 8),
		log:     d.Log,
	}
	d.devices = append(d.devices, dev)
	if d.Log != nil {
		d.Log.Info("fake device created", "id", dev.ID, "name", name, "profile", p.ID)
	}
	return dev, nil
}

// Devices returns every device created so far, including closed ones.
func (d *Driver) Devices() []*Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]*Device(nil), d.devices...)
}

// Open returns the devices that have not been closed.
func (d *Driver) Open() []*Device {
	var out []*Device
	for _, dev := range d.Devices() {
		if !dev.Closed() {
			out = append(out, dev)
		}
	}
	return out
}

// Device is an in-memory virtual controller.
type Device struct {
	ID      int
	Name    string
	Profile *gamepad.Profile

	mu      sync.Mutex
	state   gamepad.State
	applied int
	closed  bool
	rumble  chan gamepad.Rumble
	log     *slog.Logger
}

func (d *Device) Apply(s gamepad.State) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return fmt.Errorf("device %d closed", d.ID)
	}
	d.state = s
	d.applied++
	return nil
}

// State returns the last applied state.
func (d *Device) State() gamepad.State {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state
}

// Applied returns how many times Apply was called.
func (d *Device) Applied() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.applied
}

// Closed reports whether Close was called.
func (d *Device) Closed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}

// SendRumble simulates a game requesting force feedback.
func (d *Device) SendRumble(r gamepad.Rumble) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.closed {
		select {
		case d.rumble <- r:
		default:
		}
	}
}

func (d *Device) Rumble() <-chan gamepad.Rumble { return d.rumble }

func (d *Device) Info() string { return fmt.Sprintf("fake%d", d.ID) }

func (d *Device) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.closed {
		d.closed = true
		close(d.rumble)
		if d.log != nil {
			d.log.Info("fake device closed", "id", d.ID)
		}
	}
	return nil
}

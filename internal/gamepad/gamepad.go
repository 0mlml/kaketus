// Package gamepad defines the canonical controller state shared by every part
// of kaketus, the device profiles that describe how that state is presented to
// the operating system, and the Driver/Device interfaces that platform
// backends implement.
package gamepad

import (
	"errors"
	"time"
)

// Button is a bit index into State.Buttons. The numbering is part of the wire
// protocol (see internal/protocol and web/src/lib/protocol.ts) and must not be
// reordered.
type Button uint8

const (
	BtnA Button = iota
	BtnB
	BtnX
	BtnY
	BtnLB
	BtnRB
	BtnBack
	BtnStart
	BtnGuide
	BtnLS
	BtnRS
	BtnUp
	BtnDown
	BtnLeft
	BtnRight
	numButtons
)

// AllButtons lists every canonical button in bit order.
var AllButtons = func() []Button {
	out := make([]Button, numButtons)
	for i := range out {
		out[i] = Button(i)
	}
	return out
}()

var buttonNames = [...]string{
	BtnA: "a", BtnB: "b", BtnX: "x", BtnY: "y",
	BtnLB: "lb", BtnRB: "rb",
	BtnBack: "back", BtnStart: "start", BtnGuide: "guide",
	BtnLS: "ls", BtnRS: "rs",
	BtnUp: "up", BtnDown: "down", BtnLeft: "left", BtnRight: "right",
}

// String returns the binding name of the button, e.g. "a" or "start".
func (b Button) String() string {
	if int(b) < len(buttonNames) {
		return buttonNames[b]
	}
	return "unknown"
}

// ButtonByName resolves a binding name such as "a" to its Button.
func ButtonByName(name string) (Button, bool) {
	for i, n := range buttonNames {
		if n == name {
			return Button(i), true
		}
	}
	return 0, false
}

// ButtonMask is the set of all valid button bits.
const ButtonMask uint32 = 1<<numButtons - 1

// State is the complete state of one controller. Phones always send a full
// State, never deltas.
//
// Stick axes use the full int16 range with 0 at rest; positive X is right and
// positive Y is down (the evdev convention). Triggers are 0 (released) to 255.
type State struct {
	Buttons        uint32
	LX, LY, RX, RY int16
	LT, RT         uint8
}

// Pressed reports whether b is held.
func (s State) Pressed(b Button) bool { return s.Buttons&(1<<b) != 0 }

// IsNeutral reports whether nothing is pressed and all axes are at rest.
func (s State) IsNeutral() bool { return s == State{} }

// Sanitize clears undefined button bits.
func (s State) Sanitize() State {
	s.Buttons &= ButtonMask
	return s
}

// Rumble is a force-feedback request coming from a game.
// Strong and Weak are motor magnitudes (0-65535). A zero Rumble means stop.
type Rumble struct {
	Strong, Weak uint16
	Duration     time.Duration
}

// Driver creates virtual devices on the host.
type Driver interface {
	// Name identifies the backend, e.g. "uinput".
	Name() string
	// Create makes a new virtual controller. name is the human-readable
	// device name the OS shows.
	Create(p *Profile, name string) (Device, error)
}

// Device is one virtual controller.
type Device interface {
	// Apply sets the controller to s.
	Apply(s State) error
	// Rumble delivers force-feedback requests from games. It may return nil
	// if the backend does not support rumble. The channel is closed by Close.
	Rumble() <-chan Rumble
	// Info returns a short backend-specific description (e.g. the
	// /sys/devices/virtual/input node name), for display in the admin page.
	Info() string
	// Close removes the device.
	Close() error
}

// ErrUnavailable is returned by drivers that cannot work on this host, e.g.
// because a device node is missing or not writable.
var ErrUnavailable = errors.New("gamepad driver unavailable")

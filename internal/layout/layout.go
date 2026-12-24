// Package layout defines on-screen controller layouts and stores them.
//
// Coordinates are resolution independent: a control's X/Y is its center as a
// fraction of the controller area's width/height, while W/H are fractions of
// the area's *shorter* side, so round buttons stay round on every phone.
package layout

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// Control types.
const (
	TypeButton = "button"
	TypeStick  = "stick"
	TypeDpad   = "dpad"
)

// Orientations.
const (
	Landscape = "landscape"
	Portrait  = "portrait"
	Any       = "any"
)

// Layout is a complete controller screen for one game or genre.
type Layout struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Version increases on every save; clients key their personal
	// customizations by ID and Version.
	Version            int       `json:"version"`
	Profile            string    `json:"profile"`
	Orientation        string    `json:"orientation"`
	AllowCustomization bool      `json:"allowCustomization"`
	Controls           []Control `json:"controls"`
	Builtin            bool      `json:"builtin,omitempty"`
	UpdatedAt          time.Time `json:"updatedAt,omitzero"`
}

// Control is one on-screen element.
type Control struct {
	ID      string  `json:"id"`
	Type    string  `json:"type"`
	Binding string  `json:"binding"`
	Label   string  `json:"label,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	// Shape of buttons: circle, rounded or pill.
	Shape string `json:"shape,omitempty"`
	// Color is a CSS hex color, e.g. "#3fb950".
	Color string `json:"color,omitempty"`
	// StickMode is "fixed" (center is the control's center) or "floating"
	// (center is wherever the finger lands inside the control).
	StickMode string `json:"stickMode,omitempty"`
	// Deadzone is the fraction of stick travel ignored around the center.
	Deadzone float64 `json:"deadzone,omitempty"`
}

// Binding names beyond the canonical buttons.
const (
	BindLT         = "lt"
	BindRT         = "rt"
	BindLeftStick  = "lstick"
	BindRightStick = "rstick"
	BindDpad       = "dpad"
)

// ButtonBindings lists the bindings a button control may use.
func ButtonBindings() []string {
	out := make([]string, 0, len(gamepad.AllButtons)+2)
	for _, b := range gamepad.AllButtons {
		out = append(out, b.String())
	}
	return append(out, BindLT, BindRT)
}

// StickBindings lists the bindings stick and dpad controls may use: an analog
// stick or the four d-pad buttons.
func StickBindings() []string { return []string{BindLeftStick, BindRightStick, BindDpad} }

var (
	idRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// MaxControls bounds the number of controls in a layout.
const MaxControls = 64

// Validate checks l and fills in defaults. It returns a descriptive error for
// the first problem found.
func (l *Layout) Validate() error {
	if !idRe.MatchString(l.ID) {
		return fmt.Errorf("invalid layout id %q (lowercase letters, digits, - and _)", l.ID)
	}
	if l.Name == "" {
		return errors.New("layout name is required")
	}
	if len(l.Name) > 80 || len(l.Description) > 500 {
		return errors.New("layout name or description too long")
	}
	if l.Profile == "" {
		l.Profile = gamepad.DefaultProfile
	}
	if _, ok := gamepad.Profiles[l.Profile]; !ok {
		return fmt.Errorf("unknown device profile %q", l.Profile)
	}
	switch l.Orientation {
	case "":
		l.Orientation = Landscape
	case Landscape, Portrait, Any:
	default:
		return fmt.Errorf("invalid orientation %q", l.Orientation)
	}
	if len(l.Controls) > MaxControls {
		return fmt.Errorf("too many controls (max %d)", MaxControls)
	}
	if l.Controls == nil {
		l.Controls = []Control{}
	}
	seen := map[string]bool{}
	for i := range l.Controls {
		c := &l.Controls[i]
		if err := c.validate(); err != nil {
			return fmt.Errorf("control %d (%s): %w", i+1, c.ID, err)
		}
		if seen[c.ID] {
			return fmt.Errorf("duplicate control id %q", c.ID)
		}
		seen[c.ID] = true
	}
	return nil
}

func (c *Control) validate() error {
	if !idRe.MatchString(c.ID) {
		return fmt.Errorf("invalid control id %q", c.ID)
	}
	switch c.Type {
	case TypeButton:
		if !contains(ButtonBindings(), c.Binding) {
			return fmt.Errorf("invalid button binding %q", c.Binding)
		}
		switch c.Shape {
		case "":
			c.Shape = "circle"
		case "circle", "rounded", "pill":
		default:
			return fmt.Errorf("invalid shape %q", c.Shape)
		}
	case TypeStick, TypeDpad:
		if !contains(StickBindings(), c.Binding) {
			return fmt.Errorf("invalid %s binding %q", c.Type, c.Binding)
		}
		if c.Type == TypeStick {
			switch c.StickMode {
			case "":
				c.StickMode = "fixed"
			case "fixed", "floating":
			default:
				return fmt.Errorf("invalid stick mode %q", c.StickMode)
			}
		}
		if c.Deadzone < 0 || c.Deadzone > 0.6 {
			return errors.New("deadzone must be between 0 and 0.6")
		}
	default:
		return fmt.Errorf("invalid control type %q", c.Type)
	}
	if len(c.Label) > 16 {
		return errors.New("label too long (max 16)")
	}
	if c.Color != "" && !colorRe.MatchString(c.Color) {
		return fmt.Errorf("invalid color %q", c.Color)
	}
	if !in(c.X, 0, 1) || !in(c.Y, 0, 1) {
		return errors.New("position must be within 0..1")
	}
	if !in(c.W, 0.03, 1.5) || !in(c.H, 0.03, 1.5) {
		return errors.New("size must be within 0.03..1.5")
	}
	return nil
}

func in(v, lo, hi float64) bool { return v >= lo && v <= hi }

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Clone returns a deep copy.
func (l *Layout) Clone() *Layout {
	c := *l
	c.Controls = append([]Control(nil), l.Controls...)
	return &c
}

package layout

// DefaultID is the layout used when nothing else is configured.
const DefaultID = "full"

func btn(id, binding, label string, x, y, size float64) Control {
	return Control{ID: id, Type: TypeButton, Binding: binding, Label: label, X: x, Y: y, W: size, H: size, Shape: "circle"}
}

func pill(id, binding, label string, x, y, w, h float64) Control {
	return Control{ID: id, Type: TypeButton, Binding: binding, Label: label, X: x, Y: y, W: w, H: h, Shape: "pill"}
}

func colored(c Control, color string) Control {
	c.Color = color
	return c
}

const (
	green  = "#3fb950"
	red    = "#f85149"
	blue   = "#58a6ff"
	yellow = "#d29922"
)

// Builtins returns the layouts that ship with kaketus. They are read-only;
// the admin page duplicates them to make editable copies.
func Builtins() []*Layout {
	ls := []*Layout{
		{
			ID:                 "full",
			Name:               "Full controller",
			Description:        "Every button of an Xbox-style controller.",
			Profile:            "xbox360",
			Orientation:        Landscape,
			AllowCustomization: true,
			Controls: []Control{
				pill("lb", "lb", "LB", 0.11, 0.08, 0.30, 0.12),
				pill("lt", "lt", "LT", 0.11, 0.22, 0.30, 0.12),
				pill("rb", "rb", "RB", 0.89, 0.08, 0.30, 0.12),
				pill("rt", "rt", "RT", 0.89, 0.22, 0.30, 0.12),
				pill("back", "back", "Back", 0.40, 0.20, 0.18, 0.10),
				pill("start", "start", "Start", 0.60, 0.20, 0.18, 0.10),
				btn("guide", "guide", "⌂", 0.50, 0.36, 0.12),
				{ID: "ls", Type: TypeStick, Binding: BindLeftStick, X: 0.16, Y: 0.62, W: 0.44, H: 0.44, StickMode: "fixed", Deadzone: 0.12},
				{ID: "dpad", Type: TypeDpad, Binding: BindDpad, X: 0.37, Y: 0.76, W: 0.34, H: 0.34},
				{ID: "rs", Type: TypeStick, Binding: BindRightStick, X: 0.63, Y: 0.76, W: 0.34, H: 0.34, StickMode: "fixed", Deadzone: 0.12},
				btn("l3", "ls", "L3", 0.30, 0.46, 0.11),
				btn("r3", "rs", "R3", 0.70, 0.46, 0.11),
				colored(btn("y", "y", "Y", 0.86, 0.42, 0.17), yellow),
				colored(btn("x", "x", "X", 0.78, 0.60, 0.17), blue),
				colored(btn("b", "b", "B", 0.94, 0.60, 0.17), red),
				colored(btn("a", "a", "A", 0.86, 0.78, 0.17), green),
			},
		},
		{
			ID:                 "simple",
			Name:               "Stick + A/B",
			Description:        "A big floating stick and two buttons. Good for most party games.",
			Profile:            "xbox360",
			Orientation:        Landscape,
			AllowCustomization: true,
			Controls: []Control{
				{ID: "ls", Type: TypeStick, Binding: BindLeftStick, X: 0.25, Y: 0.55, W: 0.85, H: 0.85, StickMode: "floating", Deadzone: 0.15},
				colored(btn("a", "a", "A", 0.72, 0.66, 0.36), green),
				colored(btn("b", "b", "B", 0.89, 0.36, 0.30), red),
				pill("start", "start", "Start", 0.55, 0.20, 0.22, 0.11),
			},
		},
		{
			ID:                 "dpad2",
			Name:               "D-pad + 2 buttons",
			Description:        "Retro style: d-pad, A, B, Start and Select.",
			Profile:            "xbox360",
			Orientation:        Landscape,
			AllowCustomization: true,
			Controls: []Control{
				{ID: "dpad", Type: TypeDpad, Binding: BindDpad, X: 0.22, Y: 0.58, W: 0.62, H: 0.62},
				colored(btn("b", "b", "B", 0.70, 0.66, 0.30), red),
				colored(btn("a", "a", "A", 0.87, 0.48, 0.30), green),
				pill("back", "back", "Select", 0.43, 0.20, 0.22, 0.11),
				pill("start", "start", "Start", 0.57, 0.20, 0.22, 0.11),
			},
		},
		{
			ID:                 "buzzer",
			Name:               "Buzzer",
			Description:        "One huge button (A). For quiz and reaction games.",
			Profile:            "xbox360",
			Orientation:        Any,
			AllowCustomization: false,
			Controls: []Control{
				colored(btn("a", "a", "BUZZ", 0.5, 0.5, 0.85), red),
			},
		},
	}
	for _, l := range ls {
		l.Builtin = true
		l.Version = 1
		if err := l.Validate(); err != nil {
			panic("invalid builtin layout " + l.ID + ": " + err.Error())
		}
	}
	return ls
}

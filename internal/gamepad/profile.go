package gamepad

import "sort"

// Linux evdev constants used by profiles. They are defined here rather than
// in the uinput package so that the State→event translation can be tested on
// any platform.
const (
	EvSyn uint16 = 0x00
	EvKey uint16 = 0x01
	EvAbs uint16 = 0x03
	EvFF  uint16 = 0x15

	SynReport uint16 = 0

	AbsX     uint16 = 0x00
	AbsY     uint16 = 0x01
	AbsZ     uint16 = 0x02
	AbsRX    uint16 = 0x03
	AbsRY    uint16 = 0x04
	AbsRZ    uint16 = 0x05
	AbsHat0X uint16 = 0x10
	AbsHat0Y uint16 = 0x11

	BtnSouth  uint16 = 0x130
	BtnEast   uint16 = 0x131
	BtnNorth  uint16 = 0x133
	BtnWest   uint16 = 0x134
	BtnTL     uint16 = 0x136
	BtnTR     uint16 = 0x137
	BtnTL2    uint16 = 0x138
	BtnTR2    uint16 = 0x139
	BtnSelect uint16 = 0x13a
	BtnStartK uint16 = 0x13b
	BtnMode   uint16 = 0x13c
	BtnThumbL uint16 = 0x13d
	BtnThumbR uint16 = 0x13e

	BusUSB     uint16 = 0x03
	BusVirtual uint16 = 0x06

	FFRumble uint16 = 0x50
	FFGain   uint16 = 0x60
)

// AbsInfo describes the range of one absolute axis.
type AbsInfo struct {
	Code       uint16
	Min, Max   int32
	Fuzz, Flat int32
}

// Profile describes how a virtual controller presents itself: its USB
// identity, which evdev codes it reports, and how canonical State values map
// onto them. Games and SDL pick their button mapping from the bus, vendor,
// product and version, so these values mimic real hardware.
type Profile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`

	Bus     uint16 `json:"-"`
	Vendor  uint16 `json:"vendor"`
	Product uint16 `json:"product"`
	Version uint16 `json:"-"`

	// Keys maps canonical buttons to evdev key codes. D-pad buttons are
	// reported through the HAT axes and must not appear here.
	Keys map[Button]uint16 `json:"-"`
	// Stick axis range. The int16 State range is rescaled to [StickMin, StickMax].
	StickMin, StickMax   int32 `json:"-"`
	StickFuzz, StickFlat int32 `json:"-"`
	// Trigger axis range. The 0-255 State range is rescaled to [TriggerMin, TriggerMax].
	TriggerMin, TriggerMax int32 `json:"-"`
	// TriggerKeys, if set, additionally reports a digital key while the
	// trigger is past half travel (as DualShock 4 does with BTN_TL2/BTN_TR2).
	TriggerKeys bool `json:"-"`
	// Rumble enables force feedback (FF_RUMBLE).
	Rumble bool `json:"rumble"`
}

// Event is one evdev input event.
type Event struct {
	Type  uint16
	Code  uint16
	Value int32
}

// KeyCodes returns every key code the profile can emit, sorted.
func (p *Profile) KeyCodes() []uint16 {
	var out []uint16
	for _, c := range p.Keys {
		out = append(out, c)
	}
	if p.TriggerKeys {
		out = append(out, BtnTL2, BtnTR2)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Axes returns the absolute axes the profile reports and their ranges.
func (p *Profile) Axes() []AbsInfo {
	stick := func(c uint16) AbsInfo {
		return AbsInfo{Code: c, Min: p.StickMin, Max: p.StickMax, Fuzz: p.StickFuzz, Flat: p.StickFlat}
	}
	trig := func(c uint16) AbsInfo { return AbsInfo{Code: c, Min: p.TriggerMin, Max: p.TriggerMax} }
	hat := func(c uint16) AbsInfo { return AbsInfo{Code: c, Min: -1, Max: 1} }
	return []AbsInfo{
		stick(AbsX), stick(AbsY), trig(AbsZ),
		stick(AbsRX), stick(AbsRY), trig(AbsRZ),
		hat(AbsHat0X), hat(AbsHat0Y),
	}
}

func (p *Profile) stick(v int16) int32 {
	// Map [-32768, 32767] linearly onto [StickMin, StickMax].
	span := int64(p.StickMax) - int64(p.StickMin)
	return int32(int64(p.StickMin) + (int64(v)+32768)*span/65535)
}

func (p *Profile) trigger(v uint8) int32 {
	span := int64(p.TriggerMax) - int64(p.TriggerMin)
	return int32(int64(p.TriggerMin) + int64(v)*span/255)
}

func hatValue(neg, pos bool) int32 {
	switch {
	case neg && !pos:
		return -1
	case pos && !neg:
		return 1
	}
	return 0
}

// Encode returns the events needed to move a device from prev to cur,
// followed by a SYN_REPORT. It returns nil if nothing changed. If full is
// set, every value is emitted regardless of prev (used right after creation).
func (p *Profile) Encode(prev, cur State, full bool) []Event {
	var ev []Event
	for b, code := range p.Keys {
		if full || prev.Pressed(b) != cur.Pressed(b) {
			ev = append(ev, Event{EvKey, code, boolInt(cur.Pressed(b))})
		}
	}
	if p.TriggerKeys {
		if full || (prev.LT > 127) != (cur.LT > 127) {
			ev = append(ev, Event{EvKey, BtnTL2, boolInt(cur.LT > 127)})
		}
		if full || (prev.RT > 127) != (cur.RT > 127) {
			ev = append(ev, Event{EvKey, BtnTR2, boolInt(cur.RT > 127)})
		}
	}
	axis := func(code uint16, a, b int32) {
		if full || a != b {
			ev = append(ev, Event{EvAbs, code, b})
		}
	}
	axis(AbsX, p.stick(prev.LX), p.stick(cur.LX))
	axis(AbsY, p.stick(prev.LY), p.stick(cur.LY))
	axis(AbsRX, p.stick(prev.RX), p.stick(cur.RX))
	axis(AbsRY, p.stick(prev.RY), p.stick(cur.RY))
	axis(AbsZ, p.trigger(prev.LT), p.trigger(cur.LT))
	axis(AbsRZ, p.trigger(prev.RT), p.trigger(cur.RT))
	axis(AbsHat0X,
		hatValue(prev.Pressed(BtnLeft), prev.Pressed(BtnRight)),
		hatValue(cur.Pressed(BtnLeft), cur.Pressed(BtnRight)))
	axis(AbsHat0Y,
		hatValue(prev.Pressed(BtnUp), prev.Pressed(BtnDown)),
		hatValue(cur.Pressed(BtnUp), cur.Pressed(BtnDown)))
	if len(ev) == 0 {
		return nil
	}
	sort.SliceStable(ev, func(i, j int) bool {
		if ev[i].Type != ev[j].Type {
			return ev[i].Type < ev[j].Type
		}
		return ev[i].Code < ev[j].Code
	})
	return append(ev, Event{EvSyn, SynReport, 0})
}

func boolInt(b bool) int32 {
	if b {
		return 1
	}
	return 0
}

// xinputKeys is the button layout of the Linux xpad driver for Xbox 360
// controllers. Note that xpad reports X as BTN_X (== BTN_NORTH) and Y as
// BTN_Y (== BTN_WEST); SDL's controller database expects exactly that.
var xinputKeys = map[Button]uint16{
	BtnA: BtnSouth, BtnB: BtnEast, BtnX: BtnNorth, BtnY: BtnWest,
	BtnLB: BtnTL, BtnRB: BtnTR,
	BtnBack: BtnSelect, BtnStart: BtnStartK, BtnGuide: BtnMode,
	BtnLS: BtnThumbL, BtnRS: BtnThumbR,
}

// Profiles are the built-in device profiles, keyed by ID.
var Profiles = map[string]*Profile{
	"xbox360": {
		ID:          "xbox360",
		Name:        "Xbox 360 controller",
		Description: "Most compatible. Recognized by SDL, Steam, Proton/Wine and nearly every native Linux game.",
		Bus:         BusUSB, Vendor: 0x045e, Product: 0x028e, Version: 0x0114,
		Keys:     xinputKeys,
		StickMin: -32768, StickMax: 32767, StickFuzz: 16, StickFlat: 128,
		TriggerMin: 0, TriggerMax: 255,
		Rumble: true,
	},
	"dualshock4": {
		ID:          "dualshock4",
		Name:        "DualShock 4",
		Description: "PlayStation button prompts in games that support them. Some games expect the real HID protocol and may not detect it.",
		Bus:         BusUSB, Vendor: 0x054c, Product: 0x09cc, Version: 0x8111,
		Keys: map[Button]uint16{
			BtnA: BtnSouth, BtnB: BtnEast, BtnX: BtnWest, BtnY: BtnNorth,
			BtnLB: BtnTL, BtnRB: BtnTR,
			BtnBack: BtnSelect, BtnStart: BtnStartK, BtnGuide: BtnMode,
			BtnLS: BtnThumbL, BtnRS: BtnThumbR,
		},
		StickMin: 0, StickMax: 255, StickFlat: 2,
		TriggerMin: 0, TriggerMax: 255, TriggerKeys: true,
		Rumble: true,
	},
	"generic": {
		ID:          "generic",
		Name:        "Generic gamepad",
		Description: "Xbox-style layout with a neutral identity. Use it for games that treat the Xbox 360 profile specially.",
		Bus:         BusVirtual, Vendor: 0x1209, Product: 0x0001, Version: 0x0001,
		Keys:     xinputKeys,
		StickMin: -32768, StickMax: 32767, StickFuzz: 16, StickFlat: 128,
		TriggerMin: 0, TriggerMax: 255,
		Rumble: true,
	},
}

// DefaultProfile is used when a layout does not name a known profile.
const DefaultProfile = "xbox360"

// ProfileByID returns the profile with id, or the default profile.
func ProfileByID(id string) *Profile {
	if p, ok := Profiles[id]; ok {
		return p
	}
	return Profiles[DefaultProfile]
}

// ProfileList returns all profiles sorted with the default first.
func ProfileList() []*Profile {
	out := make([]*Profile, 0, len(Profiles))
	for _, p := range Profiles {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].ID == DefaultProfile) != (out[j].ID == DefaultProfile) {
			return out[i].ID == DefaultProfile
		}
		return out[i].ID < out[j].ID
	})
	return out
}

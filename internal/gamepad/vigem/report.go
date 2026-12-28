// Package vigem implements gamepad.Driver on Windows with the ViGEmBus
// driver (https://github.com/nefarius/ViGEmBus). It talks to the bus device
// directly through DeviceIoControl, so neither cgo nor ViGEmClient.dll is
// needed; only the ViGEmBus driver must be installed.
//
// ViGEmBus emulates two devices: a wired Xbox 360 controller (XUSB, seen by
// games through XInput) and a wired DualShock 4. The dualshock4 profile maps
// to the latter; every other profile becomes an Xbox 360 controller.
//
// The report encoding in this file is platform independent so that it can be
// tested anywhere.
package vigem

import (
	"encoding/binary"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// DownloadURL is where users get the ViGEmBus driver.
const DownloadURL = "https://github.com/nefarius/ViGEmBus/releases/latest"

// targetType is VIGEM_TARGET_TYPE.
type targetType uint32

const (
	targetX360 targetType = 0 // Xbox360Wired
	targetDS4  targetType = 2 // DualShock4Wired
)

func (t targetType) String() string {
	if t == targetDS4 {
		return "DualShock 4"
	}
	return "Xbox 360"
}

func targetFor(p *gamepad.Profile) targetType {
	if p.ID == "dualshock4" {
		return targetDS4
	}
	return targetX360
}

// XUSB_BUTTON values.
var xusbButtons = map[gamepad.Button]uint16{
	gamepad.BtnUp:    0x0001,
	gamepad.BtnDown:  0x0002,
	gamepad.BtnLeft:  0x0004,
	gamepad.BtnRight: 0x0008,
	gamepad.BtnStart: 0x0010,
	gamepad.BtnBack:  0x0020,
	gamepad.BtnLS:    0x0040,
	gamepad.BtnRS:    0x0080,
	gamepad.BtnLB:    0x0100,
	gamepad.BtnRB:    0x0200,
	gamepad.BtnGuide: 0x0400,
	gamepad.BtnA:     0x1000,
	gamepad.BtnB:     0x2000,
	gamepad.BtnX:     0x4000,
	gamepad.BtnY:     0x8000,
}

// xusbReportSize is sizeof(XUSB_REPORT).
const xusbReportSize = 12

// xusbReport encodes s as an XUSB_REPORT (the XINPUT_GAMEPAD layout).
// XInput's stick Y axes point up, the opposite of gamepad.State.
func xusbReport(s gamepad.State) [xusbReportSize]byte {
	var buttons uint16
	for b, bit := range xusbButtons {
		if s.Pressed(b) {
			buttons |= bit
		}
	}
	var r [xusbReportSize]byte
	binary.LittleEndian.PutUint16(r[0:], buttons)
	r[2] = s.LT
	r[3] = s.RT
	binary.LittleEndian.PutUint16(r[4:], uint16(s.LX))
	binary.LittleEndian.PutUint16(r[6:], uint16(flipY(s.LY)))
	binary.LittleEndian.PutUint16(r[8:], uint16(s.RX))
	binary.LittleEndian.PutUint16(r[10:], uint16(flipY(s.RY)))
	return r
}

func flipY(v int16) int16 {
	if v == -32768 {
		return 32767
	}
	return -v
}

// DS4_BUTTONS and DS4_SPECIAL_BUTTONS values.
var ds4Buttons = map[gamepad.Button]uint16{
	gamepad.BtnX:     1 << 4, // square
	gamepad.BtnA:     1 << 5, // cross
	gamepad.BtnB:     1 << 6, // circle
	gamepad.BtnY:     1 << 7, // triangle
	gamepad.BtnLB:    1 << 8,
	gamepad.BtnRB:    1 << 9,
	gamepad.BtnBack:  1 << 12, // share
	gamepad.BtnStart: 1 << 13, // options
	gamepad.BtnLS:    1 << 14,
	gamepad.BtnRS:    1 << 15,
}

const (
	ds4TriggerLeft  = 1 << 10
	ds4TriggerRight = 1 << 11
	ds4SpecialPS    = 1 << 0
)

// ds4ReportSize is sizeof(DS4_REPORT): nine bytes padded to the alignment
// of its USHORT member.
const ds4ReportSize = 10

// ds4Hat returns the DS4_DPAD_DIRECTIONS value for the d-pad buttons.
func ds4Hat(s gamepad.State) uint16 {
	up, down := s.Pressed(gamepad.BtnUp), s.Pressed(gamepad.BtnDown)
	left, right := s.Pressed(gamepad.BtnLeft), s.Pressed(gamepad.BtnRight)
	if up && down {
		up, down = false, false
	}
	if left && right {
		left, right = false, false
	}
	switch {
	case up && right:
		return 1
	case down && right:
		return 3
	case down && left:
		return 5
	case up && left:
		return 7
	case up:
		return 0
	case right:
		return 2
	case down:
		return 4
	case left:
		return 6
	}
	return 8 // none
}

// ds4Report encodes s as a DS4_REPORT. DS4 sticks are 0-255 with 0x80 at
// rest and Y pointing down, like gamepad.State.
func ds4Report(s gamepad.State) [ds4ReportSize]byte {
	buttons := ds4Hat(s)
	for b, bit := range ds4Buttons {
		if s.Pressed(b) {
			buttons |= bit
		}
	}
	if s.LT > 0 {
		buttons |= ds4TriggerLeft
	}
	if s.RT > 0 {
		buttons |= ds4TriggerRight
	}
	var r [ds4ReportSize]byte
	r[0] = stickByte(s.LX)
	r[1] = stickByte(s.LY)
	r[2] = stickByte(s.RX)
	r[3] = stickByte(s.RY)
	binary.LittleEndian.PutUint16(r[4:], buttons)
	if s.Pressed(gamepad.BtnGuide) {
		r[6] = ds4SpecialPS
	}
	r[7] = s.LT
	r[8] = s.RT
	return r
}

func stickByte(v int16) uint8 { return uint8((int32(v) + 32768) >> 8) }

// motor converts a 0-255 motor intensity to the 0-65535 gamepad.Rumble range.
func motor(v uint8) uint16 { return uint16(v) * 257 }

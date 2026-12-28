package vigem

import (
	"encoding/binary"
	"testing"

	"github.com/0mlml/kaketus/internal/gamepad"
)

func press(bs ...gamepad.Button) uint32 {
	var m uint32
	for _, b := range bs {
		m |= 1 << b
	}
	return m
}

func TestXUSBReport(t *testing.T) {
	r := xusbReport(gamepad.State{
		Buttons: press(gamepad.BtnA, gamepad.BtnUp, gamepad.BtnGuide),
		LX:      -32768, LY: -32768, RX: 32767, RY: 100,
		LT: 10, RT: 255,
	})
	if got := binary.LittleEndian.Uint16(r[0:]); got != 0x1000|0x0001|0x0400 {
		t.Errorf("buttons = %#04x", got)
	}
	if r[2] != 10 || r[3] != 255 {
		t.Errorf("triggers = %d, %d", r[2], r[3])
	}
	axes := []int16{
		int16(binary.LittleEndian.Uint16(r[4:])), int16(binary.LittleEndian.Uint16(r[6:])),
		int16(binary.LittleEndian.Uint16(r[8:])), int16(binary.LittleEndian.Uint16(r[10:])),
	}
	// Y is flipped: stick pushed up (negative in State) is positive in XInput.
	if want := []int16{-32768, 32767, 32767, -100}; axes[0] != want[0] || axes[1] != want[1] || axes[2] != want[2] || axes[3] != want[3] {
		t.Errorf("axes = %v, want %v", axes, want)
	}
	if xusbReport(gamepad.State{}) != [xusbReportSize]byte{} {
		t.Error("neutral report is not all zero")
	}
}

func TestDS4Report(t *testing.T) {
	n := ds4Report(gamepad.State{})
	if n[0] != 0x80 || n[1] != 0x80 || n[2] != 0x80 || n[3] != 0x80 {
		t.Errorf("neutral sticks = %v", n[:4])
	}
	if got := binary.LittleEndian.Uint16(n[4:]); got != 8 {
		t.Errorf("neutral buttons = %#04x, want hat none (8)", got)
	}

	r := ds4Report(gamepad.State{
		Buttons: press(gamepad.BtnA, gamepad.BtnY, gamepad.BtnStart, gamepad.BtnGuide, gamepad.BtnDown, gamepad.BtnLeft),
		LX:      -32768, LY: 32767, LT: 200,
	})
	if r[0] != 0 || r[1] != 255 {
		t.Errorf("left stick = %d, %d", r[0], r[1])
	}
	want := uint16(5) | 1<<5 | 1<<7 | 1<<13 | ds4TriggerLeft
	if got := binary.LittleEndian.Uint16(r[4:]); got != want {
		t.Errorf("buttons = %#04x, want %#04x", got, want)
	}
	if r[6] != ds4SpecialPS || r[7] != 200 || r[8] != 0 {
		t.Errorf("special/triggers = %v", r[6:9])
	}
}

func TestDS4Hat(t *testing.T) {
	cases := []struct {
		btns []gamepad.Button
		want uint16
	}{
		{nil, 8},
		{[]gamepad.Button{gamepad.BtnUp}, 0},
		{[]gamepad.Button{gamepad.BtnUp, gamepad.BtnRight}, 1},
		{[]gamepad.Button{gamepad.BtnRight}, 2},
		{[]gamepad.Button{gamepad.BtnDown, gamepad.BtnRight}, 3},
		{[]gamepad.Button{gamepad.BtnDown}, 4},
		{[]gamepad.Button{gamepad.BtnDown, gamepad.BtnLeft}, 5},
		{[]gamepad.Button{gamepad.BtnLeft}, 6},
		{[]gamepad.Button{gamepad.BtnUp, gamepad.BtnLeft}, 7},
		{[]gamepad.Button{gamepad.BtnUp, gamepad.BtnDown}, 8},
		{[]gamepad.Button{gamepad.BtnUp, gamepad.BtnDown, gamepad.BtnLeft}, 6},
	}
	for _, c := range cases {
		if got := ds4Hat(gamepad.State{Buttons: press(c.btns...)}); got != c.want {
			t.Errorf("%v: hat = %d, want %d", c.btns, got, c.want)
		}
	}
}

func TestTargetFor(t *testing.T) {
	for id, want := range map[string]targetType{"xbox360": targetX360, "generic": targetX360, "dualshock4": targetDS4} {
		if got := targetFor(gamepad.Profiles[id]); got != want {
			t.Errorf("%s: %v, want %v", id, got, want)
		}
	}
}

func TestMotor(t *testing.T) {
	if motor(0) != 0 || motor(255) != 65535 {
		t.Error("motor range")
	}
}

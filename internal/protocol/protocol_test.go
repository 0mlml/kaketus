package protocol

import (
	"testing"

	"github.com/0mlml/kaketus/internal/gamepad"
)

func TestInputRoundTrip(t *testing.T) {
	in := InputFrame{Seq: 65535, State: gamepad.State{
		Buttons: 1<<gamepad.BtnA | 1<<gamepad.BtnRight,
		LX:      -32768, LY: 32767, RX: -1, RY: 12, LT: 255, RT: 7,
	}}
	b := in.Encode()
	if len(b) != InputFrameSize {
		t.Fatalf("len = %d", len(b))
	}
	out, err := DecodeInput(b)
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("got %+v want %+v", out, in)
	}
}

func TestDecodeRejects(t *testing.T) {
	if _, err := DecodeInput([]byte{FrameInput, 0, 0}); err == nil {
		t.Fatal("short frame accepted")
	}
	b := InputFrame{}.Encode()
	b[0] = 0x7f
	if _, err := DecodeInput(b); err == nil {
		t.Fatal("wrong kind accepted")
	}
}

func TestDecodeSanitizes(t *testing.T) {
	b := InputFrame{State: gamepad.State{Buttons: 0xffffffff}}.Encode()
	f, _ := DecodeInput(b)
	if f.State.Buttons != gamepad.ButtonMask {
		t.Fatalf("buttons = %#x", f.State.Buttons)
	}
}

func TestSeqNewer(t *testing.T) {
	cases := []struct {
		a, b uint16
		want bool
	}{
		{2, 1, true}, {1, 2, false}, {1, 1, false},
		{0, 65535, true}, {65535, 0, false}, {100, 65000, true},
	}
	for _, c := range cases {
		if got := SeqNewer(c.a, c.b); got != c.want {
			t.Errorf("SeqNewer(%d,%d) = %v", c.a, c.b, got)
		}
	}
}

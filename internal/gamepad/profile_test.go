package gamepad

import "testing"

func TestEncodeNoChange(t *testing.T) {
	p := Profiles["xbox360"]
	s := State{Buttons: 1 << BtnA, LX: 100}
	if ev := p.Encode(s, s, false); ev != nil {
		t.Fatalf("expected no events, got %v", ev)
	}
}

func TestEncodeButtonsAndHat(t *testing.T) {
	p := Profiles["xbox360"]
	cur := State{Buttons: 1<<BtnA | 1<<BtnX | 1<<BtnLeft | 1<<BtnDown}
	ev := p.Encode(State{}, cur, false)
	want := map[[2]uint16]int32{
		{EvKey, BtnSouth}: 1,
		{EvKey, BtnNorth}: 1, // xpad reports X as BTN_X == BTN_NORTH
		{EvAbs, AbsHat0X}: -1,
		{EvAbs, AbsHat0Y}: 1,
	}
	got := map[[2]uint16]int32{}
	for _, e := range ev[:len(ev)-1] {
		got[[2]uint16{e.Type, e.Code}] = e.Value
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%v = %d, want %d", k, got[k], v)
		}
	}
	if last := ev[len(ev)-1]; last.Type != EvSyn {
		t.Errorf("last event not SYN: %v", last)
	}
}

func TestOpposingDpadCancels(t *testing.T) {
	p := Profiles["xbox360"]
	ev := p.Encode(State{}, State{Buttons: 1<<BtnLeft | 1<<BtnRight}, true)
	for _, e := range ev {
		if e.Type == EvAbs && e.Code == AbsHat0X && e.Value != 0 {
			t.Fatalf("left+right should give hat 0, got %d", e.Value)
		}
	}
}

func TestAxisScaling(t *testing.T) {
	x := Profiles["xbox360"]
	if v := x.stick(-32768); v != -32768 {
		t.Errorf("xbox min = %d", v)
	}
	if v := x.stick(32767); v != 32767 {
		t.Errorf("xbox max = %d", v)
	}
	ds := Profiles["dualshock4"]
	if v := ds.stick(-32768); v != 0 {
		t.Errorf("ds4 min = %d", v)
	}
	if v := ds.stick(32767); v != 255 {
		t.Errorf("ds4 max = %d", v)
	}
	if v := ds.stick(0); v != 127 && v != 128 {
		t.Errorf("ds4 center = %d", v)
	}
}

func TestTriggerKeys(t *testing.T) {
	ds := Profiles["dualshock4"]
	ev := ds.Encode(State{}, State{LT: 255}, false)
	found := false
	for _, e := range ev {
		if e.Type == EvKey && e.Code == BtnTL2 && e.Value == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected BTN_TL2 press, got %v", ev)
	}
}

func TestButtonNames(t *testing.T) {
	for _, b := range AllButtons {
		got, ok := ButtonByName(b.String())
		if !ok || got != b {
			t.Errorf("round trip failed for %v", b)
		}
	}
}

//go:build linux

package uinput

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// TestCreateDevice creates a real uinput device. It runs only when
// KAKETUS_UINPUT_TEST=1, since it needs write access to /dev/uinput.
func TestCreateDevice(t *testing.T) {
	if os.Getenv("KAKETUS_UINPUT_TEST") != "1" {
		t.Skip("set KAKETUS_UINPUT_TEST=1 to run against /dev/uinput")
	}
	drv := &Driver{}
	if err := drv.Check(); err != nil {
		t.Skip(err)
	}
	for _, p := range gamepad.ProfileList() {
		t.Run(p.ID, func(t *testing.T) {
			dev, err := drv.Create(p, "Kaketus Test "+p.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer dev.Close()
			ud := dev.(*Device)
			if !strings.HasPrefix(ud.Info(), "input") {
				t.Fatalf("unexpected sysname %q", ud.Info())
			}
			name, err := os.ReadFile("/sys/devices/virtual/input/" + ud.sysname + "/name")
			if err != nil || strings.TrimSpace(string(name)) != "Kaketus Test "+p.ID {
				t.Fatalf("sysfs name = %q, %v", name, err)
			}
			readBack(t, ud, p)
		})
	}
}

// readBack opens the evdev node (if readable; it usually needs the input
// group) and checks that a button press arrives.
func readBack(t *testing.T, d *Device, p *gamepad.Profile) {
	path := d.EventPath()
	if path == "" {
		t.Log("event node not found; skipping read-back")
		return
	}
	var fd int
	var err error
	for range 50 { // udev applies permissions asynchronously
		if fd, err = unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK, 0); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Logf("cannot open %s (%v); skipping read-back", path, err)
		return
	}
	defer unix.Close(fd)
	if err := d.Apply(gamepad.State{Buttons: 1 << gamepad.BtnA}); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, eventSize*16)
	off := eventSize - 8
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		n, err := unix.Read(fd, buf)
		if err != nil {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		for i := 0; i+eventSize <= n; i += eventSize {
			b := buf[i+off:]
			typ := binary.NativeEndian.Uint16(b[0:])
			code := binary.NativeEndian.Uint16(b[2:])
			val := int32(binary.NativeEndian.Uint32(b[4:]))
			if typ == gamepad.EvKey && code == p.Keys[gamepad.BtnA] && val == 1 {
				return
			}
		}
	}
	t.Fatal("did not read back BTN_A press")
}

//go:build linux

// Package uinput implements gamepad.Driver with the Linux uinput subsystem.
// It talks to /dev/uinput directly through ioctls; no cgo and no root are
// needed as long as the current user can open /dev/uinput for writing (see
// docs/linux-setup.md).
package uinput

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// DefaultPath is the uinput device node.
const DefaultPath = "/dev/uinput"

// ioctl request encoding (asm-generic/ioctl.h).
const (
	iocNone  = 0
	iocWrite = 1
	iocRead  = 2
)

func ioc(dir, nr, size uintptr) uintptr {
	return dir<<30 | size<<16 | 'U'<<8 | nr
}

var (
	uiDevCreate  = ioc(iocNone, 1, 0)
	uiDevDestroy = ioc(iocNone, 2, 0)
	uiDevSetup   = ioc(iocWrite, 3, unsafe.Sizeof(uinputSetup{}))
	uiAbsSetup   = ioc(iocWrite, 4, unsafe.Sizeof(uinputAbsSetup{}))
	uiSetEvBit   = ioc(iocWrite, 100, 4)
	uiSetKeyBit  = ioc(iocWrite, 101, 4)
	uiSetAbsBit  = ioc(iocWrite, 103, 4)
	uiSetFFBit   = ioc(iocWrite, 107, 4)
	uiGetSysname = ioc(iocRead, 44, sysnameLen)

	uiBeginFFUpload = ioc(iocRead|iocWrite, 200, ffUploadSize)
	uiEndFFUpload   = ioc(iocWrite, 201, ffUploadSize)
	uiBeginFFErase  = ioc(iocRead|iocWrite, 202, ffEraseSize)
	uiEndFFErase    = ioc(iocWrite, 203, ffEraseSize)
)

const (
	sysnameLen = 64
	maxEffects = 16

	evUinput   = 0x0101
	uiFFUpload = 1
	uiFFErase  = 2
)

// struct ff_effect is 16 bytes of header followed by a union whose largest
// member (ff_periodic_effect) ends in a pointer, so its size depends on the
// pointer width.
var (
	ffUnionSize  = 24 + unsafe.Sizeof(uintptr(0))
	ffEffectSize = 16 + ffUnionSize
	ffUploadSize = 8 + 2*ffEffectSize // request_id, retval, effect, old
	ffEraseSize  = uintptr(12)        // request_id, retval, effect_id
	eventSize    = int(unsafe.Sizeof(unix.Timeval{})) + 8
)

type uinputSetup struct {
	Bustype, Vendor, Product, Version uint16
	Name                              [80]byte
	FFEffectsMax                      uint32
}

type uinputAbsSetup struct {
	Code                                    uint16
	_                                       uint16
	Value, Min, Max, Fuzz, Flat, Resolution int32
}

// Driver creates uinput devices.
type Driver struct {
	Path string // defaults to DefaultPath
	Log  *slog.Logger
}

func (d *Driver) Name() string { return "uinput" }

func (d *Driver) path() string {
	if d.Path != "" {
		return d.Path
	}
	return DefaultPath
}

// Check verifies that the uinput node can be opened for writing.
func (d *Driver) Check() error {
	fd, err := unix.Open(d.path(), unix.O_WRONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return d.openError(err)
	}
	unix.Close(fd)
	return nil
}

func (d *Driver) openError(err error) error {
	switch {
	case errors.Is(err, unix.ENOENT):
		return fmt.Errorf("%w: %s does not exist (is the uinput kernel module loaded? try `sudo modprobe uinput`)", gamepad.ErrUnavailable, d.path())
	case errors.Is(err, unix.EACCES), errors.Is(err, unix.EPERM):
		return fmt.Errorf("%w: no write access to %s; install the udev rule from deploy/ (see docs/linux-setup.md)", gamepad.ErrUnavailable, d.path())
	}
	return fmt.Errorf("%w: open %s: %v", gamepad.ErrUnavailable, d.path(), err)
}

// Create makes a new virtual controller.
func (d *Driver) Create(p *gamepad.Profile, name string) (gamepad.Device, error) {
	fd, err := unix.Open(d.path(), unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, d.openError(err)
	}
	// os.NewFile on a non-blocking fd registers it with the runtime poller,
	// so the rumble reader goroutine parks instead of holding a thread, and
	// Close unblocks it.
	f := os.NewFile(uintptr(fd), d.path())
	dev := &Device{f: f, profile: p, log: d.Log}
	if err := dev.setup(p, name); err != nil {
		f.Close()
		return nil, fmt.Errorf("uinput setup: %w", err)
	}
	if p.Rumble {
		dev.rumble = make(chan gamepad.Rumble, 8)
		dev.effects = map[int16]gamepad.Rumble{}
		dev.done = make(chan struct{})
		go dev.readLoop()
	}
	return dev, nil
}

// Device is one uinput controller.
type Device struct {
	f       *os.File
	profile *gamepad.Profile
	log     *slog.Logger
	sysname string
	event   string

	mu     sync.Mutex // guards writes, state and closed
	state  gamepad.State
	closed bool

	rumble  chan gamepad.Rumble
	effects map[int16]gamepad.Rumble // only touched by readLoop
	done    chan struct{}
}

func (d *Device) ioctl(req, arg uintptr) error {
	rc, err := d.f.SyscallConn()
	if err != nil {
		return err
	}
	var errno unix.Errno
	if err := rc.Control(func(fd uintptr) {
		_, _, errno = unix.Syscall(unix.SYS_IOCTL, fd, req, arg)
	}); err != nil {
		return err
	}
	if errno != 0 {
		return errno
	}
	return nil
}

func (d *Device) ioctlPtr(req uintptr, ptr unsafe.Pointer) error {
	rc, err := d.f.SyscallConn()
	if err != nil {
		return err
	}
	var errno unix.Errno
	if err := rc.Control(func(fd uintptr) {
		_, _, errno = unix.Syscall(unix.SYS_IOCTL, fd, req, uintptr(ptr))
	}); err != nil {
		return err
	}
	if errno != 0 {
		return errno
	}
	return nil
}

func (d *Device) setup(p *gamepad.Profile, name string) error {
	for _, ev := range []uint16{gamepad.EvKey, gamepad.EvAbs} {
		if err := d.ioctl(uiSetEvBit, uintptr(ev)); err != nil {
			return fmt.Errorf("UI_SET_EVBIT %d: %w", ev, err)
		}
	}
	for _, code := range p.KeyCodes() {
		if err := d.ioctl(uiSetKeyBit, uintptr(code)); err != nil {
			return fmt.Errorf("UI_SET_KEYBIT %#x: %w", code, err)
		}
	}
	neutral := p.Encode(gamepad.State{}, gamepad.State{}, true)
	initial := map[uint16]int32{}
	for _, e := range neutral {
		if e.Type == gamepad.EvAbs {
			initial[e.Code] = e.Value
		}
	}
	for _, a := range p.Axes() {
		if err := d.ioctl(uiSetAbsBit, uintptr(a.Code)); err != nil {
			return fmt.Errorf("UI_SET_ABSBIT %#x: %w", a.Code, err)
		}
		s := uinputAbsSetup{Code: a.Code, Value: initial[a.Code], Min: a.Min, Max: a.Max, Fuzz: a.Fuzz, Flat: a.Flat}
		if err := d.ioctlPtr(uiAbsSetup, unsafe.Pointer(&s)); err != nil {
			return fmt.Errorf("UI_ABS_SETUP %#x: %w", a.Code, err)
		}
	}
	var effects uint32
	if p.Rumble {
		effects = maxEffects
		if err := d.ioctl(uiSetEvBit, uintptr(gamepad.EvFF)); err != nil {
			return fmt.Errorf("UI_SET_EVBIT EV_FF: %w", err)
		}
		if err := d.ioctl(uiSetFFBit, uintptr(gamepad.FFRumble)); err != nil {
			return fmt.Errorf("UI_SET_FFBIT: %w", err)
		}
	}
	s := uinputSetup{Bustype: p.Bus, Vendor: p.Vendor, Product: p.Product, Version: p.Version, FFEffectsMax: effects}
	copy(s.Name[:len(s.Name)-1], name)
	if err := d.ioctlPtr(uiDevSetup, unsafe.Pointer(&s)); err != nil {
		return fmt.Errorf("UI_DEV_SETUP: %w", err)
	}
	if err := d.ioctl(uiDevCreate, 0); err != nil {
		return fmt.Errorf("UI_DEV_CREATE: %w", err)
	}
	var buf [sysnameLen]byte
	if err := d.ioctlPtr(uiGetSysname, unsafe.Pointer(&buf[0])); err == nil {
		d.sysname = strings.TrimRight(string(buf[:]), "\x00")
		d.event = findEventNode(d.sysname)
	}
	return d.write(neutral)
}

// findEventNode returns the eventN name for a uinput sysname. udev may need a
// moment to populate sysfs, so it retries briefly.
func findEventNode(sysname string) string {
	for range 20 {
		m, _ := filepath.Glob(filepath.Join("/sys/devices/virtual/input", sysname, "event*"))
		if len(m) > 0 {
			return filepath.Base(m[0])
		}
		time.Sleep(5 * time.Millisecond)
	}
	return ""
}

func (d *Device) write(events []gamepad.Event) error {
	if len(events) == 0 {
		return nil
	}
	buf := make([]byte, len(events)*eventSize)
	off := eventSize - 8 // timestamps are left zero; the kernel sets its own
	for i, e := range events {
		b := buf[i*eventSize+off:]
		binary.NativeEndian.PutUint16(b[0:], e.Type)
		binary.NativeEndian.PutUint16(b[2:], e.Code)
		binary.NativeEndian.PutUint32(b[4:], uint32(e.Value))
	}
	_, err := d.f.Write(buf)
	return err
}

// Apply moves the device to state s.
func (d *Device) Apply(s gamepad.State) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return os.ErrClosed
	}
	if err := d.write(d.profile.Encode(d.state, s, false)); err != nil {
		return err
	}
	d.state = s
	return nil
}

func (d *Device) Rumble() <-chan gamepad.Rumble { return d.rumble }

// Info returns e.g. "input42/event17".
func (d *Device) Info() string {
	if d.event != "" {
		return d.sysname + "/" + d.event
	}
	return d.sysname
}

// EventPath returns the /dev/input/eventN path of the device, if known.
func (d *Device) EventPath() string {
	if d.event == "" {
		return ""
	}
	return "/dev/input/" + d.event
}

// Close destroys the virtual device.
func (d *Device) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	err := d.ioctl(uiDevDestroy, 0)
	if cerr := d.f.Close(); err == nil {
		err = cerr
	}
	d.mu.Unlock()
	if d.done != nil {
		<-d.done
	}
	return err
}

// readLoop services force-feedback requests. uinput forwards effect uploads
// and erasures from games as EV_UINPUT events that must be answered, and
// playback as EV_FF events.
func (d *Device) readLoop() {
	defer close(d.done)
	defer close(d.rumble)
	buf := make([]byte, eventSize*32)
	off := eventSize - 8
	for {
		n, err := d.f.Read(buf)
		if err != nil {
			return
		}
		for i := 0; i+eventSize <= n; i += eventSize {
			b := buf[i+off:]
			typ := binary.NativeEndian.Uint16(b[0:])
			code := binary.NativeEndian.Uint16(b[2:])
			val := int32(binary.NativeEndian.Uint32(b[4:]))
			switch {
			case typ == evUinput && code == uiFFUpload:
				d.handleUpload(uint32(val))
			case typ == evUinput && code == uiFFErase:
				d.handleErase(uint32(val))
			case typ == gamepad.EvFF && code != gamepad.FFGain:
				r := gamepad.Rumble{}
				if val > 0 {
					r = d.effects[int16(code)]
				}
				select {
				case d.rumble <- r:
				default: // a slow consumer must never block the kernel
				}
			}
		}
	}
}

func (d *Device) handleUpload(requestID uint32) {
	buf := make([]byte, ffUploadSize)
	binary.NativeEndian.PutUint32(buf[0:], requestID)
	if err := d.ioctlPtr(uiBeginFFUpload, unsafe.Pointer(&buf[0])); err != nil {
		d.logf("UI_BEGIN_FF_UPLOAD", err)
		return
	}
	e := buf[8:]
	typ := binary.NativeEndian.Uint16(e[0:])
	id := int16(binary.NativeEndian.Uint16(e[2:]))
	length := binary.NativeEndian.Uint16(e[10:])
	var retval int32
	if typ == gamepad.FFRumble {
		d.effects[id] = gamepad.Rumble{
			Strong:   binary.NativeEndian.Uint16(e[16:]),
			Weak:     binary.NativeEndian.Uint16(e[18:]),
			Duration: time.Duration(length) * time.Millisecond,
		}
	} else {
		retval = -int32(unix.EINVAL)
	}
	binary.NativeEndian.PutUint32(buf[4:], uint32(retval))
	if err := d.ioctlPtr(uiEndFFUpload, unsafe.Pointer(&buf[0])); err != nil {
		d.logf("UI_END_FF_UPLOAD", err)
	}
}

func (d *Device) handleErase(requestID uint32) {
	buf := make([]byte, ffEraseSize)
	binary.NativeEndian.PutUint32(buf[0:], requestID)
	if err := d.ioctlPtr(uiBeginFFErase, unsafe.Pointer(&buf[0])); err != nil {
		d.logf("UI_BEGIN_FF_ERASE", err)
		return
	}
	delete(d.effects, int16(binary.NativeEndian.Uint32(buf[8:])))
	binary.NativeEndian.PutUint32(buf[4:], 0)
	if err := d.ioctlPtr(uiEndFFErase, unsafe.Pointer(&buf[0])); err != nil {
		d.logf("UI_END_FF_ERASE", err)
	}
}

func (d *Device) logf(op string, err error) {
	if d.log != nil {
		d.log.Warn("uinput force feedback", "op", op, "err", err)
	}
}

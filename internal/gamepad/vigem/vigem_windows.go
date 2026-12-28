//go:build windows

package vigem

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// The bus protocol below follows ViGEmClient's include/ViGEm/km/BusShared.h
// (MIT, Nefarius Software Solutions e.U. and Contributors).

// GUID_DEVINTERFACE_BUSENUM_VIGEM {96E42B22-F5E9-42F8-B043-ED0F932F014F}.
var busInterface = windows.GUID{
	Data1: 0x96E42B22, Data2: 0xF5E9, Data3: 0x42F8,
	Data4: [8]byte{0xB0, 0x43, 0xED, 0x0F, 0x93, 0x2F, 0x01, 0x4F},
}

// commonVersion is VIGEM_COMMON_VERSION, checked by the bus on connect.
const commonVersion = 0x0001

func ctlCode(function, access uint32) uint32 {
	const fileDeviceBusExtender, methodBuffered = 0x2a, 0
	return fileDeviceBusExtender<<16 | access<<14 | function<<2 | methodBuffered
}

const (
	fileReadData  = 1
	fileWriteData = 2
	ioctlBase     = 0x801

	// maxSerial bounds the search for a free bus slot, as ViGEmClient does.
	maxSerial = 0xFFFF
)

var (
	ioctlPlugin       = ctlCode(ioctlBase+0x000, fileWriteData)
	ioctlUnplug       = ctlCode(ioctlBase+0x001, fileWriteData)
	ioctlCheckVersion = ctlCode(ioctlBase+0x002, fileWriteData)
	ioctlWaitReady    = ctlCode(ioctlBase+0x003, fileWriteData)
	ioctlXUSBNotify   = ctlCode(ioctlBase+0x200, fileWriteData|fileReadData)
	ioctlXUSBSubmit   = ctlCode(ioctlBase+0x201, fileWriteData)
	ioctlDS4Submit    = ctlCode(ioctlBase+0x202, fileWriteData)
	ioctlDS4Notify    = ctlCode(ioctlBase+0x203, fileWriteData)
	ioctlXUSBUserIdx  = ctlCode(ioctlBase+0x206, fileWriteData|fileReadData)
)

// Request sizes: the C sizeof of each struct, natural alignment.
const (
	sizePlugin     = 16 // Size, SerialNo, TargetType, VendorId, ProductId
	sizeSerialReq  = 8  // Size, SerialNo (unplug, wait ready)
	sizeCheckVer   = 8  // Size, Version
	sizeXUSBNotify = 12 // Size, SerialNo, LargeMotor, SmallMotor, LedNumber + pad
	sizeXUSBSubmit = 8 + xusbReportSize
	sizeDS4Notify  = 16 // Size, SerialNo, SmallMotor, LargeMotor, RGB + pad
	sizeDS4Submit  = 20 // Size, SerialNo, DS4_REPORT (10) + pad
	sizeUserIndex  = 12 // Size, SerialNo, UserIndex
)

// header returns a request buffer of size bytes starting with Size and arg.
func header(size int, arg uint32) []byte {
	b := make([]byte, size)
	binary.LittleEndian.PutUint32(b[0:], uint32(size))
	binary.LittleEndian.PutUint32(b[4:], arg)
	return b
}

// bus is one open handle to the ViGEmBus device. Targets plugged in through
// a handle are removed by the driver when the handle is closed, so a crash
// never leaves stale controllers behind.
type bus struct {
	h windows.Handle
}

func notInstalled() error {
	return fmt.Errorf("%w: the ViGEmBus driver is not installed; download it from %s, install it, and start kaketus again", gamepad.ErrUnavailable, DownloadURL)
}

func openBus() (*bus, error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &busInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil || len(paths) == 0 {
		return nil, notInstalled()
	}
	var lastErr error
	for _, p := range paths {
		p16, err := windows.UTF16PtrFromString(p)
		if err != nil {
			continue
		}
		h, err := windows.CreateFile(p16,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
			nil, windows.OPEN_EXISTING,
			windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_NO_BUFFERING|windows.FILE_FLAG_WRITE_THROUGH|windows.FILE_FLAG_OVERLAPPED,
			0)
		if err != nil {
			lastErr = fmt.Errorf("%w: open ViGEmBus: %v", gamepad.ErrUnavailable, err)
			continue
		}
		b := &bus{h: h}
		if _, err := b.ioctl(ioctlCheckVersion, header(sizeCheckVer, commonVersion), nil); err != nil {
			b.close()
			lastErr = fmt.Errorf("%w: ViGEmBus rejected protocol version %d (%v); install the latest ViGEmBus from %s", gamepad.ErrUnavailable, commonVersion, err, DownloadURL)
			continue
		}
		return b, nil
	}
	if lastErr == nil {
		lastErr = notInstalled()
	}
	return nil, lastErr
}

func (b *bus) close() { _ = windows.CloseHandle(b.h) }

// ioctl runs one request to completion with a fresh event.
func (b *bus) ioctl(code uint32, in, out []byte) (uint32, error) {
	ov, err := newOverlapped()
	if err != nil {
		return 0, err
	}
	defer closeHandle(ov.HEvent)
	return b.ioctlOv(code, in, out, ov)
}

func newOverlapped() (*windows.Overlapped, error) {
	ev, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return nil, err
	}
	return &windows.Overlapped{HEvent: ev}, nil
}

// ioctlOv issues an overlapped DeviceIoControl and waits for it. in, out and
// ov must be heap allocated: the driver completes into them asynchronously.
func (b *bus) ioctlOv(code uint32, in, out []byte, ov *windows.Overlapped) (uint32, error) {
	var n uint32
	err := windows.DeviceIoControl(b.h, code, ptr(in), uint32(len(in)), ptr(out), uint32(len(out)), &n, ov)
	if err == nil || errors.Is(err, windows.ERROR_IO_PENDING) {
		err = windows.GetOverlappedResult(b.h, ov, &n, true)
	}
	runtime.KeepAlive(in)
	runtime.KeepAlive(out)
	runtime.KeepAlive(ov)
	return n, err
}

func closeHandle(h windows.Handle) { _ = windows.CloseHandle(h) }

func ptr(b []byte) *byte {
	if len(b) == 0 {
		return nil
	}
	return unsafe.SliceData(b)
}

// Driver creates ViGEmBus controllers.
type Driver struct {
	Log *slog.Logger
}

func (d *Driver) Name() string { return "vigem" }

// Check verifies that the ViGEmBus driver is installed and compatible.
func (d *Driver) Check() error {
	b, err := openBus()
	if err != nil {
		return err
	}
	b.close()
	return nil
}

// Create plugs in a new virtual controller. ViGEmBus devices cannot be given
// a custom name, so name is only used for logging.
func (d *Driver) Create(p *gamepad.Profile, name string) (gamepad.Device, error) {
	b, err := openBus()
	if err != nil {
		return nil, err
	}
	typ := targetFor(p)
	serial, err := plugin(b, typ)
	if err != nil {
		b.close()
		return nil, err
	}
	submitEv, err := newOverlapped()
	if err != nil {
		b.close()
		return nil, err
	}
	dev := &Device{bus: b, typ: typ, serial: serial, log: d.Log, submitOv: submitEv}
	if typ == targetX360 {
		dev.submitCode, dev.submit = ioctlXUSBSubmit, header(sizeXUSBSubmit, serial)
	} else {
		dev.submitCode, dev.submit = ioctlDS4Submit, header(sizeDS4Submit, serial)
	}
	if err := dev.Apply(gamepad.State{}); err != nil {
		dev.Close()
		return nil, fmt.Errorf("vigem: initial report: %w", err)
	}
	dev.info = dev.describe()
	if p.Rumble {
		dev.rumble = make(chan gamepad.Rumble, 8)
		dev.raw = make(chan gamepad.Rumble, 1)
		dev.notifyDone = make(chan struct{})
		dev.done = make(chan struct{})
		go dev.notifyLoop()
		go dev.rumbleLoop()
	}
	if d.Log != nil {
		d.Log.Debug("vigem device created", "name", name, "target", typ, "serial", serial)
	}
	return dev, nil
}

// plugin finds a free bus slot and plugs a target into it, following
// vigem_target_add: try serial numbers in turn, then wait until the device
// is ready to receive reports.
func plugin(b *bus, typ targetType) (uint32, error) {
	var lastErr error
	for serial := uint32(1); serial <= maxSerial; serial++ {
		req := header(sizePlugin, serial)
		binary.LittleEndian.PutUint32(req[8:], uint32(typ))
		// VendorId and ProductId stay zero: the bus then reports the real
		// controller's IDs, which XInput and games rely on.
		if _, err := b.ioctl(ioctlPlugin, req, nil); err != nil {
			lastErr = err
			continue
		}
		_, err := b.ioctl(ioctlWaitReady, header(sizeSerialReq, serial), nil)
		if err == nil || errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			// ERROR_INVALID_PARAMETER: bus older than v1.17, which has no
			// wait request; the plugin request itself waited.
			return serial, nil
		}
		_, _ = b.ioctl(ioctlUnplug, header(sizeSerialReq, serial), nil)
		return 0, fmt.Errorf("vigem: wait for device: %w", err)
	}
	return 0, fmt.Errorf("vigem: no free bus slot: %v", lastErr)
}

// Device is one ViGEmBus controller.
type Device struct {
	bus    *bus
	typ    targetType
	serial uint32
	log    *slog.Logger
	info   string

	mu         sync.Mutex // guards submit, last and closed
	submitCode uint32
	submit     []byte
	submitOv   *windows.Overlapped
	last       []byte
	closed     bool

	rumble     chan gamepad.Rumble
	raw        chan gamepad.Rumble // latest motor state from notifyLoop
	notifyDone chan struct{}
	done       chan struct{}
}

// Apply submits a report for s. Unchanged reports are skipped.
func (d *Device) Apply(s gamepad.State) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return os.ErrClosed
	}
	var r []byte
	if d.typ == targetX360 {
		a := xusbReport(s)
		r = a[:]
	} else {
		a := ds4Report(s)
		r = a[:]
	}
	if d.last != nil && string(d.last) == string(r) {
		return nil
	}
	copy(d.submit[8:], r)
	if _, err := d.bus.ioctlOv(d.submitCode, d.submit, nil, d.submitOv); err != nil {
		return fmt.Errorf("vigem submit: %w", err)
	}
	d.last = append(d.last[:0], r...)
	return nil
}

func (d *Device) Rumble() <-chan gamepad.Rumble { return d.rumble }

// Info returns e.g. "Xbox 360 #2, XInput player 1".
func (d *Device) Info() string { return d.info }

func (d *Device) describe() string {
	s := fmt.Sprintf("%s #%d", d.typ, d.serial)
	if d.typ != targetX360 {
		return s
	}
	// XInput assigns the player slot shortly after the device appears.
	for range 10 {
		buf := header(sizeUserIndex, d.serial)
		if _, err := d.bus.ioctl(ioctlXUSBUserIdx, buf, buf); err == nil {
			return fmt.Sprintf("%s, XInput player %d", s, binary.LittleEndian.Uint32(buf[8:])+1)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return s
}

// Close unplugs the controller.
func (d *Device) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	_, err := d.bus.ioctl(ioctlUnplug, header(sizeSerialReq, d.serial), nil)
	d.mu.Unlock()
	// Abort the pending notification request, if any.
	_ = windows.CancelIoEx(d.bus.h, nil)
	if d.done != nil {
		<-d.done
	}
	closeHandle(d.submitOv.HEvent)
	d.bus.close()
	if err != nil {
		return fmt.Errorf("vigem unplug: %w", err)
	}
	return nil
}

func (d *Device) isClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closed
}

// notifyLoop keeps one notification request pending at a time. The bus
// completes it whenever a game changes the motor (or, for DS4, lightbar)
// state.
func (d *Device) notifyLoop() {
	defer close(d.notifyDone)
	defer close(d.raw)
	ov, err := newOverlapped()
	if err != nil {
		d.logf("create event", err)
		return
	}
	defer closeHandle(ov.HEvent)
	code, size := ioctlXUSBNotify, sizeXUSBNotify
	if d.typ == targetDS4 {
		code, size = ioctlDS4Notify, sizeDS4Notify
	}
	buf := make([]byte, size)
	var prev gamepad.Rumble
	first := true
	for {
		clear(buf)
		binary.LittleEndian.PutUint32(buf[0:], uint32(size))
		binary.LittleEndian.PutUint32(buf[4:], d.serial)
		_, err := d.bus.ioctlOv(code, buf, buf, ov)
		if d.isClosed() {
			return
		}
		if err != nil {
			if errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_OPERATION_ABORTED) {
				return
			}
			d.logf("notification", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		var r gamepad.Rumble
		if d.typ == targetX360 {
			r = gamepad.Rumble{Strong: motor(buf[8]), Weak: motor(buf[9])}
		} else {
			r = gamepad.Rumble{Strong: motor(buf[9]), Weak: motor(buf[8])}
		}
		if r == prev && !first {
			continue // e.g. a lightbar or LED change
		}
		prev, first = r, false
		select { // keep only the latest state
		case <-d.raw:
		default:
		}
		d.raw <- r
	}
}

// rumbleRenew re-sends an ongoing rumble. XInput vibration lasts until the
// game changes it, while a phone vibrates for a set time.
const rumbleRenew = 750 * time.Millisecond

// rumbleLoop forwards motor changes to the Rumble channel, renewing them
// while they last.
func (d *Device) rumbleLoop() {
	defer close(d.done)
	defer close(d.rumble)
	t := time.NewTicker(rumbleRenew)
	defer t.Stop()
	var cur gamepad.Rumble
	send := func(r gamepad.Rumble) {
		select {
		case d.rumble <- r:
		default: // a slow consumer must never block the bus
		}
	}
	for {
		select {
		case r, ok := <-d.raw:
			if !ok {
				<-d.notifyDone
				return
			}
			cur = r
			send(r)
			t.Reset(rumbleRenew)
		case <-t.C:
			if cur != (gamepad.Rumble{}) {
				send(cur)
			}
		}
	}
}

func (d *Device) logf(op string, err error) {
	if d.log != nil {
		d.log.Warn("vigem", "op", op, "err", err)
	}
}

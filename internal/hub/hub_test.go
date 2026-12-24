package hub

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/0mlml/kaketus/internal/config"
	"github.com/0mlml/kaketus/internal/gamepad"
	"github.com/0mlml/kaketus/internal/gamepad/fake"
	"github.com/0mlml/kaketus/internal/layout"
	"github.com/0mlml/kaketus/internal/protocol"
	"github.com/0mlml/kaketus/internal/transport"
)

// pipeConn is an in-memory transport.Conn. The test drives the client side
// through in (client→server) and out (server→client).
type pipeConn struct {
	in     chan msg
	out    chan msg
	closed chan struct{}
	once   sync.Once
}

type msg struct {
	typ  transport.MessageType
	data []byte
}

func newPipe() *pipeConn {
	return &pipeConn{in: make(chan msg, 64), out: make(chan msg, 64), closed: make(chan struct{})}
}

func (c *pipeConn) Read(ctx context.Context) (transport.MessageType, []byte, error) {
	select {
	case m := <-c.in:
		return m.typ, m.data, nil
	case <-c.closed:
		return 0, nil, io.EOF
	case <-ctx.Done():
		return 0, nil, ctx.Err()
	}
}

func (c *pipeConn) Write(ctx context.Context, typ transport.MessageType, data []byte) error {
	select {
	case <-c.closed:
		return errors.New("closed")
	default:
	}
	select {
	case c.out <- msg{typ, data}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *pipeConn) Close(string) error {
	c.once.Do(func() { close(c.closed) })
	return nil
}
func (c *pipeConn) RemoteAddr() string { return "test" }
func (c *pipeConn) Kind() string       { return "test" }

func (c *pipeConn) sendJSON(v any) {
	b, _ := json.Marshal(v)
	c.in <- msg{transport.Text, b}
}

func (c *pipeConn) sendInput(seq uint16, s gamepad.State) {
	c.in <- msg{transport.Binary, protocol.InputFrame{Seq: seq, State: s}.Encode()}
}

// expect reads server messages until one of type typ arrives.
func (c *pipeConn) expect(t *testing.T, typ string) map[string]any {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case m := <-c.out:
			var v map[string]any
			_ = json.Unmarshal(m.data, &v)
			if v["type"] == typ {
				return v
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %q", typ)
		}
	}
}

type env struct {
	hub      *Hub
	drv      *fake.Driver
	settings *config.SettingsStore
	layouts  *layout.Store
}

func newEnv(t *testing.T, grace time.Duration) *env {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	dir := t.TempDir()
	cfg := &config.Config{DataDir: dir, PIN: "1234"}
	st, err := config.OpenSettings(cfg, layout.DefaultID)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := layout.Open(dir+"/layouts", log)
	if err != nil {
		t.Fatal(err)
	}
	drv := &fake.Driver{}
	h := New(Options{Driver: drv, Layouts: ls, Settings: st, Log: log, Grace: grace, InputTimeout: 300 * time.Millisecond})
	t.Cleanup(h.Close)
	return &env{h, drv, st, ls}
}

func (e *env) connect(t *testing.T, hello protocol.Hello) (*pipeConn, map[string]any) {
	t.Helper()
	c := newPipe()
	go e.hub.Serve(context.Background(), c)
	hello.Type, hello.V = protocol.TypeHello, protocol.Version
	c.sendJSON(hello)
	select {
	case m := <-c.out:
		var v map[string]any
		_ = json.Unmarshal(m.data, &v)
		return c, v
	case <-time.After(2 * time.Second):
		t.Fatal("no reply to hello")
	}
	return nil, nil
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestJoinAndInput(t *testing.T) {
	e := newEnv(t, time.Minute)
	c, w := e.connect(t, protocol.Hello{PIN: "1234", Name: "Ada"})
	if w["type"] != protocol.TypeWelcome || w["slot"].(float64) != 1 || w["name"] != "Ada" {
		t.Fatalf("welcome = %v", w)
	}
	devs := e.drv.Open()
	if len(devs) != 1 || devs[0].Profile.ID != "xbox360" {
		t.Fatalf("devices = %v", devs)
	}
	s := gamepad.State{Buttons: 1 << gamepad.BtnA, LX: 1000}
	c.sendInput(1, s)
	waitFor(t, "input applied", func() bool { return devs[0].State() == s })

	// A stale frame must be ignored.
	c.sendInput(0, gamepad.State{})
	c.sendInput(2, s) // duplicate state, newer seq: no-op
	time.Sleep(20 * time.Millisecond)
	if devs[0].State() != s {
		t.Fatal("stale frame applied")
	}
}

func TestRefusals(t *testing.T) {
	e := newEnv(t, time.Minute)
	if _, v := e.connect(t, protocol.Hello{PIN: "0000"}); v["code"] != protocol.ErrBadPIN {
		t.Fatalf("bad pin: %v", v)
	}
	_, _ = e.settings.Update(func(s *config.Settings) error { s.JoinLocked = true; return nil })
	if _, v := e.connect(t, protocol.Hello{PIN: "1234"}); v["code"] != protocol.ErrLocked {
		t.Fatalf("locked: %v", v)
	}
	_, _ = e.settings.Update(func(s *config.Settings) error { s.JoinLocked = false; s.MaxPlayers = 1; return nil })
	e.connect(t, protocol.Hello{PIN: "1234"})
	if _, v := e.connect(t, protocol.Hello{PIN: "1234"}); v["code"] != protocol.ErrFull {
		t.Fatalf("full: %v", v)
	}
}

func TestReconnectKeepsSlot(t *testing.T) {
	e := newEnv(t, time.Minute)
	e.connect(t, protocol.Hello{PIN: "1234", Name: "One"})
	c2, w2 := e.connect(t, protocol.Hello{PIN: "1234", Name: "Two"})
	token := w2["token"].(string)

	c2.sendInput(1, gamepad.State{Buttons: 1 << gamepad.BtnB})
	waitFor(t, "input", func() bool { return e.drv.Open()[1].State().Pressed(gamepad.BtnB) })
	c2.Close("")
	waitFor(t, "disconnect", func() bool { return !e.hub.Players()[1].Connected })
	if !e.drv.Open()[1].State().IsNeutral() {
		t.Fatal("inputs not released on disconnect")
	}
	if len(e.drv.Open()) != 2 {
		t.Fatal("device removed during grace period")
	}

	// Without a token (and without PIN) the reload must not steal slot 2.
	_, w := e.connect(t, protocol.Hello{Token: token})
	if w["type"] != protocol.TypeWelcome || w["slot"].(float64) != 2 || w["resumed"] != true {
		t.Fatalf("resume = %v", w)
	}
	if len(e.drv.Devices()) != 2 {
		t.Fatal("device recreated on resume")
	}
}

func TestGraceExpiry(t *testing.T) {
	e := newEnv(t, 50*time.Millisecond)
	c, _ := e.connect(t, protocol.Hello{PIN: "1234"})
	c.Close("")
	waitFor(t, "slot release", func() bool { return len(e.hub.Players()) == 0 })
	if len(e.drv.Open()) != 0 {
		t.Fatal("device not closed")
	}
}

func TestKick(t *testing.T) {
	e := newEnv(t, time.Minute)
	c, w := e.connect(t, protocol.Hello{PIN: "1234"})
	if err := e.hub.Kick(w["playerId"].(string)); err != nil {
		t.Fatal(err)
	}
	c.expect(t, protocol.TypeKicked)
	if len(e.hub.Players()) != 0 || len(e.drv.Open()) != 0 {
		t.Fatal("kick did not remove player")
	}
	// The old token must no longer work.
	if _, v := e.connect(t, protocol.Hello{Token: w["token"].(string)}); v["code"] != protocol.ErrBadPIN {
		t.Fatalf("kicked token accepted: %v", v)
	}
}

func TestLayoutProfileChangeRecreatesDevice(t *testing.T) {
	e := newEnv(t, time.Minute)
	c, w := e.connect(t, protocol.Hello{PIN: "1234"})
	ds, _ := e.layouts.Get("full")
	ds.ID, ds.Name, ds.Profile = "ds", "DS", "dualshock4"
	if _, err := e.layouts.Save(ds); err != nil {
		t.Fatal(err)
	}
	if err := e.hub.SetLayout(w["playerId"].(string), "ds"); err != nil {
		t.Fatal(err)
	}
	msg := c.expect(t, protocol.TypeLayout)
	if msg["layout"].(map[string]any)["id"] != "ds" {
		t.Fatalf("layout msg = %v", msg)
	}
	open := e.drv.Open()
	if len(open) != 1 || open[0].Profile.ID != "dualshock4" {
		t.Fatalf("device not recreated: %v", open)
	}

	// Editing the layout pushes the new version.
	ds.Name = "DS v2"
	if _, err := e.layouts.Save(ds); err != nil {
		t.Fatal(err)
	}
	if v := c.expect(t, protocol.TypeLayout)["layout"].(map[string]any)["version"]; v.(float64) != 2 {
		t.Fatalf("version = %v", v)
	}
}

func TestSwapSlots(t *testing.T) {
	e := newEnv(t, time.Minute)
	_, w1 := e.connect(t, protocol.Hello{PIN: "1234", Name: "A"})
	c2, _ := e.connect(t, protocol.Hello{PIN: "1234", Name: "B"})
	if err := e.hub.SetSlot(w1["playerId"].(string), 2); err != nil {
		t.Fatal(err)
	}
	if v := c2.expect(t, protocol.TypePlayer); v["slot"].(float64) != 1 {
		t.Fatalf("B not moved: %v", v)
	}
	ps := e.hub.Players()
	if ps[0].Name != "B" || ps[1].Name != "A" {
		t.Fatalf("order = %s, %s", ps[0].Name, ps[1].Name)
	}
	open := e.drv.Open()
	if len(open) != 2 || open[0].Name != DeviceName(1) || open[1].Name != DeviceName(2) {
		t.Fatalf("devices not recreated in order")
	}
}

func TestInputTimeoutReleases(t *testing.T) {
	e := newEnv(t, time.Minute)
	c, _ := e.connect(t, protocol.Hello{PIN: "1234"})
	c.sendInput(1, gamepad.State{Buttons: 1 << gamepad.BtnA})
	dev := e.drv.Open()[0]
	waitFor(t, "press", func() bool { return dev.State().Pressed(gamepad.BtnA) })
	waitFor(t, "watchdog release", func() bool { return dev.State().IsNeutral() })
}

func TestRumbleForwarded(t *testing.T) {
	e := newEnv(t, time.Minute)
	c, _ := e.connect(t, protocol.Hello{PIN: "1234"})
	e.drv.Open()[0].SendRumble(gamepad.Rumble{Strong: 65535, Duration: 200 * time.Millisecond})
	v := c.expect(t, protocol.TypeRumble)
	if v["strong"].(float64) != 1 || v["ms"].(float64) != 200 {
		t.Fatalf("rumble = %v", v)
	}
}

func TestPing(t *testing.T) {
	e := newEnv(t, time.Minute)
	c, _ := e.connect(t, protocol.Hello{PIN: "1234"})
	c.sendJSON(protocol.Ping{Type: protocol.TypePing, T: 42})
	if v := c.expect(t, protocol.TypePong); v["t"].(float64) != 42 {
		t.Fatalf("pong = %v", v)
	}
}

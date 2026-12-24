// Package hub is the core of kaketus. It owns the players, assigns them to
// numbered slots, creates one virtual device per player, routes input from
// clients to devices and rumble back, and applies admin actions.
//
// The hub knows nothing about HTTP: clients arrive as transport.Conn values
// through Serve, which keeps alternative transports (such as a relay for
// remote play) possible without touching this package.
package hub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/0mlml/kaketus/internal/config"
	"github.com/0mlml/kaketus/internal/gamepad"
	"github.com/0mlml/kaketus/internal/layout"
	"github.com/0mlml/kaketus/internal/protocol"
	"github.com/0mlml/kaketus/internal/transport"
)

// Options configure a Hub.
type Options struct {
	Driver   gamepad.Driver
	Layouts  *layout.Store
	Settings *config.SettingsStore
	Log      *slog.Logger
	// Grace is how long a disconnected player keeps its slot and device.
	Grace time.Duration
	// InputTimeout releases all inputs of a player whose client stops
	// sending while something is held (e.g. the phone lost WiFi).
	InputTimeout time.Duration
	// IdleTimeout closes connections that send nothing at all; clients
	// ping every few seconds.
	IdleTimeout time.Duration
	// HelloTimeout bounds the wait for the first message.
	HelloTimeout  time.Duration
	ServerVersion string
}

// Hub manages players.
type Hub struct {
	opt Options
	log *slog.Logger

	mu      sync.Mutex
	players map[string]*Player // by ID
	byToken map[string]*Player
	closed  bool

	stop chan struct{}
	wg   sync.WaitGroup
}

// Player is one connected (or recently disconnected) controller.
type Player struct {
	ID    string
	token string

	// Guarded by Hub.mu.
	slot           int
	name           string
	layoutOverride string
	sess           *session
	remote, kind   string
	joinedAt       time.Time
	graceTimer     *time.Timer
	sentLayout     string // "id@version" last pushed to the client

	// Guarded by mu. Lock order: Hub.mu before Player.mu.
	mu        sync.Mutex
	dev       gamepad.Device
	profileID string
	devErr    string
	state     gamepad.State
	lastSeq   uint16
	haveSeq   bool
	lastInput time.Time
}

// New creates a Hub and starts its background watchdog.
func New(opt Options) *Hub {
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	if opt.InputTimeout == 0 {
		opt.InputTimeout = 1500 * time.Millisecond
	}
	if opt.IdleTimeout == 0 {
		opt.IdleTimeout = 15 * time.Second
	}
	if opt.HelloTimeout == 0 {
		opt.HelloTimeout = 10 * time.Second
	}
	h := &Hub{
		opt:     opt,
		log:     opt.Log,
		players: map[string]*Player{},
		byToken: map[string]*Player{},
		stop:    make(chan struct{}),
	}
	opt.Layouts.Subscribe(func(string) { h.Refresh() })
	opt.Settings.Subscribe(func(config.Settings) { h.Refresh() })
	h.wg.Add(1)
	go h.watchdog()
	return h
}

// Close disconnects everyone and removes all devices.
func (h *Hub) Close() {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	h.closed = true
	ps := h.sortedLocked()
	for _, p := range ps {
		h.removeLocked(p, "server shutting down")
	}
	h.mu.Unlock()
	close(h.stop)
	h.wg.Wait()
}

// ---- connection handling ----

// joinError is a refusal sent to the client before closing.
type joinError struct{ code, msg string }

func (e *joinError) Error() string { return e.msg }

// Serve runs one client connection until it ends. It blocks.
func (h *Hub) Serve(ctx context.Context, conn transport.Conn) {
	hello, err := h.readHello(ctx, conn)
	if err != nil {
		h.refuse(ctx, conn, &joinError{protocol.ErrProtocol, err.Error()})
		return
	}
	p, sess, resumed, err := h.join(hello, conn)
	if err != nil {
		var je *joinError
		if !errors.As(err, &je) {
			je = &joinError{protocol.ErrInternal, err.Error()}
		}
		h.refuse(ctx, conn, je)
		return
	}
	defer h.detach(p, sess)

	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		sess.writer(ctx)
	}()
	h.sendWelcome(p, sess, resumed)
	h.log.Info("player joined", "slot", p.slotSnapshot(h), "name", hello.Name, "remote", conn.RemoteAddr(), "resumed", resumed)

	for {
		rctx, cancel := context.WithTimeout(ctx, h.opt.IdleTimeout)
		typ, data, err := conn.Read(rctx)
		cancel()
		if err != nil {
			return
		}
		switch typ {
		case transport.Binary:
			f, err := protocol.DecodeInput(data)
			if err != nil {
				continue
			}
			h.input(p, f)
		case transport.Text:
			h.control(p, sess, data)
		}
	}
}

func (h *Hub) readHello(ctx context.Context, conn transport.Conn) (*protocol.Hello, error) {
	ctx, cancel := context.WithTimeout(ctx, h.opt.HelloTimeout)
	defer cancel()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		return nil, fmt.Errorf("no hello: %w", err)
	}
	var hello protocol.Hello
	if typ != transport.Text || json.Unmarshal(data, &hello) != nil || hello.Type != protocol.TypeHello {
		return nil, errors.New("first message must be hello")
	}
	if hello.V != protocol.Version {
		return nil, fmt.Errorf("unsupported protocol version %d (server speaks %d); reload the page", hello.V, protocol.Version)
	}
	return &hello, nil
}

func (h *Hub) refuse(ctx context.Context, conn transport.Conn, je *joinError) {
	b, _ := json.Marshal(protocol.Error{Type: protocol.TypeError, Code: je.code, Message: je.msg})
	wctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	_ = conn.Write(wctx, transport.Text, b)
	_ = conn.Close(je.code)
}

func (h *Hub) join(hello *protocol.Hello, conn transport.Conn) (*Player, *session, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, nil, false, &joinError{protocol.ErrInternal, "server is shutting down"}
	}
	sess := newSession(conn)

	if p := h.byToken[hello.Token]; hello.Token != "" && p != nil {
		if p.graceTimer != nil {
			p.graceTimer.Stop()
			p.graceTimer = nil
		}
		if p.sess != nil {
			p.sess.closeWith(protocol.Kicked{Type: protocol.TypeKicked, Reason: "Connected from another tab or device."})
		}
		p.sess = sess
		p.remote, p.kind = conn.RemoteAddr(), conn.Kind()
		p.sentLayout = ""
		p.mu.Lock()
		p.haveSeq = false // a reloaded client restarts its sequence numbers
		p.mu.Unlock()
		h.ensureDeviceLocked(p)
		return p, sess, true, nil
	}

	st := h.opt.Settings.Get()
	if hello.PIN != st.PIN {
		return nil, nil, false, &joinError{protocol.ErrBadPIN, "Wrong PIN."}
	}
	if st.JoinLocked {
		return nil, nil, false, &joinError{protocol.ErrLocked, "Joining is locked by the host."}
	}
	slot := h.freeSlotLocked(st.MaxPlayers)
	if slot == 0 {
		return nil, nil, false, &joinError{protocol.ErrFull, fmt.Sprintf("All %d player slots are taken.", st.MaxPlayers)}
	}
	p := &Player{
		ID:       randomHex(6),
		token:    randomHex(16),
		slot:     slot,
		name:     cleanName(hello.Name, slot),
		sess:     sess,
		remote:   conn.RemoteAddr(),
		kind:     conn.Kind(),
		joinedAt: time.Now(),
	}
	h.ensureDeviceLocked(p)
	h.players[p.ID] = p
	h.byToken[p.token] = p
	return p, sess, false, nil
}

func (h *Hub) freeSlotLocked(max int) int {
	used := map[int]bool{}
	for _, p := range h.players {
		used[p.slot] = true
	}
	for s := 1; s <= max; s++ {
		if !used[s] {
			return s
		}
	}
	return 0
}

// detach is called when a session ends. The player keeps its slot for the
// grace period so a reloading phone gets the same player number back.
func (h *Hub) detach(p *Player, sess *session) {
	sess.close()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.players[p.ID] != p || p.sess != sess {
		return // already removed or replaced by a newer session
	}
	p.sess = nil
	p.neutralize()
	h.log.Info("player disconnected", "slot", p.slot, "name", p.name, "grace", h.opt.Grace)
	if h.opt.Grace <= 0 {
		h.removeLocked(p, "")
		return
	}
	p.graceTimer = time.AfterFunc(h.opt.Grace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.players[p.ID] == p && p.sess == nil {
			h.log.Info("player slot released", "slot", p.slot, "name", p.name)
			h.removeLocked(p, "")
		}
	})
}

// removeLocked deletes p and its device. If reason is non-empty and the
// player is connected it is told it was kicked.
func (h *Hub) removeLocked(p *Player, reason string) {
	delete(h.players, p.ID)
	delete(h.byToken, p.token)
	if p.graceTimer != nil {
		p.graceTimer.Stop()
	}
	if p.sess != nil {
		if reason != "" {
			p.sess.closeWith(protocol.Kicked{Type: protocol.TypeKicked, Reason: reason})
		} else {
			p.sess.close()
		}
		p.sess = nil
	}
	p.mu.Lock()
	p.closeDeviceLocked()
	p.mu.Unlock()
}

func (h *Hub) control(p *Player, sess *session, data []byte) {
	var env protocol.Envelope
	if json.Unmarshal(data, &env) != nil {
		return
	}
	switch env.Type {
	case protocol.TypePing:
		var ping protocol.Ping
		_ = json.Unmarshal(data, &ping)
		sess.send(protocol.Ping{Type: protocol.TypePong, T: ping.T})
	case protocol.TypeRename:
		var r protocol.Rename
		if json.Unmarshal(data, &r) == nil {
			_ = h.Rename(p.ID, r.Name)
		}
	}
}

func (h *Hub) sendWelcome(p *Player, sess *session, resumed bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.effectiveLayoutLocked(p)
	raw, _ := json.Marshal(l)
	p.sentLayout = layoutKey(l)
	sess.send(protocol.Welcome{
		Type: protocol.TypeWelcome, V: protocol.Version,
		PlayerID: p.ID, Token: p.token, Slot: p.slot, Name: p.name,
		Resumed: resumed, Layout: raw, Server: h.opt.ServerVersion,
	})
}

// ---- input ----

func (h *Hub) input(p *Player, f protocol.InputFrame) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.haveSeq && !protocol.SeqNewer(f.Seq, p.lastSeq) {
		return // stale or duplicate frame
	}
	p.lastSeq, p.haveSeq = f.Seq, true
	p.lastInput = time.Now()
	if f.State == p.state {
		return
	}
	p.state = f.State
	if p.dev != nil {
		if err := p.dev.Apply(f.State); err != nil {
			h.log.Warn("device apply failed", "player", p.ID, "err", err)
		}
	}
}

// neutralize releases every input. Caller must not hold p.mu.
func (p *Player) neutralize() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = gamepad.State{}
	if p.dev != nil {
		_ = p.dev.Apply(gamepad.State{})
	}
}

func (h *Hub) watchdog() {
	defer h.wg.Done()
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-h.stop:
			return
		case now := <-t.C:
			h.mu.Lock()
			for _, p := range h.players {
				p.mu.Lock()
				if !p.state.IsNeutral() && now.Sub(p.lastInput) > h.opt.InputTimeout {
					p.state = gamepad.State{}
					if p.dev != nil {
						_ = p.dev.Apply(gamepad.State{})
					}
				}
				p.mu.Unlock()
			}
			h.mu.Unlock()
		}
	}
}

// ---- devices and layouts ----

func (h *Hub) effectiveLayoutLocked(p *Player) *layout.Layout {
	if p.layoutOverride != "" {
		if l, ok := h.opt.Layouts.Get(p.layoutOverride); ok {
			return l
		}
	}
	if l, ok := h.opt.Layouts.Get(h.opt.Settings.Get().ActiveLayout); ok {
		return l
	}
	l, _ := h.opt.Layouts.Get(layout.DefaultID)
	return l
}

func layoutKey(l *layout.Layout) string { return fmt.Sprintf("%s@%d", l.ID, l.Version) }

// DeviceName is the OS-visible name of the device for slot.
func DeviceName(slot int) string { return fmt.Sprintf("Kaketus Player %d", slot) }

// ensureDeviceLocked makes sure p has a device matching its layout's profile.
func (h *Hub) ensureDeviceLocked(p *Player) {
	prof := gamepad.ProfileByID(h.effectiveLayoutLocked(p).Profile)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dev != nil && p.profileID == prof.ID {
		return
	}
	p.closeDeviceLocked()
	h.createDeviceLocked(p, prof)
}

// createDeviceLocked requires Hub.mu and p.mu.
func (h *Hub) createDeviceLocked(p *Player, prof *gamepad.Profile) {
	dev, err := h.opt.Driver.Create(prof, DeviceName(p.slot))
	p.profileID = prof.ID
	if err != nil {
		p.devErr = err.Error()
		h.log.Error("create device", "slot", p.slot, "profile", prof.ID, "err", err)
		return
	}
	p.dev, p.devErr = dev, ""
	p.state = gamepad.State{}
	h.log.Debug("device created", "slot", p.slot, "profile", prof.ID, "info", dev.Info())
	if ch := dev.Rumble(); ch != nil {
		go h.forwardRumble(p, ch)
	}
}

func (p *Player) closeDeviceLocked() {
	if p.dev != nil {
		_ = p.dev.Apply(gamepad.State{})
		_ = p.dev.Close()
		p.dev = nil
	}
	p.state = gamepad.State{}
}

func (h *Hub) forwardRumble(p *Player, ch <-chan gamepad.Rumble) {
	for r := range ch {
		ms := int(r.Duration / time.Millisecond)
		if ms == 0 && (r.Strong > 0 || r.Weak > 0) {
			ms = 1000 // "until stopped": the client renews on the next event
		}
		msg := protocol.RumbleMsg{
			Type:   protocol.TypeRumble,
			Strong: float64(r.Strong) / 65535,
			Weak:   float64(r.Weak) / 65535,
			MS:     ms,
		}
		h.mu.Lock()
		if p.sess != nil {
			p.sess.send(msg)
		}
		h.mu.Unlock()
	}
}

// Refresh re-resolves every player's layout after a layout or settings
// change: devices whose profile changed are recreated and clients whose
// layout changed get the new one.
func (h *Hub) Refresh() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.sortedLocked() {
		h.ensureDeviceLocked(p)
		h.pushLayoutLocked(p)
	}
}

func (h *Hub) pushLayoutLocked(p *Player) {
	if p.sess == nil {
		return
	}
	l := h.effectiveLayoutLocked(p)
	if k := layoutKey(l); k != p.sentLayout {
		raw, _ := json.Marshal(l)
		p.sess.send(protocol.LayoutMsg{Type: protocol.TypeLayout, Layout: raw})
		p.sentLayout = k
	}
}

func (h *Hub) sortedLocked() []*Player {
	ps := make([]*Player, 0, len(h.players))
	for _, p := range h.players {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].slot < ps[j].slot })
	return ps
}

func (p *Player) slotSnapshot(h *Hub) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return p.slot
}

// ---- admin actions ----

// ErrNoPlayer is returned for unknown player IDs.
var ErrNoPlayer = errors.New("no such player")

func (h *Hub) get(id string) (*Player, error) {
	p, ok := h.players[id]
	if !ok {
		return nil, ErrNoPlayer
	}
	return p, nil
}

// Kick removes a player immediately.
func (h *Hub) Kick(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p, err := h.get(id)
	if err != nil {
		return err
	}
	h.log.Info("player kicked", "slot", p.slot, "name", p.name)
	h.removeLocked(p, "Removed by the host.")
	return nil
}

// KickAll removes every player.
func (h *Hub) KickAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.sortedLocked() {
		h.removeLocked(p, "Removed by the host.")
	}
}

// Rename changes a player's display name.
func (h *Hub) Rename(id, name string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p, err := h.get(id)
	if err != nil {
		return err
	}
	p.name = cleanName(name, p.slot)
	h.pushPlayerLocked(p)
	return nil
}

// SetLayout assigns a layout to one player; "" follows the active layout.
func (h *Hub) SetLayout(id, layoutID string) error {
	if layoutID != "" && !h.opt.Layouts.Exists(layoutID) {
		return layout.ErrNotFound
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	p, err := h.get(id)
	if err != nil {
		return err
	}
	p.layoutOverride = layoutID
	h.ensureDeviceLocked(p)
	h.pushLayoutLocked(p)
	return nil
}

// SetSlot moves a player to slot, swapping with whoever holds it, and then
// recreates all devices in slot order.
func (h *Hub) SetSlot(id string, slot int) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	p, err := h.get(id)
	if err != nil {
		return err
	}
	if slot < 1 || slot > config.MaxPlayersLimit {
		return fmt.Errorf("slot must be 1-%d", config.MaxPlayersLimit)
	}
	if slot == p.slot {
		return nil
	}
	for _, o := range h.players {
		if o.slot == slot {
			o.slot = p.slot
			h.pushPlayerLocked(o)
		}
	}
	p.slot = slot
	h.pushPlayerLocked(p)
	h.reorderLocked()
	return nil
}

// Reorder recreates every device in slot order. Most games number
// controllers by the order they appeared, so this lines player numbers in the
// game up with slot numbers.
func (h *Hub) Reorder() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reorderLocked()
}

func (h *Hub) reorderLocked() {
	ps := h.sortedLocked()
	for _, p := range ps {
		p.mu.Lock()
		p.closeDeviceLocked()
		p.mu.Unlock()
	}
	for _, p := range ps {
		prof := gamepad.ProfileByID(h.effectiveLayoutLocked(p).Profile)
		p.mu.Lock()
		h.createDeviceLocked(p, prof)
		p.mu.Unlock()
	}
}

func (h *Hub) pushPlayerLocked(p *Player) {
	if p.sess != nil {
		p.sess.send(protocol.PlayerMsg{Type: protocol.TypePlayer, Slot: p.slot, Name: p.name})
	}
}

// ---- snapshots ----

// PlayerInfo describes a player for the admin page.
type PlayerInfo struct {
	ID             string    `json:"id"`
	Slot           int       `json:"slot"`
	Name           string    `json:"name"`
	Connected      bool      `json:"connected"`
	Remote         string    `json:"remote"`
	Transport      string    `json:"transport"`
	Layout         string    `json:"layout"`
	LayoutOverride string    `json:"layoutOverride"`
	Profile        string    `json:"profile"`
	Device         string    `json:"device"`
	DeviceError    string    `json:"deviceError,omitempty"`
	JoinedAt       time.Time `json:"joinedAt"`
	State          StateInfo `json:"state"`
}

// StateInfo is a JSON-friendly gamepad.State.
type StateInfo struct {
	Pressed []string `json:"pressed"`
	LX      int16    `json:"lx"`
	LY      int16    `json:"ly"`
	RX      int16    `json:"rx"`
	RY      int16    `json:"ry"`
	LT      uint8    `json:"lt"`
	RT      uint8    `json:"rt"`
}

// Players returns all players ordered by slot.
func (h *Hub) Players() []PlayerInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]PlayerInfo, 0, len(h.players))
	for _, p := range h.sortedLocked() {
		l := h.effectiveLayoutLocked(p)
		info := PlayerInfo{
			ID: p.ID, Slot: p.slot, Name: p.name, Connected: p.sess != nil,
			Remote: p.remote, Transport: p.kind, Layout: l.ID,
			LayoutOverride: p.layoutOverride, JoinedAt: p.joinedAt,
		}
		p.mu.Lock()
		info.Profile = p.profileID
		info.DeviceError = p.devErr
		if p.dev != nil {
			info.Device = p.dev.Info()
		}
		s := p.state
		p.mu.Unlock()
		info.State = StateInfo{Pressed: []string{}, LX: s.LX, LY: s.LY, RX: s.RX, RY: s.RY, LT: s.LT, RT: s.RT}
		for _, b := range gamepad.AllButtons {
			if s.Pressed(b) {
				info.State.Pressed = append(info.State.Pressed, b.String())
			}
		}
		out = append(out, info)
	}
	return out
}

// ---- helpers ----

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// cleanName trims a user-supplied name to something displayable.
func cleanName(name string, slot int) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if r := []rune(name); len(r) > 24 {
		name = strings.TrimSpace(string(r[:24]))
	}
	if name == "" {
		name = fmt.Sprintf("Player %d", slot)
	}
	return name
}

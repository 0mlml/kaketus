// Package protocol defines the messages exchanged between a controller client
// (the phone web app) and the server. It is transport-independent: the same
// messages travel over a LAN WebSocket today and could travel through a relay
// later.
//
// Control messages are JSON text frames carrying a "type" field. Controller
// input is a compact binary frame (see InputFrame) that always carries the
// complete controller state plus a sequence number, so it tolerates loss and
// reordering.
package protocol

import (
	"encoding/binary"
	"encoding/json"
	"errors"

	"github.com/0mlml/kaketus/internal/gamepad"
)

// Version is the protocol version. Clients send it in Hello.
const Version = 1

// Message types.
const (
	TypeHello   = "hello"   // client → server: join or resume
	TypeWelcome = "welcome" // server → client: joined
	TypeError   = "error"   // server → client: request refused; connection closes
	TypeLayout  = "layout"  // server → client: assigned layout changed
	TypePlayer  = "player"  // server → client: slot or name changed
	TypeKicked  = "kicked"  // server → client: removed by admin; connection closes
	TypeRumble  = "rumble"  // server → client: vibrate
	TypePing    = "ping"    // client → server
	TypePong    = "pong"    // server → client
	TypeRename  = "rename"  // client → server
)

// Error codes sent in Error.Code.
const (
	ErrBadPIN   = "bad_pin"
	ErrFull     = "full"
	ErrLocked   = "locked"
	ErrProtocol = "protocol"
	ErrDevice   = "device"
	ErrReplaced = "replaced"
	ErrInternal = "internal"
)

// Envelope is used to peek at the type of an incoming JSON message.
type Envelope struct {
	Type string `json:"type"`
}

// Hello is the first message a client sends.
type Hello struct {
	Type  string `json:"type"`
	V     int    `json:"v"`
	PIN   string `json:"pin,omitempty"`
	Token string `json:"token,omitempty"` // reconnect token from an earlier Welcome
	Name  string `json:"name,omitempty"`
}

// Welcome confirms a join.
type Welcome struct {
	Type     string          `json:"type"`
	V        int             `json:"v"`
	PlayerID string          `json:"playerId"`
	Token    string          `json:"token"`
	Slot     int             `json:"slot"`
	Name     string          `json:"name"`
	Resumed  bool            `json:"resumed"`
	Layout   json.RawMessage `json:"layout"`
	Server   string          `json:"server"` // server version string
}

// Error reports a refusal.
type Error struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// LayoutMsg pushes a new layout.
type LayoutMsg struct {
	Type   string          `json:"type"`
	Layout json.RawMessage `json:"layout"`
}

// PlayerMsg updates the client's slot or name.
type PlayerMsg struct {
	Type string `json:"type"`
	Slot int    `json:"slot"`
	Name string `json:"name"`
}

// Kicked tells a client it was removed.
type Kicked struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

// RumbleMsg asks the client to vibrate. Strong and Weak are 0-1.
type RumbleMsg struct {
	Type   string  `json:"type"`
	Strong float64 `json:"strong"`
	Weak   float64 `json:"weak"`
	MS     int     `json:"ms"`
}

// Ping and Pong carry an opaque client timestamp for RTT measurement.
type Ping struct {
	Type string  `json:"type"`
	T    float64 `json:"t"`
}

// Rename asks to change the player's display name.
type Rename struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// Binary frame kinds (first byte of a binary message).
const (
	FrameInput byte = 0x01
)

// InputFrameSize is the size of an encoded InputFrame.
const InputFrameSize = 18

// InputFrame is the binary input message, little-endian:
//
//	0      kind (FrameInput)
//	1      flags (reserved, 0)
//	2-3    seq u16
//	4-7    buttons u32 (bit i = gamepad.Button(i))
//	8-15   LX, LY, RX, RY int16
//	16     LT u8
//	17     RT u8
type InputFrame struct {
	Seq   uint16
	State gamepad.State
}

var ErrBadFrame = errors.New("malformed input frame")

// Encode serializes f.
func (f InputFrame) Encode() []byte {
	b := make([]byte, InputFrameSize)
	b[0] = FrameInput
	binary.LittleEndian.PutUint16(b[2:], f.Seq)
	binary.LittleEndian.PutUint32(b[4:], f.State.Buttons)
	binary.LittleEndian.PutUint16(b[8:], uint16(f.State.LX))
	binary.LittleEndian.PutUint16(b[10:], uint16(f.State.LY))
	binary.LittleEndian.PutUint16(b[12:], uint16(f.State.RX))
	binary.LittleEndian.PutUint16(b[14:], uint16(f.State.RY))
	b[16] = f.State.LT
	b[17] = f.State.RT
	return b
}

// DecodeInput parses a binary input frame.
func DecodeInput(b []byte) (InputFrame, error) {
	if len(b) < InputFrameSize || b[0] != FrameInput {
		return InputFrame{}, ErrBadFrame
	}
	return InputFrame{
		Seq: binary.LittleEndian.Uint16(b[2:]),
		State: gamepad.State{
			Buttons: binary.LittleEndian.Uint32(b[4:]),
			LX:      int16(binary.LittleEndian.Uint16(b[8:])),
			LY:      int16(binary.LittleEndian.Uint16(b[10:])),
			RX:      int16(binary.LittleEndian.Uint16(b[12:])),
			RY:      int16(binary.LittleEndian.Uint16(b[14:])),
			LT:      b[16],
			RT:      b[17],
		}.Sanitize(),
	}, nil
}

// SeqNewer reports whether a is newer than b, accounting for wraparound.
func SeqNewer(a, b uint16) bool { return int16(a-b) > 0 }

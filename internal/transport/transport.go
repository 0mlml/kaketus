// Package transport abstracts the connection between a controller client and
// the hub. The hub only ever sees a Conn, so a new way of reaching players
// (for example a relay for remote play) only needs a new Conn implementation.
package transport

import "context"

// MessageType distinguishes text (JSON control) and binary (input) messages.
type MessageType int

const (
	Text MessageType = iota + 1
	Binary
)

// Conn is a message-oriented, bidirectional connection to one client.
// Read is called from a single goroutine; Write may be called concurrently
// with Read but not with itself.
type Conn interface {
	Read(ctx context.Context) (MessageType, []byte, error)
	Write(ctx context.Context, typ MessageType, data []byte) error
	// Close ends the connection. reason may be shown to the peer.
	Close(reason string) error
	// RemoteAddr describes the peer for display (e.g. "192.168.1.23").
	RemoteAddr() string
	// Kind names the transport, e.g. "lan".
	Kind() string
}

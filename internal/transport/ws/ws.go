// Package ws adapts a WebSocket connection to transport.Conn.
package ws

import (
	"context"
	"errors"
	"net"
	"net/http"

	"github.com/coder/websocket"

	"github.com/0mlml/kaketus/internal/transport"
)

// MaxMessageSize bounds incoming messages; control messages are tiny.
const MaxMessageSize = 16 << 10

// Conn wraps a *websocket.Conn.
type Conn struct {
	c      *websocket.Conn
	remote string
}

// Accept upgrades an HTTP request. Cross-origin connections are refused.
func Accept(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{})
	if err != nil {
		return nil, err
	}
	c.SetReadLimit(MaxMessageSize)
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return &Conn{c: c, remote: host}, nil
}

func (c *Conn) Read(ctx context.Context) (transport.MessageType, []byte, error) {
	typ, b, err := c.c.Read(ctx)
	if err != nil {
		return 0, nil, err
	}
	if typ == websocket.MessageBinary {
		return transport.Binary, b, nil
	}
	return transport.Text, b, nil
}

func (c *Conn) Write(ctx context.Context, typ transport.MessageType, data []byte) error {
	mt := websocket.MessageText
	if typ == transport.Binary {
		mt = websocket.MessageBinary
	}
	return c.c.Write(ctx, mt, data)
}

func (c *Conn) Close(reason string) error {
	err := c.c.Close(websocket.StatusNormalClosure, reason)
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (c *Conn) RemoteAddr() string { return c.remote }
func (c *Conn) Kind() string       { return "lan" }

// Raw exposes the underlying connection (used by the admin event stream).
func (c *Conn) Raw() *websocket.Conn { return c.c }

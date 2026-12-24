package hub

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/0mlml/kaketus/internal/transport"
)

// session is one live connection of a player. Outgoing messages go through a
// buffered queue drained by writer, so the hub never blocks on a slow phone.
type session struct {
	conn transport.Conn
	out  chan outMsg
	done chan struct{}
	once sync.Once
	mu   sync.Mutex
	// closing is set once a final message is queued; later sends are dropped.
	closing bool
}

type outMsg struct {
	data  []byte
	final bool // close the connection after writing
}

func newSession(conn transport.Conn) *session {
	return &session{conn: conn, out: make(chan outMsg, 32), done: make(chan struct{})}
}

// send queues a JSON message. If the queue is full the client is hopelessly
// behind and the connection is closed; it will reconnect.
func (s *session) send(v any) { s.enqueue(v, false) }

// closeWith queues a final message and closes the connection after it.
func (s *session) closeWith(v any) { s.enqueue(v, true) }

func (s *session) enqueue(v any, final bool) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return
	}
	if final {
		s.closing = true
	}
	select {
	case s.out <- outMsg{b, final}:
	default:
		s.closing = true
		go s.close()
	}
}

// close ends the session immediately.
func (s *session) close() {
	s.once.Do(func() {
		close(s.done)
		// A WebSocket close handshake can wait seconds for the peer, and
		// close is called with the hub lock held.
		go func() { _ = s.conn.Close("") }()
	})
}

func (s *session) writer(ctx context.Context) {
	for {
		select {
		case <-s.done:
			return
		case <-ctx.Done():
			return
		case m := <-s.out:
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := s.conn.Write(wctx, transport.Text, m.data)
			cancel()
			if err != nil || m.final {
				s.close()
				return
			}
		}
	}
}

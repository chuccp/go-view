package window

import (
	"sync"

	"github.com/chuccp/go-view/async"
)

// WindowMessage is the latest value for one topic on a Window message loop.
// Topic is the coalescing key, not a queue identity.
type WindowMessage struct {
	Topic   string
	Payload any
	Version uint64
}

// MessageLoop is a per-Window, non-blocking inbox. Send never waits for the
// consumer or the UI thread. Messages sharing a Topic are coalesced so the
// consumer observes only the newest pending value.
type MessageLoop struct {
	mu      sync.Mutex
	cond    *sync.Cond
	pending map[string]WindowMessage
	order   []string
	handler func(WindowMessage)
	version uint64
	closed  bool
	started bool
}

func newMessageLoop() *MessageLoop {
	m := &MessageLoop{pending: make(map[string]WindowMessage)}
	m.cond = sync.NewCond(&m.mu)
	m.started = true
	async.Go(func() error {
		m.run()
		return nil
	})
	return m
}

// SetHandler installs the single consumer for this Window. The handler runs on
// the Window message-loop goroutine and must update thread-safe state only.
func (m *MessageLoop) SetHandler(handler func(WindowMessage)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.handler = handler
	m.cond.Broadcast()
	m.mu.Unlock()
}

// Send replaces the pending value for topic and returns immediately. It never
// waits for the handler, another message or a display frame.
func (m *MessageLoop) Send(topic string, payload any) bool {
	if m == nil || topic == "" {
		return false
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return false
	}
	if _, exists := m.pending[topic]; !exists {
		m.order = append(m.order, topic)
	}
	m.version++
	m.pending[topic] = WindowMessage{
		Topic:   topic,
		Payload: payload,
		Version: m.version,
	}
	m.cond.Signal()
	m.mu.Unlock()
	return true
}

func (m *MessageLoop) run() {
	for {
		m.mu.Lock()
		for !m.closed && (m.handler == nil || len(m.order) == 0) {
			m.cond.Wait()
		}
		if m.closed {
			m.mu.Unlock()
			return
		}
		topics := append([]string(nil), m.order...)
		messages := make([]WindowMessage, 0, len(topics))
		for _, topic := range topics {
			if message, ok := m.pending[topic]; ok {
				messages = append(messages, message)
			}
		}
		m.order = nil
		clear(m.pending)
		handler := m.handler
		m.mu.Unlock()

		for _, message := range messages {
			if panicValue := safeCall(func() {
				handler(message)
			}); panicValue != nil {
				continue
			}
		}
	}
}

func (m *MessageLoop) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.handler = nil
	m.order = nil
	clear(m.pending)
	m.cond.Broadcast()
	m.mu.Unlock()
}

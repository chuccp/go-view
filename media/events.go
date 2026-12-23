package media

import (
	"sync"

	"github.com/chuccp/go-view/event"
)

type panicReporter interface {
	ReportPanic(any)
}

type playbackEventKind uint8

const (
	playbackStateEvent playbackEventKind = iota
	playbackCompletedEvent
	playbackErrorEvent
	playbackVideoSizeEvent
)

type playbackEventSubscription struct {
	hub  *playbackEventHub
	id   uint64
	kind playbackEventKind

	stateFn func(PlaybackState)
	doneFn  func()
	errorFn func(error)
	sizeFn  func(width, height int)

	paused bool
	closed bool
}

type playbackEventHub struct {
	mu           sync.Mutex
	next         uint64
	subs         []*playbackEventSubscription
	panicHandler func(any)
}

func (h *playbackEventHub) add(subscription *playbackEventSubscription) event.Subscription {
	h.mu.Lock()
	h.next++
	subscription.hub = h
	subscription.id = h.next
	h.subs = append(h.subs, subscription)
	h.mu.Unlock()
	return subscription
}

func (h *playbackEventHub) emit(fn func(*playbackEventSubscription)) {
	if h == nil {
		return
	}
	h.mu.Lock()
	subs := append([]*playbackEventSubscription(nil), h.subs...)
	h.mu.Unlock()
	for _, subscription := range subs {
		h.mu.Lock()
		active := !subscription.closed && !subscription.paused
		h.mu.Unlock()
		if active {
			h.invoke(func() { fn(subscription) })
		}
	}
}

func (h *playbackEventHub) invoke(fn func()) {
	defer func() {
		if recovered := recover(); recovered != nil {
			h.mu.Lock()
			handler := h.panicHandler
			h.mu.Unlock()
			if handler != nil {
				handler(recovered)
			}
		}
	}()
	fn()
}

func (h *playbackEventHub) emitState(state PlaybackState) {
	h.emit(func(s *playbackEventSubscription) {
		if s.kind == playbackStateEvent && s.stateFn != nil {
			s.stateFn(state)
		}
	})
}

func (h *playbackEventHub) emitCompleted() {
	h.emit(func(s *playbackEventSubscription) {
		if s.kind == playbackCompletedEvent && s.doneFn != nil {
			s.doneFn()
		}
	})
}

func (h *playbackEventHub) emitError(err error) {
	if err == nil {
		return
	}
	h.emit(func(s *playbackEventSubscription) {
		if s.kind == playbackErrorEvent && s.errorFn != nil {
			s.errorFn(err)
		}
	})
}

func (h *playbackEventHub) emitVideoSize(width, height int) {
	h.emit(func(s *playbackEventSubscription) {
		if s.kind == playbackVideoSizeEvent && s.sizeFn != nil {
			s.sizeFn(width, height)
		}
	})
}

func (s *playbackEventSubscription) State() event.SubscriptionState {
	if s == nil || s.hub == nil {
		return event.SubscriptionClosed
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if s.closed {
		return event.SubscriptionClosed
	}
	if s.paused {
		return event.SubscriptionPaused
	}
	return event.SubscriptionActive
}

func (s *playbackEventSubscription) Pause() bool {
	if s == nil || s.hub == nil {
		return false
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if s.closed {
		return false
	}
	s.paused = true
	return true
}

func (s *playbackEventSubscription) Resume() bool {
	if s == nil || s.hub == nil {
		return false
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if s.closed {
		return false
	}
	s.paused = false
	return true
}

func (s *playbackEventSubscription) Cancel() {
	if s == nil || s.hub == nil {
		return
	}
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for i, entry := range s.hub.subs {
		if entry == s {
			s.hub.subs = append(s.hub.subs[:i], s.hub.subs[i+1:]...)
			break
		}
	}
}

func (h *playbackEventHub) clear() {
	h.mu.Lock()
	for _, subscription := range h.subs {
		subscription.closed = true
	}
	h.subs = nil
	h.mu.Unlock()
}

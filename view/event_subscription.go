package view

import "github.com/chuccp/go-view/event"

type eventSubscription struct {
	owner  *View
	id     int
	typ    EventType
	fn     EventListener
	filter func(*Event) bool

	manualPaused bool
	closed       bool
}

// OnEvent registers a DOM-style listener and returns its lifecycle handle.
// Multiple listeners for the same event type run in registration order.
func (v *View) OnEvent(typ EventType, fn EventListener) event.Subscription {
	return v.Subscribe(typ, fn)
}

// Subscribe registers a DOM-style listener and returns its lifecycle handle.
func (v *View) Subscribe(typ EventType, fn EventListener) event.Subscription {
	if v == nil || fn == nil {
		return &eventSubscription{closed: true}
	}
	if typ == EventClick || typ == EventDblClick {
		v.clickable = true
	}
	v.eventMu.Lock()
	if v.listeners == nil {
		v.listeners = make(map[EventType][]listenerEntry)
	}
	v.listenerSeq++
	subscription := &eventSubscription{
		owner: v,
		id:    v.listenerSeq,
		typ:   typ,
		fn:    fn,
	}
	v.listeners[typ] = append(v.listeners[typ], listenerEntry{
		id:  subscription.id,
		sub: subscription,
	})
	v.eventMu.Unlock()
	return subscription
}

// SubscribeFilter registers a pre-handler filter and returns its lifecycle
// handle.
func (v *View) SubscribeFilter(
	typ EventType,
	fn func(*Event) bool,
) event.Subscription {
	if v == nil || fn == nil {
		return &eventSubscription{closed: true}
	}
	v.eventMu.Lock()
	v.filterSeq++
	subscription := &eventSubscription{
		owner:  v,
		id:     v.filterSeq,
		typ:    typ,
		filter: fn,
	}
	v.filters = append(v.filters, eventFilterEntry{
		id:  subscription.id,
		typ: typ,
		sub: subscription,
	})
	v.eventMu.Unlock()
	return subscription
}

func (s *eventSubscription) State() event.SubscriptionState {
	if s == nil || s.owner == nil {
		return event.SubscriptionClosed
	}
	s.owner.eventMu.Lock()
	defer s.owner.eventMu.Unlock()
	if s.closed {
		return event.SubscriptionClosed
	}
	if !s.owner.eventsActive || s.manualPaused {
		return event.SubscriptionPaused
	}
	return event.SubscriptionActive
}

func (s *eventSubscription) Pause() bool {
	if s == nil || s.owner == nil {
		return false
	}
	s.owner.eventMu.Lock()
	defer s.owner.eventMu.Unlock()
	if s.closed {
		return false
	}
	s.manualPaused = true
	return true
}

func (s *eventSubscription) Resume() bool {
	if s == nil || s.owner == nil {
		return false
	}
	s.owner.eventMu.Lock()
	defer s.owner.eventMu.Unlock()
	if s.closed {
		return false
	}
	s.manualPaused = false
	return s.owner.eventsActive
}

func (s *eventSubscription) Cancel() {
	if s == nil || s.owner == nil {
		return
	}
	owner := s.owner
	owner.eventMu.Lock()
	defer owner.eventMu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.filter != nil {
		for i, entry := range owner.filters {
			if entry.sub == s {
				owner.filters = append(owner.filters[:i], owner.filters[i+1:]...)
				break
			}
		}
		return
	}
	entries := owner.listeners[s.typ]
	for i, entry := range entries {
		if entry.sub == s {
			owner.listeners[s.typ] = append(entries[:i], entries[i+1:]...)
			break
		}
	}
	if len(owner.listeners[s.typ]) == 0 {
		delete(owner.listeners, s.typ)
	}
}

func (s *eventSubscription) activeLocked() bool {
	return s != nil && s.owner != nil && s.owner.eventsActive &&
		!s.manualPaused && !s.closed
}

func (s *eventSubscription) active() bool {
	if s == nil || s.owner == nil {
		return false
	}
	s.owner.eventMu.Lock()
	defer s.owner.eventMu.Unlock()
	return s.activeLocked()
}

func (s *eventSubscription) call(event *Event) {
	defer func() {
		if recovered := recover(); recovered != nil && s.owner != nil {
			if reporter, ok := s.owner.ctx.(PanicReporter); ok {
				reporter.ReportPanic(recovered)
			}
		}
	}()
	s.fn(event)
}

func (s *eventSubscription) callFilter(event *Event) (handled bool) {
	defer func() {
		if recovered := recover(); recovered != nil && s.owner != nil {
			if reporter, ok := s.owner.ctx.(PanicReporter); ok {
				reporter.ReportPanic(recovered)
			}
			handled = false
		}
	}()
	return s.filter(event)
}

func (v *View) setEventOwnerActive(active bool) {
	if v == nil {
		return
	}
	v.eventMu.Lock()
	v.eventsActive = active
	v.eventMu.Unlock()
}

func (v *View) closeEventSubscriptions() {
	if v == nil {
		return
	}
	v.eventMu.Lock()
	for typ, entries := range v.listeners {
		for _, entry := range entries {
			entry.sub.closed = true
		}
		delete(v.listeners, typ)
	}
	for _, entry := range v.filters {
		entry.sub.closed = true
	}
	v.filters = nil
	v.eventMu.Unlock()
}

func closeEventSubscriptionsInTree(root *View) {
	walkTree(root, func(v *View) {
		v.closeEventSubscriptions()
	})
}

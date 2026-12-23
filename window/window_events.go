package window

import (
	"sync"

	"github.com/chuccp/go-view/event"
)

// WindowEventType identifies one window lifecycle or presentation event.
// Applications may also use their own string values with WindowController.Emit.
type WindowEventType string

const (
	WindowEventAny                  WindowEventType = "*"
	WindowEventCreated              WindowEventType = "window.created"
	WindowEventShown                WindowEventType = "window.shown"
	WindowEventHidden               WindowEventType = "window.hidden"
	WindowEventFocused              WindowEventType = "window.focused"
	WindowEventBlurred              WindowEventType = "window.blurred"
	WindowEventMoved                WindowEventType = "window.moved"
	WindowEventResized              WindowEventType = "window.resized"
	WindowEventMinimized            WindowEventType = "window.minimized"
	WindowEventMaximized            WindowEventType = "window.maximized"
	WindowEventUnmaximized          WindowEventType = "window.unmaximized"
	WindowEventRestored             WindowEventType = "window.restored"
	WindowEventEnteredFullscreen    WindowEventType = "window.entered_fullscreen"
	WindowEventLeftFullscreen       WindowEventType = "window.left_fullscreen"
	WindowEventStateChanged         WindowEventType = "window.state_changed"
	WindowEventTitleChanged         WindowEventType = "window.title_changed"
	WindowEventThemeChanged         WindowEventType = "window.theme_changed"
	WindowEventLocaleChanged        WindowEventType = "window.locale_changed"
	WindowEventConfigurationChanged WindowEventType = "window.configuration_changed"
	WindowEventCloseRequested       WindowEventType = "window.close_requested"
	WindowEventClosed               WindowEventType = "window.closed"
)

// WindowEvent is delivered on the UI thread to listeners registered on a
// WindowController. Geometry and configuration are snapshots taken when the
// event is delivered.
type WindowEvent struct {
	Type       WindowEventType
	Controller *WindowController
	Context    *Context

	Configuration Configuration
	Visible       bool
	Focused       bool
	State         WindowState
	PreviousState WindowState

	X, Y           int
	Width, Height  int
	PreviousX      int
	PreviousY      int
	PreviousWidth  int
	PreviousHeight int

	Title  string
	Locale string

	// Data carries application-defined payloads for events emitted with
	// WindowController.Emit.
	Data any

	prevented bool
	stopped   bool
}

// PreventDefault cancels the event where the event supports cancellation.
// WindowEventCloseRequested is the cancellable built-in event.
func (e *WindowEvent) PreventDefault() {
	if e != nil {
		e.prevented = true
	}
}

// DefaultPrevented reports whether cancellation was requested.
func (e *WindowEvent) DefaultPrevented() bool {
	return e != nil && e.prevented
}

// StopPropagation prevents later listeners from receiving this event.
func (e *WindowEvent) StopPropagation() {
	if e != nil {
		e.stopped = true
	}
}

// PropagationStopped reports whether later listeners were skipped.
func (e *WindowEvent) PropagationStopped() bool {
	return e != nil && e.stopped
}

// WindowEventListener receives one window event on the UI thread.
type WindowEventListener func(*WindowEvent)

type windowEventSubscription struct {
	manager *windowEventDispatcher
	id      uint64
	typ     WindowEventType

	listener     WindowEventListener
	manualPaused bool
	ownerActive  bool
	closed       bool
}

type windowEventDispatcher struct {
	mu           sync.Mutex
	nextID       uint64
	subs         []*windowEventSubscription
	closed       bool
	panicHandler func(any)
}

func (d *windowEventDispatcher) add(
	typ WindowEventType,
	listener WindowEventListener,
) event.Subscription {
	if typ == "" || listener == nil {
		return &windowEventSubscription{closed: true}
	}
	d.mu.Lock()
	subscription := &windowEventSubscription{
		manager:     d,
		typ:         typ,
		listener:    listener,
		ownerActive: true,
	}
	if d.closed {
		subscription.closed = true
		d.mu.Unlock()
		return subscription
	}
	d.nextID++
	subscription.id = d.nextID
	d.subs = append(d.subs, subscription)
	d.mu.Unlock()
	return subscription
}

func (d *windowEventDispatcher) dispatch(event *WindowEvent) {
	if d == nil || event == nil {
		return
	}
	d.mu.Lock()
	entries := append([]*windowEventSubscription(nil), d.subs...)
	d.mu.Unlock()
	for _, entry := range entries {
		if entry.typ != WindowEventAny && entry.typ != event.Type {
			continue
		}
		d.mu.Lock()
		active := entry.ownerActive && !entry.manualPaused && !entry.closed && !d.closed
		d.mu.Unlock()
		if !active {
			continue
		}
		d.invoke(entry.listener, event)
		if event.stopped {
			return
		}
	}
}

func (d *windowEventDispatcher) invoke(
	listener WindowEventListener,
	event *WindowEvent,
) {
	defer func() {
		if recovered := recover(); recovered != nil {
			d.mu.Lock()
			handler := d.panicHandler
			d.mu.Unlock()
			if handler != nil {
				handler(recovered)
			}
		}
	}()
	listener(event)
}

func (d *windowEventDispatcher) setPanicHandler(handler func(any)) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.panicHandler = handler
	d.mu.Unlock()
}

func (d *windowEventDispatcher) hasListeners(typ WindowEventType) bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false
	}
	for _, entry := range d.subs {
		if (entry.typ == WindowEventAny || entry.typ == typ) &&
			entry.ownerActive && !entry.manualPaused && !entry.closed {
			return true
		}
	}
	return false
}

func (d *windowEventDispatcher) clear() {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.closed = true
	for _, subscription := range d.subs {
		subscription.closed = true
	}
	d.subs = nil
	d.mu.Unlock()
}

func (d *windowEventDispatcher) invalidateGeneration() {
	if d == nil {
		return
	}
	d.mu.Lock()
	for _, subscription := range d.subs {
		subscription.closed = true
	}
	d.subs = nil
	d.mu.Unlock()
}

func (s *windowEventSubscription) State() event.SubscriptionState {
	if s == nil || s.manager == nil {
		return event.SubscriptionClosed
	}
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	if s.closed || s.manager.closed {
		return event.SubscriptionClosed
	}
	if !s.ownerActive || s.manualPaused {
		return event.SubscriptionPaused
	}
	return event.SubscriptionActive
}

func (s *windowEventSubscription) Pause() bool {
	if s == nil || s.manager == nil {
		return false
	}
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	if s.closed || s.manager.closed {
		return false
	}
	s.manualPaused = true
	return true
}

func (s *windowEventSubscription) Resume() bool {
	if s == nil || s.manager == nil {
		return false
	}
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	if s.closed || s.manager.closed {
		return false
	}
	s.manualPaused = false
	return s.ownerActive
}

func (s *windowEventSubscription) Cancel() {
	if s == nil || s.manager == nil {
		return
	}
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for i, entry := range s.manager.subs {
		if entry == s {
			s.manager.subs = append(s.manager.subs[:i], s.manager.subs[i+1:]...)
			break
		}
	}
}

// OnEvent subscribes to one event type and returns a pause/resume/cancel
// handle. Multiple listeners run on the UI thread in registration order.
func (w *WindowController) OnEvent(
	typ WindowEventType,
	listener WindowEventListener,
) event.Subscription {
	if w == nil {
		return &windowEventSubscription{closed: true}
	}
	return w.events.add(typ, listener)
}

// OnAny subscribes to every built-in and application-defined window event.
func (w *WindowController) OnAny(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventAny, listener)
}

// Emit delivers an application-defined event through the same listener path
// as native window events. It must be called on the UI thread. Custom event
// types may use any non-empty string.
func (w *WindowController) Emit(event WindowEvent) bool {
	if w == nil || w.core == nil || w.core.destroyed || event.Type == "" {
		return false
	}
	event.Controller = w
	event.Context = w.core.ctx
	if !w.core.isUIThread() {
		return false
	}
	w.events.dispatch(&event)
	return true
}

// OnShow subscribes to the window becoming visible.
func (w *WindowController) OnShow(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventShown, listener)
}

// OnHide subscribes to the window becoming hidden or minimized.
func (w *WindowController) OnHide(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventHidden, listener)
}

// OnFocus subscribes to the window gaining native keyboard focus.
func (w *WindowController) OnFocus(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventFocused, listener)
}

// OnBlur subscribes to the window losing native keyboard focus.
func (w *WindowController) OnBlur(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventBlurred, listener)
}

// OnMove subscribes to native window position changes.
func (w *WindowController) OnMove(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventMoved, listener)
}

// OnResize subscribes to client-size and density changes.
func (w *WindowController) OnResize(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventResized, listener)
}

// OnMinimize subscribes to minimization.
func (w *WindowController) OnMinimize(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventMinimized, listener)
}

// OnMaximize subscribes to maximization.
func (w *WindowController) OnMaximize(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventMaximized, listener)
}

// OnUnmaximize subscribes to leaving the maximized state.
func (w *WindowController) OnUnmaximize(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventUnmaximized, listener)
}

// OnRestore subscribes to restoring from minimized state.
func (w *WindowController) OnRestore(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventRestored, listener)
}

// OnEnterFullscreen subscribes to entering fullscreen.
func (w *WindowController) OnEnterFullscreen(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventEnteredFullscreen, listener)
}

// OnLeaveFullscreen subscribes to leaving fullscreen.
func (w *WindowController) OnLeaveFullscreen(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventLeftFullscreen, listener)
}

// OnTitleChanged subscribes to title changes.
func (w *WindowController) OnTitleChanged(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventTitleChanged, listener)
}

// OnThemeChanged subscribes to theme replacements.
func (w *WindowController) OnThemeChanged(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventThemeChanged, listener)
}

// OnLocaleChanged subscribes to locale changes.
func (w *WindowController) OnLocaleChanged(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventLocaleChanged, listener)
}

// OnConfigurationChanged subscribes to effective window configuration changes.
func (w *WindowController) OnConfigurationChanged(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventConfigurationChanged, listener)
}

// OnCloseRequested subscribes to close requests. Calling PreventDefault on the
// event keeps the window open.
func (w *WindowController) OnCloseRequested(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventCloseRequested, listener)
}

// OnClosed subscribes to final window destruction.
func (w *WindowController) OnClosed(listener WindowEventListener) event.Subscription {
	return w.OnEvent(WindowEventClosed, listener)
}

func (w *WindowController) newEvent(typ WindowEventType) *WindowEvent {
	if w == nil || w.core == nil {
		return nil
	}
	cfg := w.core.configuration()
	x, y := w.Position()
	state := WindowNormal
	if backend := w.backend(); backend != nil {
		state = backend.WindowState()
	}
	return &WindowEvent{
		Type:          typ,
		Controller:    w,
		Context:       w.core.ctx,
		Configuration: cfg,
		Visible:       w.core.visible,
		Focused:       w.core.active,
		State:         state,
		X:             x,
		Y:             y,
		Width:         cfg.Width,
		Height:        cfg.Height,
		Title:         w.core.title,
		Locale:        cfg.Locale,
	}
}

func (w *WindowController) dispatchStateChanged(oldState, state WindowState) {
	if w == nil {
		return
	}
	emit := func(typ WindowEventType) {
		if !w.events.hasListeners(typ) {
			return
		}
		event := w.newEvent(typ)
		if event == nil {
			return
		}
		event.PreviousState = oldState
		w.events.dispatch(event)
	}
	if oldState == WindowMinimized && state != WindowMinimized {
		emit(WindowEventRestored)
	}
	if state == WindowMinimized {
		emit(WindowEventMinimized)
	}
	if state == WindowMaximized {
		emit(WindowEventMaximized)
	}
	if oldState == WindowMaximized && state != WindowMaximized && state != WindowFullscreen {
		emit(WindowEventUnmaximized)
	}
	if state == WindowFullscreen {
		emit(WindowEventEnteredFullscreen)
	}
	if oldState == WindowFullscreen && state != WindowFullscreen {
		emit(WindowEventLeftFullscreen)
	}
	emit(WindowEventStateChanged)
}

func (c *windowCore) emitWindowEvent(
	typ WindowEventType,
	update func(*WindowEvent),
) *WindowEvent {
	if c == nil || c.ctx == nil {
		return nil
	}
	controller := c.ctx.GetWindow()
	if controller == nil || !controller.events.hasListeners(typ) {
		return nil
	}
	event := controller.newEvent(typ)
	if event == nil {
		return nil
	}
	if update != nil {
		update(event)
	}
	controller.events.dispatch(event)
	return event
}

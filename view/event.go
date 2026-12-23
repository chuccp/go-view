package view

import "time"

// EventType follows DOM/JavaScript event names.
type EventType string

const (
	EventClick       EventType = "click"
	EventDblClick    EventType = "dblclick"
	EventLongPress   EventType = "longpress"
	EventMouseDown   EventType = "mousedown"
	EventMouseUp     EventType = "mouseup"
	EventMouseMove   EventType = "mousemove"
	EventMouseEnter  EventType = "mouseenter"
	EventMouseLeave  EventType = "mouseleave"
	EventWheel       EventType = "wheel"
	EventKeyDown     EventType = "keydown"
	EventKeyUp       EventType = "keyup"
	EventTextInput   EventType = "textinput"
	EventComposition EventType = "composition"
	EventFocus       EventType = "focus"
	EventBlur        EventType = "blur"
	EventInput       EventType = "input"
	EventChange      EventType = "change"
	EventSubmit      EventType = "submit"
	EventContextMenu EventType = "contextmenu"
)

// MouseButton identifies a mouse button and doubles as a pressed-button mask.
type MouseButton uint8

const (
	MouseLeft MouseButton = 1 << iota
	MouseRight
	MouseMiddle
)

// KeyCode is a virtual key code. The values match common Windows VK codes for
// the keys the framework handles.
type KeyCode uint16

const (
	KeyBackspace KeyCode = 0x08
	KeyTab       KeyCode = 0x09
	KeyEnter     KeyCode = 0x0D
	KeyEscape    KeyCode = 0x1B
	KeySpace     KeyCode = 0x20
	KeyPageUp    KeyCode = 0x21
	KeyPageDown  KeyCode = 0x22
	KeyEnd       KeyCode = 0x23
	KeyHome      KeyCode = 0x24
	KeyLeft      KeyCode = 0x25
	KeyUp        KeyCode = 0x26
	KeyRight     KeyCode = 0x27
	KeyDown      KeyCode = 0x28
	KeyDelete    KeyCode = 0x2E
	KeyA         KeyCode = 0x41
	KeyB         KeyCode = 0x42
	KeyC         KeyCode = 0x43
	KeyI         KeyCode = 0x49
	KeyU         KeyCode = 0x55
	KeyV         KeyCode = 0x56
	KeyX         KeyCode = 0x58
	KeyY         KeyCode = 0x59
	KeyZ         KeyCode = 0x5A
)

// Event is the single event object passed to all input handlers. It follows
// the DOM event model: listeners can cancel default behavior with
// PreventDefault and stop bubbling with StopPropagation.
type Event struct {
	Type          EventType
	Target        *View
	CurrentTarget *View

	ClientX, ClientY float32 // relative to the window client area, DIP
	OffsetX, OffsetY float32 // relative to Target's content area, DIP
	Button           MouseButton
	Buttons          MouseButton // pressed-button mask

	Key    KeyCode
	Rune   rune
	Repeat bool

	// Text carries committed text for textinput or the current composition
	// string for composition events. Cursor is a rune index inside Text.
	Text   string
	Cursor int

	CtrlKey, ShiftKey, AltKey, MetaKey bool

	DeltaX, DeltaY float32 // wheel
	Time           time.Duration

	defaultPrevented   bool
	propagationStopped bool
}

// PreventDefault cancels the event's default action.
func (e *Event) PreventDefault() {
	if e != nil {
		e.defaultPrevented = true
	}
}

// DefaultPrevented reports whether PreventDefault was called.
func (e *Event) DefaultPrevented() bool {
	return e != nil && e.defaultPrevented
}

// StopPropagation prevents the event from bubbling to ancestors.
func (e *Event) StopPropagation() {
	if e != nil {
		e.propagationStopped = true
	}
}

// PropagationStopped reports whether StopPropagation was called.
func (e *Event) PropagationStopped() bool {
	return e != nil && e.propagationStopped
}

// EventListener handles an Event.
type EventListener func(*Event)

type listenerEntry struct {
	id  int
	sub *eventSubscription
}

// AddEventListener adds a listener and returns a function that removes it.
// Multiple listeners for the same type run in registration order.
func (v *View) AddEventListener(typ EventType, fn EventListener) (remove func()) {
	subscription := v.Subscribe(typ, fn)
	return subscription.Cancel
}

// AddEventFilter installs a filter that runs before the widget's built-in
// handler for typ. Returning true consumes the event: the built-in handler,
// listeners and the default action are skipped. Returning false lets dispatch
// continue. The returned function removes the filter.
//
// Completion popups use it to own Tab/Enter/arrow keys while they are open,
// before the editor inserts text or moves the caret.
func (v *View) AddEventFilter(typ EventType, fn func(*Event) bool) (remove func()) {
	subscription := v.SubscribeFilter(typ, fn)
	return subscription.Cancel
}

func (v *View) runEventFilters(ev *Event) bool {
	if v == nil || ev == nil {
		return false
	}
	v.eventMu.Lock()
	filters := append([]eventFilterEntry(nil), v.filters...)
	v.eventMu.Unlock()
	for _, entry := range filters {
		if entry.typ != ev.Type {
			continue
		}
		if !entry.sub.active() {
			continue
		}
		if entry.sub.callFilter(ev) {
			ev.PreventDefault()
			ev.StopPropagation()
			return true
		}
	}
	return false
}

func (v *View) setPropertyListener(typ EventType, fn EventListener) {
	if v == nil {
		return
	}
	if fn == nil {
		delete(v.propListeners, typ)
		return
	}
	if v.propListeners == nil {
		v.propListeners = make(map[EventType]EventListener)
	}
	v.propListeners[typ] = fn
}

// OnClick sets the DOM-style onclick handler. It replaces a previous
// OnClick handler and makes the view clickable.
func (v *View) OnClick(fn EventListener) *View {
	if v == nil {
		return nil
	}
	v.clickable = true
	v.setPropertyListener(EventClick, fn)
	return v
}

// OnDblClick sets the ondblclick handler.
func (v *View) OnDblClick(fn EventListener) *View {
	if v == nil {
		return nil
	}
	v.clickable = true
	v.setPropertyListener(EventDblClick, fn)
	return v
}

// OnLongPress sets the onlongpress handler. The view must be clickable so
// the press can start.
func (v *View) OnLongPress(fn EventListener) *View {
	if v == nil {
		return nil
	}
	v.clickable = true
	v.setPropertyListener(EventLongPress, fn)
	return v
}

// OnContextMenu sets the oncontextmenu handler for right-click.
func (v *View) OnContextMenu(fn EventListener) *View {
	v.setPropertyListener(EventContextMenu, fn)
	return v
}

// OnInput sets the oninput handler for text changes.
func (v *View) OnInput(fn EventListener) *View {
	v.setPropertyListener(EventInput, fn)
	return v
}

// OnChange sets the onchange handler for committed value changes.
func (v *View) OnChange(fn EventListener) *View {
	v.setPropertyListener(EventChange, fn)
	return v
}

// OnComposition sets the oncomposition handler for IME composition updates.
func (v *View) OnComposition(fn EventListener) *View {
	v.setPropertyListener(EventComposition, fn)
	return v
}

// OnMouseDown sets the onmousedown handler.
func (v *View) OnMouseDown(fn EventListener) *View {
	v.setPropertyListener(EventMouseDown, fn)
	return v
}

// OnMouseUp sets the onmouseup handler.
func (v *View) OnMouseUp(fn EventListener) *View {
	v.setPropertyListener(EventMouseUp, fn)
	return v
}

// OnMouseMove sets the onmousemove handler.
func (v *View) OnMouseMove(fn EventListener) *View {
	v.setPropertyListener(EventMouseMove, fn)
	return v
}

// OnMouseEnter sets the onmouseenter handler.
func (v *View) OnMouseEnter(fn EventListener) *View {
	v.setPropertyListener(EventMouseEnter, fn)
	return v
}

// OnMouseLeave sets the onmouseleave handler.
func (v *View) OnMouseLeave(fn EventListener) *View {
	v.setPropertyListener(EventMouseLeave, fn)
	return v
}

// OnWheel sets the onwheel handler.
func (v *View) OnWheel(fn EventListener) *View {
	v.setPropertyListener(EventWheel, fn)
	return v
}

// OnKeyDown sets the onkeydown handler.
func (v *View) OnKeyDown(fn EventListener) *View {
	v.setPropertyListener(EventKeyDown, fn)
	return v
}

// OnKeyUp sets the onkeyup handler.
func (v *View) OnKeyUp(fn EventListener) *View {
	v.setPropertyListener(EventKeyUp, fn)
	return v
}

// OnFocus sets the onfocus handler.
func (v *View) OnFocus(fn EventListener) *View {
	v.setPropertyListener(EventFocus, fn)
	return v
}

// OnBlur sets the onblur handler.
func (v *View) OnBlur(fn EventListener) *View {
	v.setPropertyListener(EventBlur, fn)
	return v
}

// Event handler capability interfaces for custom widgets. A content object
// implements the methods it cares about.
type ClickHandler interface {
	HandleClick(v *View, e *Event)
}

type DblClickHandler interface {
	HandleDblClick(v *View, e *Event)
}

type MouseDownHandler interface {
	HandleMouseDown(v *View, e *Event)
}

type MouseUpHandler interface {
	HandleMouseUp(v *View, e *Event)
}

type MouseMoveHandler interface {
	HandleMouseMove(v *View, e *Event)
}

type MouseEnterHandler interface {
	HandleMouseEnter(v *View, e *Event)
}

type MouseLeaveHandler interface {
	HandleMouseLeave(v *View, e *Event)
}

type WheelHandler interface {
	HandleWheel(v *View, e *Event)
}

type KeyDownHandler interface {
	HandleKeyDown(v *View, e *Event)
}

type KeyUpHandler interface {
	HandleKeyUp(v *View, e *Event)
}

type FocusHandler interface {
	HandleFocus(v *View, e *Event)
}

type BlurHandler interface {
	HandleBlur(v *View, e *Event)
}

// LongPressHandler receives a long-press after the pointer stays down.
type LongPressHandler interface {
	HandleLongPress(v *View, e *Event)
}

// ContextMenuHandler receives a right-click context menu request.
type ContextMenuHandler interface {
	HandleContextMenu(v *View, e *Event)
}

// TextInputHandler receives committed text (including IME results) for the
// focused view.
type TextInputHandler interface {
	HandleTextInput(v *View, e *Event)
}

// CompositionHandler receives IME composition updates for the focused view.
// Text is the full composition string; an empty Text ends composition.
type CompositionHandler interface {
	HandleComposition(v *View, e *Event)
}

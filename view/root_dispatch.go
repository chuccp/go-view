package view

func (r *viewRoot) hitTest(x, y float32) *View {
	if r == nil {
		return nil
	}
	if top := r.topOverlay(); top != nil {
		return top.view.hitTestWindow(x, y)
	}
	if r.toast != nil {
		if hit := r.toast.hitTestWindow(x, y); hit != nil {
			return hit
		}
	}
	if r.content == nil {
		return nil
	}
	return r.content.hitTestWindow(x, y)
}

func (r *viewRoot) makeEvent(typ EventType, target *View, x, y float32, button MouseButton) *Event {
	ev := &Event{Type: typ, Target: target, Button: button}
	if target != nil {
		if inverse, ok := target.absoluteMatrix().Invert(); ok {
			localX, localY := inverse.TransformPoint(x, y)
			ev.OffsetX = localX - target.padding.Left
			ev.OffsetY = localY - target.padding.Top
		}
	}
	ev.ClientX, ev.ClientY = x, y
	if r.press != nil {
		ev.Buttons = MouseLeft
	}
	return ev
}

func (r *viewRoot) dispatchEvent(ev *Event, target *View, bubbles bool, defaultAction func()) {
	if target == nil {
		if !ev.DefaultPrevented() && defaultAction != nil {
			defaultAction()
		}
		return
	}
	path := []*View{target}
	if bubbles {
		for n := target.parentView(); n != nil; n = n.parentView() {
			path = append(path, n)
		}
	}
	for _, v := range path {
		ev.CurrentTarget = v
		if v.runEventFilters(ev) {
			break
		}
		r.callContent(v, ev)
		if fn := v.propListeners[ev.Type]; fn != nil {
			fn(ev)
		}
		// StopPropagation stops ancestors, not the remaining listeners on the
		// current target (DOM semantics).
		v.eventMu.Lock()
		listeners := append([]listenerEntry(nil), v.listeners[ev.Type]...)
		v.eventMu.Unlock()
		for _, entry := range listeners {
			if entry.sub.active() {
				entry.sub.call(ev)
			}
		}
		if ev.PropagationStopped() {
			break
		}
	}
	if !ev.DefaultPrevented() && defaultAction != nil {
		defaultAction()
	}
}

func (r *viewRoot) callContent(v *View, ev *Event) {
	if v.content == nil {
		return
	}
	switch ev.Type {
	case EventClick:
		if h, ok := v.content.(ClickHandler); ok {
			h.HandleClick(v, ev)
		}
	case EventDblClick:
		if h, ok := v.content.(DblClickHandler); ok {
			h.HandleDblClick(v, ev)
		}
	case EventLongPress:
		if h, ok := v.content.(LongPressHandler); ok {
			h.HandleLongPress(v, ev)
		}
	case EventContextMenu:
		if h, ok := v.content.(ContextMenuHandler); ok {
			h.HandleContextMenu(v, ev)
		}
	case EventTextInput:
		if h, ok := v.content.(TextInputHandler); ok {
			h.HandleTextInput(v, ev)
		}
	case EventComposition:
		if h, ok := v.content.(CompositionHandler); ok {
			h.HandleComposition(v, ev)
		}
	case EventMouseDown:
		if h, ok := v.content.(MouseDownHandler); ok {
			h.HandleMouseDown(v, ev)
		}
	case EventMouseUp:
		if h, ok := v.content.(MouseUpHandler); ok {
			h.HandleMouseUp(v, ev)
		}
	case EventMouseMove:
		if h, ok := v.content.(MouseMoveHandler); ok {
			h.HandleMouseMove(v, ev)
		}
	case EventMouseEnter:
		if h, ok := v.content.(MouseEnterHandler); ok {
			h.HandleMouseEnter(v, ev)
		}
	case EventMouseLeave:
		if h, ok := v.content.(MouseLeaveHandler); ok {
			h.HandleMouseLeave(v, ev)
		}
	case EventWheel:
		if h, ok := v.content.(WheelHandler); ok {
			h.HandleWheel(v, ev)
		}
	case EventKeyDown:
		if h, ok := v.content.(KeyDownHandler); ok {
			h.HandleKeyDown(v, ev)
		}
	case EventKeyUp:
		if h, ok := v.content.(KeyUpHandler); ok {
			h.HandleKeyUp(v, ev)
		}
	case EventFocus:
		if h, ok := v.content.(FocusHandler); ok {
			h.HandleFocus(v, ev)
		}
	case EventBlur:
		if h, ok := v.content.(BlurHandler); ok {
			h.HandleBlur(v, ev)
		}
	}
}

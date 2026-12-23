package view

import "time"

func (r *viewRoot) updateHover(x, y float32) {
	next := r.hitTest(x, y)
	if next == r.hover {
		return
	}
	if r.hover != nil {
		old := r.hover
		old.hovered = false
		ev := r.makeEvent(EventMouseLeave, old, x, y, 0)
		r.dispatchEvent(ev, old, false, nil)
		old.markInteractionChanged()
	}
	r.hover = next
	if next != nil {
		next.hovered = true
		ev := r.makeEvent(EventMouseEnter, next, x, y, 0)
		r.dispatchEvent(ev, next, false, nil)
		next.markInteractionChanged()
	}
	r.updateTooltip(next)
}

func (r *viewRoot) mouseMove(x, y float32) {
	if r == nil {
		return
	}
	r.mouseX, r.mouseY, r.mouseInside = x, y, true
	if r.press != nil {
		dx, dy := x-r.pressStartX, y-r.pressStartY
		if dx*dx+dy*dy > longPressSlop*longPressSlop {
			r.cancelLongPress()
		}
	}
	r.updateHover(x, y)
	target := r.hitTest(x, y)
	if r.pointerTarget != nil {
		target = r.pointerTarget
	} else if r.press != nil {
		target = r.press
	}
	ev := r.makeEvent(EventMouseMove, target, x, y, 0)
	if r.pointerTarget != nil {
		ev.Buttons = MouseLeft
	}
	r.dispatchEvent(ev, target, true, nil)
	r.updateCursor(x, y)
}

func (r *viewRoot) mouseLeave() {
	if r == nil {
		return
	}
	r.mouseInside = false
	r.cancelLongPress()
	r.updateHover(-1, -1)
	r.setCursor(CursorDefault)
	r.mouseX, r.mouseY = -1, -1
}

func (r *viewRoot) mouseDown(x, y float32, button MouseButton) {
	if r == nil {
		return
	}
	r.mouseX, r.mouseY, r.mouseInside = x, y, true
	r.cancelLongPress()
	r.hideTooltip()
	r.updateHover(x, y)
	if r.press != nil {
		r.press.pressed = false
		r.press.releaseRipple()
		r.press.markInteractionChanged()
		r.press = nil
	}
	r.cancelLongPress()
	r.longPressTarget = nil
	target := r.hitTest(x, y)
	r.pointerTarget = pointerCaptureTarget(target)
	ev := r.makeEvent(EventMouseDown, target, x, y, button)
	ev.Buttons = button
	r.dispatchEvent(ev, target, true, func() {
		if target == nil {
			r.setFocus(nil, false)
			return
		}
		if target.focusable {
			r.setFocus(target, false)
		} else {
			r.setFocus(nil, false)
		}
		pressTarget := nearestClickable(target)
		if button == MouseLeft && pressTarget != nil && pressTarget.IsShown() && !pressTarget.isDisabled() {
			r.press = pressTarget
			pressTarget.pressed = true
			pressTarget.startRippleAt(x, y)
			pressTarget.markInteractionChanged()
		}
	})
	if button == MouseLeft && !ev.DefaultPrevented() && windowDragCandidate(target) {
		if dragger := windowDraggerOf(r.ctx); dragger != nil {
			if r.press != nil {
				r.press.pressed = false
				r.press.releaseRipple()
				r.press.markInteractionChanged()
				r.press = nil
			}
			dragger.BeginDrag()
			return
		}
	}
	r.updateCursor(x, y)
	if r.press == nil || button != MouseLeft {
		return
	}
	r.pressStartX, r.pressStartY = x, y
	press := r.press
	r.longPressSeq++
	if r.ctx != nil && r.wantsLongPress(press) {
		r.longPressDue = time.Now().Add(longPressDelay)
		r.wakeAfter(longPressDelay)
	} else {
		r.longPressDue = time.Time{}
	}
}

func nearestClickable(target *View) *View {
	for current := target; current != nil; current = current.parentView() {
		if current.clickable {
			return current
		}
	}
	return nil
}

// pointerCaptureTarget returns the nearest stable input handler. Virtualized
// item children can be detached while dragging their scrollbar; the list or
// scroll container that owns them must remain the release target.
func pointerCaptureTarget(target *View) *View {
	for current := target; current != nil; current = current.parentView() {
		if _, ok := current.content.(MouseMoveHandler); ok {
			return current
		}
		if _, ok := current.content.(MouseUpHandler); ok {
			return current
		}
		if _, ok := current.content.(MouseDownHandler); ok {
			return current
		}
	}
	return target
}

// windowDragCandidate reports whether a press on v belongs to a custom title
// bar. A clickable view below the drag area keeps its own behavior.
func windowDragCandidate(v *View) bool {
	for n := v; n != nil; n = n.parentView() {
		if n.windowDrag {
			return true
		}
		if n.clickable {
			return false
		}
	}
	return false
}

func (r *viewRoot) wantsLongPress(v *View) bool {
	for n := v; n != nil; n = n.parentView() {
		if n.propListeners[EventLongPress] != nil {
			return true
		}
		if _, ok := n.content.(LongPressHandler); ok {
			return true
		}
	}
	return false
}

func (r *viewRoot) mouseUp(x, y float32, button MouseButton) {
	if r == nil {
		return
	}
	r.mouseX, r.mouseY, r.mouseInside = x, y, true
	r.cancelLongPress()
	hit := r.hitTest(x, y)
	target := hit
	if r.pointerTarget != nil {
		target = r.pointerTarget
	} else if r.press != nil {
		target = r.press
	}
	longPressed := r.press != nil && r.longPressTarget == r.press
	ev := r.makeEvent(EventMouseUp, target, x, y, button)
	r.dispatchEvent(ev, target, true, func() {
		if button == MouseLeft && !longPressed && r.press != nil && r.press.containsWindowPoint(x, y) &&
			r.press.IsShown() && !r.press.isDisabled() {
			r.click(r.press, x, y, button)
		}
	})
	if button == MouseRight && hit != nil {
		menu := r.makeEvent(EventContextMenu, hit, x, y, button)
		r.dispatchEvent(menu, hit, true, nil)
	}
	if r.press != nil {
		r.press.pressed = false
		r.press.releaseRipple()
		r.press.markInteractionChanged()
		r.press = nil
	}
	r.pointerTarget = nil
	r.longPressTarget = nil
	r.updateCursor(x, y)
}

func (r *viewRoot) click(target *View, x, y float32, button MouseButton) {
	if target == nil {
		return
	}
	ev := r.makeEvent(EventClick, target, x, y, button)
	r.dispatchEvent(ev, target, true, nil)
	if button == MouseLeft {
		r.detectDoubleClick(target, x, y)
	}
}

func (r *viewRoot) detectDoubleClick(target *View, x, y float32) {
	if r == nil || target == nil || target.root != r {
		return
	}
	now := time.Now()
	if r.lastClickTarget == target &&
		now.Sub(r.lastClickTime) <= doubleClickGap &&
		absf(x-r.lastClickX) <= doubleClickSlop &&
		absf(y-r.lastClickY) <= doubleClickSlop {
		r.lastClickTime = time.Time{}
		r.lastClickTarget = nil
		ev := r.makeEvent(EventDblClick, target, x, y, MouseLeft)
		r.dispatchEvent(ev, target, true, nil)
		return
	}
	r.lastClickTime = now
	r.lastClickTarget = target
	r.lastClickX, r.lastClickY = x, y
}

func (r *viewRoot) cancelLongPress() {
	if r == nil {
		return
	}
	r.longPressSeq++
	r.longPressDue = time.Time{}
}

func (r *viewRoot) mouseWheel(x, y, deltaX, deltaY float32) {
	if r == nil {
		return
	}
	r.updateHover(x, y)
	target := r.hitTest(x, y)
	ev := r.makeEvent(EventWheel, target, x, y, 0)
	ev.DeltaX, ev.DeltaY = deltaX, deltaY
	r.dispatchEvent(ev, target, true, nil)
}

func (r *viewRoot) textInput(ch rune) {
	if r == nil || r.focus == nil || ch < 0x20 || ch == 0x7f {
		return
	}
	target := r.focus
	if target.root != r || !target.IsShown() || target.isDisabled() {
		return
	}
	ev := &Event{Type: EventTextInput, Target: target, Rune: ch}
	r.dispatchEvent(ev, target, false, nil)
}

func (r *viewRoot) textInputString(text string) {
	if r == nil || r.focus == nil || text == "" {
		return
	}
	target := r.focus
	if target.root != r || !target.IsShown() || target.isDisabled() {
		return
	}
	ev := &Event{Type: EventTextInput, Target: target, Text: text}
	r.dispatchEvent(ev, target, false, nil)
}

func (r *viewRoot) composition(text string, cursor int) {
	if r == nil || r.focus == nil {
		return
	}
	target := r.focus
	if target.root != r || !target.IsShown() || target.isDisabled() {
		return
	}
	ev := &Event{Type: EventComposition, Target: target, Text: text, Cursor: cursor}
	r.dispatchEvent(ev, target, false, nil)
}

func (r *viewRoot) keyDown(code KeyCode, runeValue rune, shift, ctrl, alt bool) {
	if r == nil {
		return
	}
	target := r.focus
	if target == nil {
		switch code {
		case KeyTab:
			r.focusNext(shift)
		case KeyEscape:
			r.handleEscape()
		}
		return
	}
	ev := &Event{Type: EventKeyDown, Target: target, Key: code, Rune: runeValue}
	ev.ShiftKey, ev.CtrlKey, ev.AltKey = shift, ctrl, alt
	r.dispatchEvent(ev, target, true, func() {
		switch code {
		case KeyTab:
			r.focusNext(shift)
		case KeyEnter, KeySpace:
			if target.clickable {
				target.PerformClick()
			}
		case KeyEscape:
			r.handleEscape()
		}
	})
}

func (r *viewRoot) handleEscape() {
	if r == nil {
		return
	}
	if top := r.topOverlay(); top != nil {
		if top.cancelable {
			r.DismissOverlay()
		}
		return
	}
	if r.onBack != nil {
		r.onBack()
	}
}

func (r *viewRoot) keyUp(code KeyCode, runeValue rune, shift, ctrl, alt bool) {
	if r == nil || r.focus == nil {
		return
	}
	ev := &Event{Type: EventKeyUp, Target: r.focus, Key: code, Rune: runeValue}
	ev.ShiftKey, ev.CtrlKey, ev.AltKey = shift, ctrl, alt
	r.dispatchEvent(ev, r.focus, true, nil)
}

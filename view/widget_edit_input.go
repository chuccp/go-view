package view

func (e *EditText) HandleTextInput(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil {
		return
	}
	if ev.Text != "" {
		e.clearComposition(v)
		text := e.cleanInput(ev.Text)
		if text != "" {
			e.replaceSelection(v, []rune(text))
		}
		return
	}
	if ev.Rune < 0x20 || ev.Rune == 0x7f {
		return
	}
	e.clearComposition(v)
	e.replaceSelection(v, []rune{ev.Rune})
}

// OnComposition updates the inline IME composition. An empty Text ends it.
func (e *EditText) HandleComposition(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil {
		return
	}
	if ev.Text == "" {
		e.clearComposition(v)
		return
	}
	text := e.cleanInput(ev.Text)
	if text == "" {
		e.clearComposition(v)
		return
	}
	e.composing = true
	e.composition = []rune(text)
	e.compositionCursor = clampInt(ev.Cursor, 0, len(e.composition))
	v.Invalidate()
}

func (e *EditText) clearComposition(v *View) {
	if e == nil || !e.composing {
		return
	}
	e.composing = false
	e.composition = nil
	e.compositionCursor = 0
	if v != nil {
		v.Invalidate()
	}
}

// OnMouseDown places the caret and starts a drag selection.
func (e *EditText) HandleMouseDown(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	if e.handleScrollbarPointer(v, ev, true) {
		return
	}
	v.RequestFocus()
	index := e.indexAt(v, ev.OffsetX, ev.OffsetY)
	e.selStart, e.selEnd = index, index
	e.dragging = true
	e.preferX = false
	v.Invalidate()
}

// CursorAt uses the I-beam over editable text.
func (e *EditText) CursorAt(v *View, _, _ float32) CursorShape {
	if e == nil || v == nil || v.isDisabled() {
		return CursorDefault
	}
	return CursorText
}

// OnMouseMove extends the selection while the left button is held.
func (e *EditText) HandleMouseMove(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil {
		return
	}
	if e.handleScrollbarPointer(v, ev, false) {
		return
	}
	if !e.dragging || ev.Buttons&MouseLeft == 0 {
		return
	}
	index := e.indexAt(v, ev.OffsetX, ev.OffsetY)
	if index != e.selEnd {
		e.selEnd = index
		e.preferX = false
		v.Invalidate()
	}
}

// OnMouseUp ends the drag selection.
func (e *EditText) HandleMouseUp(v *View, ev *Event) {
	if e == nil {
		return
	}
	if e.handleScrollbarPointer(v, ev, false) {
		e.dragging = false
		return
	}
	e.dragging = false
}

// HandleWheel scrolls a bounded multiline editor vertically. At either scroll
// boundary the event is left unconsumed so an outer scroll container can move.
func (e *EditText) HandleWheel(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil || !e.multiline || ev.DeltaY == 0 {
		return
	}
	size := v.contentSize()
	maxScrollY := max(0, e.scrollHeight-size.Height)
	if maxScrollY <= 0 {
		return
	}
	lineHeight := e.scrollLine
	if lineHeight <= 0 {
		lineHeight = e.logicalLineHeight(v)
	}
	before := e.scrollY
	e.scrollY = clampFloat(e.scrollY+ev.DeltaY*lineHeight*3, 0, maxScrollY)
	if e.scrollY == before {
		return
	}
	v.Invalidate()
	ev.PreventDefault()
	ev.StopPropagation()
}

func (e *EditText) handleScrollbarPointer(v *View, ev *Event, down bool) bool {
	if e == nil || v == nil || ev == nil || e.scrollbar == nil || !e.multiline {
		return false
	}
	size := v.contentSize()
	if e.scrollHeight <= size.Height {
		return false
	}
	viewport := Rect{Right: size.Width, Bottom: size.Height}
	next, handled := e.scrollbar.HandlePointerAxis(
		ev, viewport, e.scrollY, size.Height, e.scrollHeight, AxisVertical,
	)
	if handled {
		e.scrollY = clampFloat(next, 0, max(0, e.scrollHeight-size.Height))
		v.Invalidate()
		ev.PreventDefault()
		ev.StopPropagation()
		return true
	}
	if down {
		e.scrollbar.CancelDrag()
	}
	return false
}

// OnDblClick selects the word under the pointer.
func (e *EditText) HandleDblClick(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil {
		return
	}
	e.dragging = false
	e.selectWordAt(v, e.indexAt(v, ev.OffsetX, ev.OffsetY))
}

// OnFocus updates the border and starts a change tracking session.
func (e *EditText) HandleFocus(v *View, _ *Event) {
	if e == nil || v == nil {
		return
	}
	e.changed = false
	if !e.borderSet {
		e.borderColor = v.Theme().Accent
	}
	v.Invalidate()
}

// OnBlur commits a pending change.
func (e *EditText) HandleBlur(v *View, _ *Event) {
	if e == nil || v == nil {
		return
	}
	e.clearComposition(v)
	e.commit(v)
	if !e.borderSet {
		e.borderColor = v.Theme().Border
	}
	v.Invalidate()
}

// OnKeyDown handles navigation, selection and deletion keys.
func (e *EditText) HandleKeyDown(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil {
		return
	}
	if e.composing {
		// The IME owns navigation, editing and commit keys while composing.
		ev.PreventDefault()
		return
	}
	handled := e.handleDeletionKey(v, ev) ||
		e.handleNavigationKey(v, ev) ||
		e.handleEditKey(v, ev)
	if handled {
		ev.PreventDefault()
	}
}

func (e *EditText) handleDeletionKey(v *View, ev *Event) bool {
	switch ev.Key {
	case KeyBackspace:
		if !e.deleteSelection(v) && e.selEnd > 0 {
			start, end := e.normalizedSelection()
			if start == end {
				start, end = e.selEnd-1, e.selEnd
			}
			e.selStart, e.selEnd = start, end
			e.replaceSelection(v, nil)
		}
		return true
	case KeyDelete:
		if !e.deleteSelection(v) && e.selEnd < len(e.text) {
			start, end := e.normalizedSelection()
			if start == end {
				start, end = e.selEnd, e.selEnd+1
			}
			e.selStart, e.selEnd = start, end
			e.replaceSelection(v, nil)
		}
		return true
	}
	return false
}

func (e *EditText) handleNavigationKey(v *View, ev *Event) bool {
	switch ev.Key {
	case KeyLeft:
		e.moveHorizontal(v, -1, ev.ShiftKey, ev.CtrlKey)
	case KeyRight:
		e.moveHorizontal(v, 1, ev.ShiftKey, ev.CtrlKey)
	case KeyUp:
		if !e.multiline {
			return false
		}
		e.moveVertical(v, -1, ev.ShiftKey)
	case KeyDown:
		if !e.multiline {
			return false
		}
		e.moveVertical(v, 1, ev.ShiftKey)
	case KeyHome:
		if e.multiline && !ev.CtrlKey {
			row := lineIndexAt(e.lines, e.selEnd)
			if len(e.lines) > row {
				e.moveTo(v, e.lines[row].start, ev.ShiftKey)
			} else {
				e.moveTo(v, 0, ev.ShiftKey)
			}
		} else {
			e.moveTo(v, 0, ev.ShiftKey)
		}
	case KeyEnd:
		if e.multiline && !ev.CtrlKey {
			row := lineIndexAt(e.lines, e.selEnd)
			if len(e.lines) > row {
				e.moveTo(v, e.lines[row].end, ev.ShiftKey)
			} else {
				e.moveTo(v, len(e.text), ev.ShiftKey)
			}
		} else {
			e.moveTo(v, len(e.text), ev.ShiftKey)
		}
	case KeySpace:
		// WM_CHAR inserts the space; prevent the click default.
	default:
		return false
	}
	return true
}

func (e *EditText) handleEditKey(v *View, ev *Event) bool {
	switch ev.Key {
	case KeyZ:
		if !ev.CtrlKey {
			return false
		}
		if ev.ShiftKey {
			e.Redo()
		} else {
			e.Undo()
		}
	case KeyY:
		if !ev.CtrlKey {
			return false
		}
		e.Redo()
	case KeyA:
		if !ev.CtrlKey {
			return false
		}
		e.selStart, e.selEnd = 0, len(e.text)
		v.Invalidate()
	case KeyC:
		if !ev.CtrlKey {
			return false
		}
		e.Copy()
	case KeyX:
		if !ev.CtrlKey {
			return false
		}
		e.Cut()
	case KeyV:
		if !ev.CtrlKey {
			return false
		}
		e.Paste()
	case KeyEnter:
		if e.multiline && !ev.CtrlKey {
			e.clearComposition(v)
			e.replaceSelection(v, []rune{'\n'})
		} else {
			e.commit(v)
			if e.onSubmit != nil {
				e.onSubmit(string(e.text))
			}
		}
	default:
		return false
	}
	return true
}

// SaveViewState saves text and selection.

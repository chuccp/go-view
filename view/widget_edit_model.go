package view

import "unicode"

func (e *EditText) logicalLineHeight(v *View) float32 {
	fontSize := v.resolvedFontSize()
	if fontSize <= 0 {
		fontSize = 14
	}
	return fontSize*1.4 + max(e.lineSpacing, 0)
}

func (e *EditText) normalizedSelection() (int, int) {
	if e.selStart <= e.selEnd {
		return e.selStart, e.selEnd
	}
	return e.selEnd, e.selStart
}

func (e *EditText) replaceSelection(v *View, insert []rune) {
	start, end := e.normalizedSelection()
	e.pushUndo()
	next := make([]rune, 0, len(e.text)-(end-start)+len(insert))
	next = append(next, e.text[:start]...)
	next = append(next, insert...)
	next = append(next, e.text[end:]...)
	e.text = next
	e.selStart = start + len(insert)
	e.selEnd = e.selStart
	e.afterEdit(v)
}

func (e *EditText) currentSnapshot() editTextSnapshot {
	return editTextSnapshot{
		text:     append([]rune(nil), e.text...),
		selStart: e.selStart,
		selEnd:   e.selEnd,
	}
}

func (e *EditText) pushUndo() {
	if e == nil || e.undoLimit <= 0 {
		return
	}
	e.undo = append(e.undo, e.currentSnapshot())
	e.redo = nil
	e.trimUndo()
}

func (e *EditText) trimUndo() {
	if e == nil {
		return
	}
	if e.undoLimit <= 0 {
		e.undo = nil
		e.redo = nil
		return
	}
	if len(e.undo) > e.undoLimit {
		e.undo = append([]editTextSnapshot(nil), e.undo[len(e.undo)-e.undoLimit:]...)
	}
}

func (e *EditText) restoreSnapshot(v *View, snapshot editTextSnapshot) {
	e.text = append(e.text[:0], snapshot.text...)
	e.selStart = clampInt(snapshot.selStart, 0, len(e.text))
	e.selEnd = clampInt(snapshot.selEnd, 0, len(e.text))
	e.changed = true
	e.offsetsDirty = true
	e.linesDirty = true
	e.lastCaret = -1
	e.preferX = false
	e.clearComposition(nil)
	v.RequestLayout()
	v.Invalidate()
	e.emit(v, EventInput)
}

func (e *EditText) deleteSelection(v *View) bool {
	start, end := e.normalizedSelection()
	if start == end {
		return false
	}
	e.replaceSelection(v, nil)
	return true
}

func (e *EditText) afterEdit(v *View) {
	e.changed = true
	// A local edit should bring the caret back into view even when the
	// mouse-wheel offset was intentionally different beforehand.
	e.lastCaret = -1
	e.offsetsDirty = true
	v.RequestLayout()
	v.Invalidate()
	e.emit(v, EventInput)
}

func (e *EditText) emit(v *View, typ EventType) {
	if v == nil || v.root == nil {
		return
	}
	ev := &Event{Type: typ, Target: v}
	v.root.dispatchEvent(ev, v, true, nil)
}

func (e *EditText) commit(v *View) {
	if e == nil || !e.changed {
		return
	}
	e.changed = false
	e.emit(v, EventChange)
}

func (e *EditText) moveTo(v *View, pos int, extend bool) {
	pos = clampInt(pos, 0, len(e.text))
	if extend {
		e.selEnd = pos
	} else {
		e.selStart = pos
		e.selEnd = pos
	}
	e.preferX = false
	v.Invalidate()
}

func (e *EditText) moveHorizontal(v *View, dir int, extend, word bool) {
	if !extend && e.selStart != e.selEnd {
		start, end := e.normalizedSelection()
		if dir < 0 {
			e.selStart, e.selEnd = start, start
		} else {
			e.selStart, e.selEnd = end, end
		}
		v.Invalidate()
		return
	}
	pos := e.selEnd
	if word {
		if dir < 0 {
			for pos > 0 && unicode.IsSpace(e.text[pos-1]) {
				pos--
			}
			for pos > 0 && !unicode.IsSpace(e.text[pos-1]) {
				pos--
			}
		} else {
			for pos < len(e.text) && !unicode.IsSpace(e.text[pos]) {
				pos++
			}
			for pos < len(e.text) && unicode.IsSpace(e.text[pos]) {
				pos++
			}
		}
	} else {
		pos += dir
	}
	e.moveTo(v, pos, extend)
}

func (e *EditText) moveVertical(v *View, dir int, extend bool) {
	if !e.multiline || len(e.lines) == 0 {
		move := len(e.text)
		if dir < 0 {
			move = 0
		}
		e.moveTo(v, move, extend)
		return
	}
	row := lineIndexAt(e.lines, e.selEnd)
	current := e.lines[row]
	preferred := e.preferredX
	if !e.preferX {
		preferred = lineOffsetX(nil, Paint{}, nil, current, e.selEnd)
		if preferred == 0 && len(current.xs) > 0 {
			index := clampInt(e.selEnd-current.start, 0, len(current.xs)-1)
			preferred = current.xs[index]
		}
	}
	next := clampInt(row+dir, 0, len(e.lines)-1)
	target := e.lines[next]
	position := lineIndexAtX(target, preferred)
	e.moveTo(v, position, extend)
	e.preferredX = preferred
	e.preferX = true
}

func (e *EditText) selectWordAt(v *View, index int) {
	if len(e.text) == 0 {
		return
	}
	index = clampInt(index, 0, len(e.text)-1)
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	word := isWord(e.text[index])
	start, end := index, index+1
	for start > 0 && isWord(e.text[start-1]) == word && (word || unicode.IsSpace(e.text[start-1])) {
		start--
	}
	for end < len(e.text) && isWord(e.text[end]) == word && (word || unicode.IsSpace(e.text[end])) {
		end++
	}
	e.selStart, e.selEnd = start, end
	v.Invalidate()
}

// OnTextInput inserts committed text.
func (e *EditText) SaveViewState(_ *View, state StateWriter) {
	if e == nil || state == nil {
		return
	}
	state.PutString("text", string(e.text))
	state.PutInt("selStart", e.selStart)
	state.PutInt("selEnd", e.selEnd)
}

// RestoreViewState restores text and selection without firing input events.
func (e *EditText) RestoreViewState(v *View, state StateReader) {
	if e == nil || state == nil {
		return
	}
	if text, ok := state.GetString("text"); ok {
		e.text = []rune(text)
	}
	start := len(e.text)
	end := len(e.text)
	if value, ok := state.GetInt("selStart"); ok {
		start = value
	}
	if value, ok := state.GetInt("selEnd"); ok {
		end = value
	}
	e.selStart = clampInt(start, 0, len(e.text))
	e.selEnd = clampInt(end, 0, len(e.text))
	e.changed = false
	e.offsetsDirty = true
	e.linesDirty = true
	e.scrollX = 0
	e.scrollY = 0
	e.undo = nil
	e.redo = nil
	e.clearComposition(nil)
	if v != nil {
		v.RequestLayout()
		v.Invalidate()
	}
}

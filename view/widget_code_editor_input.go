package view

import "strings"

func (e *CodeEditor) HandleMouseDown(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	v.RequestFocus()
	e.closeCompletion()
	index := e.indexAtCode(v, ev.OffsetX, ev.OffsetY)
	e.selStart, e.selEnd = index, index
	e.dragging = true
	e.preferX = false
	v.Invalidate()
}

// CursorAt uses the I-beam unless the editor is read-only.
func (e *CodeEditor) CursorAt(v *View, _, _ float32) CursorShape {
	if e == nil || e.readOnly || v == nil || v.isDisabled() {
		return CursorDefault
	}
	return CursorText
}

// OnMouseMove extends the selection while dragging.
func (e *CodeEditor) HandleMouseMove(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil || !e.dragging || ev.Buttons&MouseLeft == 0 {
		return
	}
	index := e.indexAtCode(v, ev.OffsetX, ev.OffsetY)
	if index != e.selEnd {
		e.selEnd = index
		v.Invalidate()
	}
}

// OnDblClick selects the word below the pointer.
func (e *CodeEditor) HandleDblClick(v *View, ev *Event) {
	if e == nil || v == nil || ev == nil {
		return
	}
	e.dragging = false
	e.selectWordAt(v, e.indexAtCode(v, ev.OffsetX, ev.OffsetY))
}

func (e *CodeEditor) indexAtCode(v *View, x, y float32) int {
	if len(e.lines) == 0 {
		return 0
	}
	gutter := e.gutterWidthPx
	lineHeight := e.lineHeightPx
	if lineHeight <= 0 {
		lineHeight = v.resolvedFontSize() * 1.5
	}
	row := clampInt(int((y+e.scrollY)/lineHeight), 0, len(e.lines)-1)
	textX := x - gutter - 8 + e.scrollX
	return lineIndexAtX(e.lines[row], textX)
}

// OnTextInput inserts committed text unless the editor is read-only.
func (e *CodeEditor) HandleTextInput(v *View, ev *Event) {
	if e == nil || e.EditText == nil {
		return
	}
	if e.readOnly {
		if ev != nil {
			ev.PreventDefault()
		}
		return
	}
	e.EditText.HandleTextInput(e.View, ev)
	e.refreshCompletion()
}

// OnWheel scrolls the source when it overflows the viewport. When the editor
// has no internal scroll room the event bubbles to a parent ScrollView.
func (e *CodeEditor) HandleWheel(v *View, ev *Event) {
	if e == nil || e.EditText == nil || v == nil || ev == nil {
		return
	}
	lineHeight := e.lineHeightPx
	if lineHeight <= 0 {
		lineHeight = v.resolvedFontSize() * 1.4
	}
	maxY := max(0, float32(len(e.lines))*lineHeight-v.GetHeight())
	viewport := max(v.GetWidth()-e.gutterWidthPx-8, 1)
	maxX := float32(0)
	for _, line := range e.lines {
		maxX = max(maxX, line.width-viewport)
	}
	if ev.DeltaX != 0 || (ev.ShiftKey && ev.DeltaY != 0) {
		if maxX <= 0 {
			return
		}
		delta := ev.DeltaX
		if delta == 0 {
			delta = ev.DeltaY
		}
		e.scrollX = clampFloat(e.scrollX+delta*64, 0, maxX)
		e.Invalidate()
		ev.PreventDefault()
		ev.StopPropagation()
		return
	}
	if ev.DeltaY == 0 || maxY <= 0 {
		return
	}
	e.scrollY = clampFloat(e.scrollY+ev.DeltaY*lineHeight*3, 0, maxY)
	e.Invalidate()
	ev.PreventDefault()
	ev.StopPropagation()
}

// OnKeyDown adds tab insertion, shift-tab outdent and language-aware
// automatic indentation.
func (e *CodeEditor) HandleKeyDown(v *View, ev *Event) {
	if e == nil || e.EditText == nil || ev == nil {
		return
	}
	if e.readOnly {
		switch ev.Key {
		case KeyBackspace, KeyDelete, KeyEnter, KeyTab:
			ev.PreventDefault()
			return
		}
		if ev.CtrlKey && (ev.Key == KeyX || ev.Key == KeyV || ev.Key == KeyZ || ev.Key == KeyY) {
			ev.PreventDefault()
			return
		}
		e.EditText.HandleKeyDown(e.View, ev)
		return
	}
	if e.handleCompletionKey(ev) {
		return
	}
	switch ev.Key {
	case KeyTab:
		e.handleTab(ev)
		return
	case KeyEnter:
		if ev.CtrlKey {
			break
		}
		e.insertIndentedNewline()
		ev.PreventDefault()
		return
	}
	e.EditText.HandleKeyDown(e.View, ev)
	e.refreshCompletion()
}

func (e *CodeEditor) handleTab(ev *Event) {
	if ev.ShiftKey {
		start, _ := e.normalizedSelection()
		lineStart := e.lineStartAt(start)
		remove := 0
		for remove < e.tabSize && lineStart+remove < len(e.text) && e.text[lineStart+remove] == ' ' {
			remove++
		}
		if remove > 0 {
			e.selStart, e.selEnd = lineStart, lineStart+remove
			e.replaceSelection(e.View, nil)
		}
		ev.PreventDefault()
		return
	}
	start, _ := e.normalizedSelection()
	column := start - e.lineStartAt(start)
	spaces := e.tabSize - column%e.tabSize
	if e.selStart != e.selEnd {
		spaces = e.tabSize
	}
	e.replaceSelection(e.View, []rune(strings.Repeat(" ", spaces)))
	ev.PreventDefault()
}

func (e *CodeEditor) insertIndentedNewline() {
	lineStart := e.lineStartAt(e.selEnd)
	indentEnd := lineStart
	for indentEnd < len(e.text) && (e.text[indentEnd] == ' ' || e.text[indentEnd] == '\t') {
		indentEnd++
	}
	indent := string(e.text[lineStart:indentEnd])
	insert := "\n" + indent
	if e.selEnd > 0 {
		previous := e.text[e.selEnd-1]
		if previous == '{' || previous == '[' || previous == '(' || previous == ':' {
			insert += strings.Repeat(" ", e.tabSize)
		}
	}
	e.replaceSelection(e.View, []rune(insert))
}

func (e *CodeEditor) lineStartAt(position int) int {
	position = clampInt(position, 0, len(e.text))
	for position > 0 && e.text[position-1] != '\n' {
		position--
	}
	return position
}

// SaveViewState includes the source, selection and selected language.

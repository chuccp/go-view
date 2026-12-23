package view

import (
	"strings"
	"unicode"
)

// SetSelectable enables pointer selection and clipboard copy on this label.
// Ctrl+A selects the full value and Ctrl+C writes the selection to the
// platform clipboard.
func (t *TextView) SetSelectable(selectable bool) ViewRef {
	if t == nil {
		return nil
	}
	t.selectable = selectable
	t.SetFocusable(selectable)
	if !selectable {
		t.ClearSelection()
	}
	return t.View
}

// IsSelectable reports whether pointer and keyboard selection are enabled.
func (t *TextView) IsSelectable() bool {
	return t != nil && t.selectable
}

// SetSelection selects a rune range. Invalid indexes are clamped.
func (t *TextView) SetSelection(start, end int) *TextView {
	if t == nil {
		return nil
	}
	runes := []rune(t.GetText())
	t.selectionStart = clampInt(start, 0, len(runes))
	t.selectionEnd = clampInt(end, 0, len(runes))
	t.selectionAnchor = t.selectionStart
	t.Invalidate()
	return t
}

// SelectAll selects the full text.
func (t *TextView) SelectAll() *TextView {
	if t == nil {
		return nil
	}
	t.selectionStart = 0
	t.selectionEnd = len([]rune(t.GetText()))
	t.selectionAnchor = 0
	t.Invalidate()
	return t
}

// ClearSelection removes the current selection.
func (t *TextView) ClearSelection() *TextView {
	if t == nil {
		return nil
	}
	t.selectionStart = 0
	t.selectionEnd = 0
	t.selectionAnchor = 0
	t.selecting = false
	t.Invalidate()
	return t
}

// Selection returns the normalized rune range.
func (t *TextView) Selection() (start, end int) {
	if t == nil {
		return 0, 0
	}
	return t.normalizedSelection()
}

// SelectedText returns the selected rune range.
func (t *TextView) SelectedText() string {
	if t == nil {
		return ""
	}
	start, end := t.normalizedSelection()
	runes := []rune(t.GetText())
	if start >= end || start < 0 || end > len(runes) {
		return ""
	}
	return string(runes[start:end])
}

// Copy writes the selected text to the system clipboard.
func (t *TextView) Copy() bool {
	if t == nil {
		return false
	}
	text := t.SelectedText()
	if text == "" {
		return false
	}
	clipboard := t.clipboard()
	return clipboard != nil && clipboard.WriteText(text) == nil
}

// CopyAll writes the full text value to the system clipboard.
func (t *TextView) CopyAll() bool {
	return t != nil && CopyText(t.ctx, t.GetText())
}

func (t *TextView) clipboard() Clipboard {
	if t == nil || t.View == nil || t.View.ctx == nil {
		return nil
	}
	host, ok := t.View.ctx.(ClipboardHost)
	if !ok {
		return nil
	}
	return host.Clipboard()
}

// HandleMouseDown starts a pointer selection.
func (t *TextView) HandleMouseDown(v *View, ev *Event) {
	if t == nil || v == nil || ev == nil || !t.selectable || ev.Button != MouseLeft {
		return
	}
	index := t.indexAt(v, ev.OffsetX, ev.OffsetY)
	t.selectionStart, t.selectionEnd = index, index
	t.selectionAnchor = index
	t.selecting = true
	v.Invalidate()
}

// HandleMouseMove extends a pointer selection.
func (t *TextView) HandleMouseMove(v *View, ev *Event) {
	if t == nil || v == nil || ev == nil || !t.selecting {
		return
	}
	index := t.indexAt(v, ev.OffsetX, ev.OffsetY)
	if t.selectionAnchor <= index {
		t.selectionStart, t.selectionEnd = t.selectionAnchor, index
	} else {
		t.selectionStart, t.selectionEnd = index, t.selectionAnchor
	}
	v.Invalidate()
}

// HandleMouseUp ends pointer selection.
func (t *TextView) HandleMouseUp(_ *View, ev *Event) {
	if t == nil {
		return
	}
	t.selecting = false
}

// HandleDblClick selects the whitespace-delimited word under the pointer.
// HandleBlur clears selection when focus moves to another control.
func (t *TextView) HandleBlur(_ *View, _ *Event) {
	if t == nil {
		return
	}
	if start, end := t.normalizedSelection(); start != end || t.selecting {
		t.ClearSelection()
	}
}

func (t *TextView) HandleDblClick(v *View, ev *Event) {
	if t == nil || v == nil || ev == nil || !t.selectable {
		return
	}
	index := t.indexAt(v, ev.OffsetX, ev.OffsetY)
	runes := []rune(t.GetText())
	start, end := index, index
	for start > 0 && !unicode.IsSpace(runes[start-1]) {
		start--
	}
	for end < len(runes) && !unicode.IsSpace(runes[end]) {
		end++
	}
	t.selectionStart, t.selectionEnd = start, end
	t.selectionAnchor = start
	t.selecting = false
	v.Invalidate()
}

// CursorAt uses the I-beam over selectable text.
func (t *TextView) CursorAt(v *View, _, _ float32) CursorShape {
	if t == nil || v == nil || !t.selectable || v.isDisabled() {
		return CursorDefault
	}
	return CursorText
}

// HandleKeyDown implements select-all, copy and clear-selection keys.
func (t *TextView) HandleKeyDown(_ *View, ev *Event) {
	if t == nil || ev == nil || !t.selectable {
		return
	}
	switch ev.Key {
	case KeyA:
		if ev.CtrlKey {
			t.SelectAll()
			ev.PreventDefault()
		}
	case KeyC:
		if ev.CtrlKey {
			t.Copy()
			ev.PreventDefault()
		}
	case KeyEscape:
		if start, end := t.normalizedSelection(); start != end {
			t.ClearSelection()
			ev.PreventDefault()
		}
	}
}

// HandleContextMenu opens the built-in text copy menu.
func (t *TextView) HandleContextMenu(v *View, ev *Event) {
	if t == nil || v == nil || ev == nil || !t.selectable {
		return
	}
	start, end := t.normalizedSelection()
	showTextContextMenu(
		t.ctx,
		ev,
		start != end,
		t.Copy,
		t.CopyAll,
		func() { t.SelectAll() },
	)
}

func (t *TextView) normalizedSelection() (int, int) {
	if t == nil {
		return 0, 0
	}
	start, end := t.selectionStart, t.selectionEnd
	if start > end {
		start, end = end, start
	}
	return start, end
}

func (t *TextView) resetSelectionLayout() {
	if t == nil {
		return
	}
	t.selectionStart = 0
	t.selectionEnd = 0
	t.selectionAnchor = 0
	t.selecting = false
	t.selectionDirty = true
	t.selectionText = ""
	t.selectionOffsets = t.selectionOffsets[:0]
	t.selectionLines = nil
}

func (t *TextView) drawSelection(
	v *View,
	c Canvas,
	bounds Rect,
	text string,
	p Paint,
	textX float32,
	size Size,
) {
	if t == nil || !t.selectable || c == nil {
		return
	}
	t.updateSelectionOffsets(c, p, text, textX-bounds.Left)
	start, end := t.normalizedSelection()
	if start >= end || len(t.selectionOffsets) != len([]rune(text))+1 {
		return
	}
	left := t.selectionDrawX + t.selectionOffsets[start]
	right := t.selectionDrawX + t.selectionOffsets[end]
	left = max(left, bounds.Left)
	right = min(right, bounds.Right)
	if right <= left {
		return
	}
	color := v.Theme().Accent.Alpha(0.26 * v.effectiveAlpha())
	if !v.HasFocus() {
		color = v.Theme().TextMuted.Alpha(0.20 * v.effectiveAlpha())
	}
	top := bounds.Top + (bounds.Height()-size.Height)/2
	c.DrawRect(Rect{
		Left:   left,
		Top:    top,
		Right:  right,
		Bottom: top + size.Height,
	}, Paint{Color: color})
}

func (t *TextView) updateSelectionOffsets(
	c Canvas,
	p Paint,
	text string,
	originX float32,
) {
	runes := []rune(text)
	if !t.selectionDirty && t.selectionText == text &&
		len(t.selectionOffsets) == len(runes)+1 &&
		t.selectionFontSize == p.TextSize && t.selectionBold == p.Bold {
		t.selectionDrawX = originX
		return
	}
	t.selectionOffsets = make([]float32, len(runes)+1)
	for index := 1; index <= len(runes); index++ {
		t.selectionOffsets[index] = c.MeasureText(string(runes[:index]), p).Width
	}
	t.selectionText = text
	t.selectionDrawX = originX
	t.selectionFontSize = p.TextSize
	t.selectionBold = p.Bold
	t.selectionDirty = false
}

func (t *TextView) indexAt(v *View, x, y float32) int {
	runes := []rune(t.GetText())
	if len(runes) == 0 {
		return 0
	}
	t.textMu.RLock()
	lines := append([]textSelectionLine(nil), t.selectionLines...)
	t.textMu.RUnlock()
	if len(lines) > 0 {
		line := &lines[0]
		bestDistance := float32(1e9)
		for index := range lines {
			candidate := &lines[index]
			if y >= candidate.top && y <= candidate.bottom {
				line = candidate
				break
			}
			distance := absf(y - (candidate.top+candidate.bottom)/2)
			if distance < bestDistance {
				bestDistance = distance
				line = candidate
			}
		}
		localX := x - line.left
		for index := range line.sources {
			if index+1 >= len(line.offsets) {
				break
			}
			middle := (line.offsets[index] + line.offsets[index+1]) / 2
			if localX < middle {
				if index < len(line.directions) && line.directions[index] {
					if line.sources[index] >= 0 {
						return line.sources[index] + 1
					}
				}
				return selectionBoundarySource(*line, index, false)
			}
		}
		if len(line.directions) > 0 && line.directions[len(line.directions)-1] {
			for index := len(line.sources) - 1; index >= 0; index-- {
				if line.sources[index] >= 0 {
					return line.sources[index]
				}
			}
			return 0
		}
		return selectionBoundarySource(*line, len(line.sources), true)
	}
	average := v.resolvedFontSize() * 0.55
	if average <= 0 {
		average = 8
	}
	return clampInt(int((x+average/2)/average), 0, len(runes))
}

func selectionBoundarySource(line textSelectionLine, boundary int, end bool) int {
	if len(line.sources) == 0 {
		return 0
	}
	if end {
		for index := len(line.sources) - 1; index >= 0; index-- {
			if line.sources[index] >= 0 {
				return line.sources[index] + 1
			}
		}
		return 0
	}
	for index := boundary; index < len(line.sources); index++ {
		if line.sources[index] >= 0 {
			return line.sources[index]
		}
	}
	for index := boundary - 1; index >= 0; index-- {
		if line.sources[index] >= 0 {
			return line.sources[index] + 1
		}
	}
	return 0
}

// CopyText writes a full text value to the clipboard. It is useful for
// generated cards that expose an explicit copy action.
func CopyText(ctx Context, text string) bool {
	if ctx == nil || strings.TrimSpace(text) == "" {
		return false
	}
	host, ok := ctx.(ClipboardHost)
	if !ok || host.Clipboard() == nil {
		return false
	}
	return host.Clipboard().WriteText(text) == nil
}

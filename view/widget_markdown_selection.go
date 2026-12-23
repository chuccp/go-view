package view

import (
	"strings"
	"unicode"
)

type markdownSelectionRun struct {
	start int
	end   int
	x     float32
	width float32
	text  string
	style markdownTextStyle
}

type markdownSelectionLine struct {
	start int
	end   int
	top   float32
	runs  []markdownSelectionRun
}

// SetSelectable enables or disables text selection on the rendered document.
func (m *MarkdownView) SetSelectable(selectable bool) ViewRef {
	if m == nil {
		return nil
	}
	m.selectable = selectable
	m.SetFocusable(selectable)
	if !selectable {
		m.ClearSelection()
	}
	return m.View
}

// IsSelectable reports whether rendered text can be selected and copied.
func (m *MarkdownView) IsSelectable() bool {
	return m != nil && m.selectable
}

// SetSelection selects a rune range in rendered-text coordinates.
func (m *MarkdownView) SetSelection(start, end int) *MarkdownView {
	if m == nil {
		return nil
	}
	length := len([]rune(m.selectionText))
	m.selectionStart = clampInt(start, 0, length)
	m.selectionEnd = clampInt(end, 0, length)
	m.selectionAnchor = m.selectionStart
	m.Invalidate()
	return m
}

// SelectAll selects all rendered text.
func (m *MarkdownView) SelectAll() *MarkdownView {
	if m == nil {
		return nil
	}
	m.selectionStart = 0
	m.selectionEnd = len([]rune(m.selectionText))
	m.selectionAnchor = 0
	m.Invalidate()
	return m
}

// ClearSelection removes the current selection.
func (m *MarkdownView) ClearSelection() *MarkdownView {
	if m == nil {
		return nil
	}
	m.selectionStart = 0
	m.selectionEnd = 0
	m.selectionAnchor = 0
	m.selecting = false
	m.Invalidate()
	return m
}

// Selection returns the normalized rendered-text range.
func (m *MarkdownView) Selection() (start, end int) {
	if m == nil {
		return 0, 0
	}
	return m.normalizedSelection()
}

// SelectedText returns the selected rendered text.
func (m *MarkdownView) SelectedText() string {
	if m == nil {
		return ""
	}
	start, end := m.normalizedSelection()
	runes := []rune(m.selectionText)
	if start >= end || start < 0 || end > len(runes) {
		return ""
	}
	return string(runes[start:end])
}

// Copy writes the selected rendered text to the system clipboard.
func (m *MarkdownView) Copy() bool {
	if m == nil {
		return false
	}
	text := m.SelectedText()
	if text == "" {
		return false
	}
	clipboard := m.clipboard()
	return clipboard != nil && clipboard.WriteText(text) == nil
}

// CopyAll writes all rendered text to the system clipboard.
func (m *MarkdownView) CopyAll() bool {
	return m != nil && CopyText(m.ctx, m.selectionText)
}

func (m *MarkdownView) clipboard() Clipboard {
	if m == nil || m.View == nil || m.View.ctx == nil {
		return nil
	}
	host, ok := m.View.ctx.(ClipboardHost)
	if !ok {
		return nil
	}
	return host.Clipboard()
}

func (m *MarkdownView) resetSelection() {
	if m == nil {
		return
	}
	m.selectionStart = 0
	m.selectionEnd = 0
	m.selectionAnchor = 0
	m.selecting = false
	m.selectionText = ""
	m.selectionLines = nil
}

func (m *MarkdownView) normalizedSelection() (int, int) {
	if m == nil {
		return 0, 0
	}
	start, end := m.selectionStart, m.selectionEnd
	if start > end {
		start, end = end, start
	}
	return start, end
}

func (m *MarkdownView) buildSelectionModel() (string, []markdownSelectionLine) {
	if m == nil {
		return "", nil
	}
	var builder strings.Builder
	lines := make([]markdownSelectionLine, 0, len(m.lines))
	offset := 0
	for lineIndex, line := range m.lines {
		model := markdownSelectionLine{
			start: offset,
			top:   line.top,
			runs:  make([]markdownSelectionRun, 0, len(line.runs)),
		}
		for _, run := range line.runs {
			if run.text == "" {
				continue
			}
			length := len([]rune(run.text))
			model.runs = append(model.runs, markdownSelectionRun{
				start: offset,
				end:   offset + length,
				x:     run.x,
				width: run.width,
				text:  run.text,
				style: run.style,
			})
			builder.WriteString(run.text)
			offset += length
		}
		model.end = offset
		lines = append(lines, model)
		if lineIndex+1 < len(m.lines) {
			builder.WriteByte('\n')
			offset++
		}
	}
	return builder.String(), lines
}

func (m *MarkdownView) drawLineSelection(
	v *View,
	c Canvas,
	bounds Rect,
	line markdownLine,
	model markdownSelectionLine,
	top float32,
) {
	if m == nil || !m.selectable {
		return
	}
	start, end := m.normalizedSelection()
	if start >= end {
		return
	}
	color := v.Theme().Accent.Alpha(0.26 * v.effectiveAlpha())
	if !v.HasFocus() {
		color = v.Theme().TextMuted.Alpha(0.20 * v.effectiveAlpha())
	}
	for _, run := range model.runs {
		selectedStart := max(start, run.start)
		selectedEnd := min(end, run.end)
		if selectedStart >= selectedEnd {
			continue
		}
		runes := []rune(run.text)
		localStart := selectedStart - run.start
		localEnd := selectedEnd - run.start
		paint := markdownPaint(v, run.style)
		left := bounds.Left + run.x
		if localStart > 0 {
			left += c.MeasureText(string(runes[:localStart]), paint).Width
		}
		right := bounds.Left + run.x
		if localEnd > 0 {
			right += c.MeasureText(string(runes[:localEnd]), paint).Width
		}
		if right <= left {
			right = left + 1
		}
		c.DrawRect(Rect{
			Left:   left,
			Top:    top + 1,
			Right:  right,
			Bottom: top + line.height - 1,
		}, Paint{Color: color})
	}
}

// HandleMarkdownMouseDown starts selection unless a link consumes the press.
func (m *MarkdownView) HandleMarkdownMouseDown(v *View, ev *Event) bool {
	if m == nil || v == nil || ev == nil || ev.Button != MouseLeft ||
		!m.selectable {
		return false
	}
	index := m.selectionIndexAt(v, ev.OffsetX, ev.OffsetY)
	m.selectionStart, m.selectionEnd = index, index
	m.selectionAnchor = index
	m.selecting = true
	v.Invalidate()
	return true
}

// HandleMarkdownMouseMove extends the active rendered-text selection.
func (m *MarkdownView) HandleMarkdownMouseMove(v *View, ev *Event) {
	if m == nil || v == nil || ev == nil || !m.selecting {
		return
	}
	index := m.selectionIndexAt(v, ev.OffsetX, ev.OffsetY)
	if m.selectionAnchor <= index {
		m.selectionStart, m.selectionEnd = m.selectionAnchor, index
	} else {
		m.selectionStart, m.selectionEnd = index, m.selectionAnchor
	}
	v.Invalidate()
}

// HandleMarkdownMouseUp ends selection.
func (m *MarkdownView) HandleMarkdownMouseUp() {
	if m != nil {
		m.selecting = false
	}
}

// HandleMarkdownDblClick selects the word under the pointer.
func (m *MarkdownView) HandleMarkdownDblClick(v *View, ev *Event) {
	if m == nil || v == nil || ev == nil || !m.selectable {
		return
	}
	index := m.selectionIndexAt(v, ev.OffsetX, ev.OffsetY)
	runes := []rune(m.selectionText)
	start, end := index, index
	for start > 0 && !unicode.IsSpace(runes[start-1]) {
		start--
	}
	for end < len(runes) && !unicode.IsSpace(runes[end]) {
		end++
	}
	m.selectionStart, m.selectionEnd = start, end
	m.selectionAnchor = start
	m.selecting = false
	v.Invalidate()
}

// HandleMarkdownKeyDown implements select-all, copy and clear-selection keys.
func (m *MarkdownView) HandleMarkdownKeyDown(ev *Event) bool {
	if m == nil || ev == nil || !m.selectable || !ev.CtrlKey {
		return false
	}
	switch ev.Key {
	case KeyA:
		m.SelectAll()
	case KeyC:
		m.Copy()
	default:
		return false
	}
	ev.PreventDefault()
	return true
}

// HandleContextMenu opens the built-in Markdown copy menu.
func (m *MarkdownView) HandleContextMenu(v *View, ev *Event) {
	if m == nil || v == nil || ev == nil || !m.selectable {
		return
	}
	start, end := m.normalizedSelection()
	showTextContextMenu(
		m.ctx,
		ev,
		start != end,
		m.Copy,
		m.CopyAll,
		func() { m.SelectAll() },
	)
}

func (m *MarkdownView) selectionIndexAt(v *View, x, y float32) int {
	if m == nil || len(m.selectionLines) == 0 {
		return 0
	}
	localY := y + m.scrollY
	lineIndex := len(m.selectionLines) - 1
	for index, line := range m.selectionLines {
		if localY < line.top {
			lineIndex = max(index-1, 0)
			break
		}
		if index+1 < len(m.selectionLines) &&
			localY < m.selectionLines[index+1].top {
			lineIndex = index
			break
		}
	}
	line := m.selectionLines[lineIndex]
	if len(line.runs) == 0 || x <= line.runs[0].x {
		return line.start
	}
	for _, run := range line.runs {
		if x > run.x+run.width {
			continue
		}
		runes := []rune(run.text)
		paint := markdownPaint(v, run.style)
		for index := 0; index < len(runes); index++ {
			left := run.x
			right := run.x
			if m.selectionCanvas != nil {
				left += m.selectionCanvas.MeasureText(string(runes[:index]), paint).Width
				right += m.selectionCanvas.MeasureText(string(runes[:index+1]), paint).Width
			} else {
				average := v.resolvedFontSize() * 0.55
				left += float32(index) * average
				right += float32(index+1) * average
			}
			if x < (left+right)/2 {
				return run.start + index
			}
		}
		return run.end
	}
	return line.end
}

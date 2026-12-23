package view

import "encoding/json"

// RichTextStyle describes formatting applied to a run of rich text.
// Color and Background with zero alpha inherit their theme defaults.
type RichTextStyle struct {
	Bold          bool
	Italic        bool
	Underline     bool
	Strikethrough bool
	Color         Color
	Background    Color
}

// RichTextSpan is a run of text sharing one style.
type RichTextSpan struct {
	Text  string
	Style RichTextStyle
}

// RichTextEditor is a multiline editor that keeps formatting per rune. It
// supports bold, italic, underline, strikethrough, foreground/background
// colors, selection formatting, IME composition and the EditText undo stack.
type RichTextEditor struct {
	*EditText

	styles    []RichTextStyle
	active    RichTextStyle
	styleUndo [][]RichTextStyle
	styleRedo [][]RichTextStyle
}

// NewRichTextEditor creates an empty rich text editor.
func NewRichTextEditor(ctx Context) *RichTextEditor {
	field := NewEditText(ctx)
	editor := &RichTextEditor{EditText: field}
	field.View.content = editor
	field.SetMultiline(true)
	field.SetMinLines(4)
	editor.SetAccessibilityRole(AccessibilityTextField)
	return editor
}

// SetMultiline is retained for a chain-friendly API. RichTextEditor is always
// multiline.
func (r *RichTextEditor) SetMultiline(bool) *RichTextEditor {
	if r != nil && r.EditText != nil {
		r.EditText.SetMultiline(true)
	}
	return r
}

// SetSelection selects a rune range.
func (r *RichTextEditor) SetSelection(start, end int) *RichTextEditor {
	if r != nil && r.EditText != nil {
		r.EditText.SetSelection(start, end)
	}
	return r
}

// SelectAll selects the complete document.
func (r *RichTextEditor) SelectAll() *RichTextEditor {
	if r != nil && r.EditText != nil {
		r.EditText.SelectAll()
	}
	return r
}

// SetSpans replaces the document with styled text and places the caret at the
// end. Adjacent spans are merged when formatting is identical.
func (r *RichTextEditor) SetSpans(spans []RichTextSpan) *RichTextEditor {
	if r == nil {
		return nil
	}
	var text []rune
	var styles []RichTextStyle
	for _, span := range spans {
		runes := []rune(span.Text)
		if len(runes) == 0 {
			continue
		}
		text = append(text, runes...)
		for range runes {
			styles = append(styles, span.Style)
		}
	}
	r.EditText.SetText(string(text))
	r.styles = styles
	r.normalizeStyles()
	r.styleUndo = nil
	r.styleRedo = nil
	r.Invalidate()
	return r
}

// SetText replaces the document with unformatted text.
func (r *RichTextEditor) SetText(text string) *RichTextEditor {
	return r.SetSpans([]RichTextSpan{{Text: text}})
}

// Spans returns a merged copy of the document's styled runs.
func (r *RichTextEditor) Spans() []RichTextSpan {
	if r == nil || len(r.text) == 0 {
		return nil
	}
	r.normalizeStyles()
	spans := make([]RichTextSpan, 0, len(r.styles))
	start := 0
	for i := 1; i <= len(r.text); i++ {
		if i < len(r.text) && r.styles[i] == r.styles[start] {
			continue
		}
		spans = append(spans, RichTextSpan{
			Text:  string(r.text[start:i]),
			Style: r.styles[start],
		})
		start = i
	}
	return spans
}

// ActiveStyle returns the style used for newly typed text.
func (r *RichTextEditor) ActiveStyle() RichTextStyle {
	if r == nil {
		return RichTextStyle{}
	}
	return r.active
}

// SetActiveStyle sets formatting for newly typed text.
func (r *RichTextEditor) SetActiveStyle(style RichTextStyle) *RichTextEditor {
	if r != nil {
		r.active = style
	}
	return r
}

// Selection returns normalized rune offsets.
func (r *RichTextEditor) Selection() (int, int) {
	if r == nil || r.EditText == nil {
		return 0, 0
	}
	return r.normalizedSelection()
}

// ApplyStyle changes formatting in [start,end). A zero-length range changes
// the active style instead.
func (r *RichTextEditor) ApplyStyle(start, end int, style RichTextStyle) *RichTextEditor {
	if r == nil {
		return nil
	}
	start = clampInt(start, 0, len(r.text))
	end = clampInt(end, 0, len(r.text))
	if start > end {
		start, end = end, start
	}
	if start == end {
		r.active = style
		return r
	}
	r.normalizeStyles()
	for i := start; i < end; i++ {
		r.styles[i] = style
	}
	r.Invalidate()
	return r
}

// SetSelectionStyle applies style to the current selection, or sets the active
// style when there is no selection.
func (r *RichTextEditor) SetSelectionStyle(style RichTextStyle) *RichTextEditor {
	if r == nil {
		return nil
	}
	start, end := r.normalizedSelection()
	return r.ApplyStyle(start, end, style)
}

// ToggleBold toggles bold on the selection or active input style.
func (r *RichTextEditor) ToggleBold() *RichTextEditor {
	return r.toggleStyle(func(style *RichTextStyle) { style.Bold = !style.Bold })
}

// ToggleItalic toggles italic on the selection or active input style.
func (r *RichTextEditor) ToggleItalic() *RichTextEditor {
	return r.toggleStyle(func(style *RichTextStyle) { style.Italic = !style.Italic })
}

// ToggleUnderline toggles underline on the selection or active input style.
func (r *RichTextEditor) ToggleUnderline() *RichTextEditor {
	return r.toggleStyle(func(style *RichTextStyle) { style.Underline = !style.Underline })
}

// ToggleStrikethrough toggles strikethrough on the selection or active input
// style.
func (r *RichTextEditor) ToggleStrikethrough() *RichTextEditor {
	return r.toggleStyle(func(style *RichTextStyle) { style.Strikethrough = !style.Strikethrough })
}

// ClearFormatting removes character formatting from the selection or resets
// the active input style.
func (r *RichTextEditor) ClearFormatting() *RichTextEditor {
	if r == nil {
		return nil
	}
	start, end := r.normalizedSelection()
	if start == end {
		r.active = RichTextStyle{}
		return r
	}
	return r.ApplyStyle(start, end, RichTextStyle{})
}

func (r *RichTextEditor) toggleStyle(toggle func(*RichTextStyle)) *RichTextEditor {
	if r == nil {
		return nil
	}
	start, end := r.normalizedSelection()
	if start == end {
		toggle(&r.active)
		return r
	}
	r.normalizeStyles()
	style := r.styles[start]
	toggle(&style)
	return r.ApplyStyle(start, end, style)
}

// OnTextInput edits text and applies formatting to newly inserted runes.
func (r *RichTextEditor) HandleTextInput(v *View, ev *Event) {
	if r == nil || r.EditText == nil {
		return
	}
	r.edit(func() { r.EditText.HandleTextInput(r.View, ev) })
}

// OnKeyDown handles formatting shortcuts and tracks styling across edits and
// undo/redo. All other editing behavior is delegated to EditText.
func (r *RichTextEditor) HandleKeyDown(v *View, ev *Event) {
	if r == nil || r.EditText == nil || ev == nil {
		return
	}
	if r.composing {
		r.EditText.HandleKeyDown(r.View, ev)
		return
	}
	if ev.CtrlKey && !ev.AltKey {
		switch ev.Key {
		case KeyB:
			r.ToggleBold()
			ev.PreventDefault()
			return
		case KeyI:
			r.ToggleItalic()
			ev.PreventDefault()
			return
		case KeyU:
			r.ToggleUnderline()
			ev.PreventDefault()
			return
		case KeyZ:
			if ev.ShiftKey {
				r.Redo()
			} else {
				r.Undo()
			}
			ev.PreventDefault()
			return
		case KeyY:
			r.Redo()
			ev.PreventDefault()
			return
		case KeyC:
			r.Copy()
			ev.PreventDefault()
			return
		case KeyX:
			r.Cut()
			ev.PreventDefault()
			return
		case KeyV:
			r.Paste()
			ev.PreventDefault()
			return
		}
	}
	r.edit(func() { r.EditText.HandleKeyDown(r.View, ev) })
}

// Undo restores text and formatting from the previous edit.
func (r *RichTextEditor) Undo() bool {
	if r == nil || r.EditText == nil || !r.EditText.CanUndo() {
		return false
	}
	return r.restoreHistory(&r.styleUndo, &r.styleRedo, r.EditText.Undo)
}

// Redo reapplies the most recently undone edit and its formatting.
func (r *RichTextEditor) Redo() bool {
	if r == nil || r.EditText == nil || !r.EditText.CanRedo() {
		return false
	}
	return r.restoreHistory(&r.styleRedo, &r.styleUndo, r.EditText.Redo)
}

func (r *RichTextEditor) restoreHistory(from, to *[][]RichTextStyle, apply func() bool) bool {
	if len(*from) == 0 {
		return false
	}
	current := append([]RichTextStyle(nil), r.styles...)
	if !apply() {
		return false
	}
	last := len(*from) - 1
	style := (*from)[last]
	*from = (*from)[:last]
	*to = append(*to, current)
	r.styles = append(r.styles[:0], style...)
	r.normalizeStyles()
	return true
}

func (r *RichTextEditor) edit(edit func()) {
	beforeText := append([]rune(nil), r.text...)
	beforeStyles := append([]RichTextStyle(nil), r.styles...)
	edit()
	if string(beforeText) == string(r.text) {
		return
	}
	r.styles = reconcileRichStyles(beforeText, r.text, beforeStyles, r.active)
	r.styleUndo = append(r.styleUndo, beforeStyles)
	r.styleRedo = nil
	if r.undoLimit > 0 && len(r.styleUndo) > r.undoLimit {
		r.styleUndo = append([][]RichTextStyle(nil), r.styleUndo[len(r.styleUndo)-r.undoLimit:]...)
	}
	r.normalizeStyles()
}

func reconcileRichStyles(oldText, newText []rune, oldStyles []RichTextStyle, active RichTextStyle) []RichTextStyle {
	if len(oldText) == len(newText) && string(oldText) == string(newText) {
		return append([]RichTextStyle(nil), oldStyles...)
	}
	prefix := 0
	for prefix < len(oldText) && prefix < len(newText) && oldText[prefix] == newText[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(oldText)-prefix && suffix < len(newText)-prefix &&
		oldText[len(oldText)-1-suffix] == newText[len(newText)-1-suffix] {
		suffix++
	}
	if len(oldStyles) != len(oldText) {
		oldStyles = make([]RichTextStyle, len(oldText))
	}
	result := make([]RichTextStyle, 0, len(newText))
	result = append(result, oldStyles[:prefix]...)
	for i := prefix; i < len(newText)-suffix; i++ {
		result = append(result, active)
	}
	result = append(result, oldStyles[len(oldStyles)-suffix:]...)
	return result
}

func (r *RichTextEditor) normalizeStyles() {
	if r == nil {
		return
	}
	n := len(r.text)
	if len(r.styles) == n {
		return
	}
	if len(r.styles) > n {
		r.styles = r.styles[:n]
		return
	}
	style := r.active
	if len(r.styles) > 0 {
		style = r.styles[len(r.styles)-1]
	}
	for len(r.styles) < n {
		r.styles = append(r.styles, style)
	}
}

// MeasureContent implements Measurer through the underlying multiline field.
func (r *RichTextEditor) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if r == nil || r.EditText == nil {
		return Size{}
	}
	return r.EditText.MeasureContent(v, c, width, height)
}

// DrawContent paints styled runs, selection and the caret.
func (r *RichTextEditor) DrawContent(v *View, c Canvas, bounds Rect) {
	if r == nil || r.EditText == nil || c == nil {
		return
	}
	if r.composing {
		r.EditText.DrawContent(v, c, bounds)
		return
	}
	r.normalizeStyles()
	base := r.EditText.paint(v)
	lineHeight := r.EditText.logicalLineHeight(v)
	width := max(bounds.Width(), 1)
	if r.linesDirty || r.linesWidth != width {
		r.lines = r.EditText.layoutLines(c, base, r.text, width)
		r.linesDirty = false
		r.linesWidth = width
	}
	caretRow := lineIndexAt(r.lines, r.selEnd)
	caretLine := r.lines[caretRow]
	caretX := lineOffsetX(c, base, r.text, caretLine, r.selEnd)
	caretY := float32(caretRow) * lineHeight
	maxScrollY := max(0, float32(len(r.lines))*lineHeight-bounds.Height())
	if caretY-r.scrollY > bounds.Height()-lineHeight {
		r.scrollY = caretY - bounds.Height() + lineHeight
	}
	if caretY < r.scrollY {
		r.scrollY = caretY
	}
	r.scrollY = clampFloat(r.scrollY, 0, maxScrollY)

	if r.selStart != r.selEnd {
		r.EditText.drawMultilineSelection(v, c, base, r.text, r.lines, lineHeight)
	}
	for lineIndex, line := range r.lines {
		top := bounds.Top + float32(lineIndex)*lineHeight - r.scrollY
		if top+lineHeight < bounds.Top || top > bounds.Bottom {
			continue
		}
		r.drawStyledLine(v, c, line, top, lineHeight, base)
	}
	caret := Rect{
		Left:   bounds.Left + caretX,
		Top:    bounds.Top + caretY - r.scrollY,
		Right:  bounds.Left + caretX + 1,
		Bottom: bounds.Top + caretY - r.scrollY + lineHeight,
	}
	r.EditText.drawCaretAt(v, c, base, caret)
	r.caretBounds = Rect{
		Left:   v.padding.Left + caret.Left,
		Top:    v.padding.Top + caret.Top,
		Right:  v.padding.Left + caret.Right,
		Bottom: v.padding.Top + caret.Bottom,
	}
	r.caretValid = true
}

func (r *RichTextEditor) drawStyledLine(
	v *View,
	c Canvas,
	line editTextLine,
	top, lineHeight float32,
	base Paint,
) {
	x := float32(0)
	for start := line.start; start < line.end; {
		end := start + 1
		style := r.styles[start]
		for end < line.end && r.styles[end] == style {
			end++
		}
		text := string(r.text[start:end])
		paint := base
		paint.Bold = paint.Bold || style.Bold
		paint.Italic = style.Italic
		if style.Color.A != 0 {
			paint.Color = style.Color.Alpha(v.effectiveAlpha())
		}
		width := c.MeasureText(text, paint).Width
		if style.Background.A != 0 {
			c.DrawRect(
				Rect{Left: x, Top: top, Right: x + width, Bottom: top + lineHeight},
				Paint{Color: style.Background.Alpha(v.effectiveAlpha())},
			)
		}
		baseline := top + (lineHeight-base.TextSize*1.4)/2 + base.TextSize*1.1
		c.DrawText(text, x, baseline, paint)
		if style.Underline {
			c.DrawRect(
				Rect{Left: x, Top: baseline + 2, Right: x + width, Bottom: baseline + 3},
				Paint{Color: paint.Color},
			)
		}
		if style.Strikethrough {
			y := baseline - base.TextSize*0.3
			c.DrawRect(
				Rect{Left: x, Top: y, Right: x + width, Bottom: y + 1},
				Paint{Color: paint.Color},
			)
		}
		x += width
		start = end
	}
}

// SaveViewState saves text, selection, document styles and active style.
func (r *RichTextEditor) SaveViewState(v *View, state StateWriter) {
	if r == nil || r.EditText == nil || state == nil {
		return
	}
	r.EditText.SaveViewState(v, state)
	data, _ := json.Marshal(struct {
		Spans  []RichTextSpan `json:"spans"`
		Active RichTextStyle  `json:"active"`
	}{Spans: r.Spans(), Active: r.active})
	state.PutString("richText", string(data))
}

// RestoreViewState restores text, selection and formatting.
func (r *RichTextEditor) RestoreViewState(v *View, state StateReader) {
	if r == nil || r.EditText == nil || state == nil {
		return
	}
	r.EditText.RestoreViewState(v, state)
	if encoded, ok := state.GetString("richText"); ok {
		var document struct {
			Spans  []RichTextSpan `json:"spans"`
			Active RichTextStyle  `json:"active"`
		}
		if json.Unmarshal([]byte(encoded), &document) == nil {
			r.styles = nil
			for _, span := range document.Spans {
				for range []rune(span.Text) {
					r.styles = append(r.styles, span.Style)
				}
			}
			r.active = document.Active
		}
	}
	r.normalizeStyles()
	r.styleUndo = nil
	r.styleRedo = nil
	if v != nil {
		v.Invalidate()
	}
}

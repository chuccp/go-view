package view

import (
	"encoding/json"
	"strings"
	"sync"
)

// TextView draws a single line of selectable text. Mouse dragging, word
// double-click, Ctrl+A and Ctrl+C are available without extra configuration.
type TextView struct {
	*View
	textMu         sync.RWMutex
	layoutMu       sync.Mutex
	text           string
	maxWidth       float32
	ellipsis       bool
	wrapMode       TextWrapMode
	whitespaceMode TextWhitespaceMode
	overflowMode   TextOverflowMode
	maxLines       int
	textTransform  TextTransformMode
	verticalAlign  TextVerticalAlignment
	shadows        []TextShadow
	spans          []TextSpan

	selectable        bool
	selectionStart    int
	selectionEnd      int
	selectionAnchor   int
	selecting         bool
	selectionDirty    bool
	selectionText     string
	selectionOffsets  []float32
	selectionDrawX    float32
	selectionFontSize float32
	selectionBold     bool
	selectionLines    []textSelectionLine

	paragraphCache  map[textParagraphKey][]textLayoutLine
	richCache       map[richParagraphKey][]richTextLine
	lineHeightCache map[textLineHeightKey]float32
	textCacheStats  TextLayoutCacheStats
}

// NewTextView creates a text view.
func NewTextView(ctx Context, text ...string) *TextView {
	t := &TextView{
		selectable:    true,
		verticalAlign: TextVerticalCenter,
	}
	t.View = NewCustomView(ctx, t)
	t.SetFocusable(true)
	if len(text) > 0 {
		t.text = text[0]
	}
	return t
}

// SetText sets the text and schedules layout/draw.
func (t *TextView) SetText(s string) *TextView {
	if t == nil {
		return nil
	}
	t.textMu.Lock()
	if t.text == s {
		t.textMu.Unlock()
		return t
	}
	t.text = s
	t.spans = nil
	t.textMu.Unlock()
	t.resetSelectionLayout()
	t.announceLive(s)
	t.RequestLayout()
	return t
}

// SetTextNoLayout changes text when the view's measured bounds are already
// constrained by its parent. It announces and repaints without reflowing the
// window, which is intended for high-frequency single-line status updates.
func (t *TextView) SetTextNoLayout(s string) *TextView {
	if t == nil {
		return nil
	}
	t.textMu.Lock()
	if t.text == s {
		t.textMu.Unlock()
		return t
	}
	t.text = s
	t.spans = nil
	t.textMu.Unlock()
	t.resetSelectionLayout()
	t.announceLive(s)
	t.Invalidate()
	return t
}

// Append adds delta to the current View state. It does not render immediately;
// the next frame commits the final accumulated text and layout.
func (t *TextView) Append(delta string) *TextView {
	if t == nil || delta == "" {
		return t
	}
	t.textMu.Lock()
	t.text += delta
	t.spans = nil
	text := t.text
	t.textMu.Unlock()
	t.resetSelectionLayout()
	t.announceLive(text)
	t.RequestLayout()
	return t
}

// GetText returns the current text.
func (t *TextView) GetText() string {
	if t == nil {
		return ""
	}
	t.textMu.RLock()
	defer t.textMu.RUnlock()
	return t.text
}

// SetSpans replaces displayed text and its optional formatting. GetText and
// copied content are the concatenated span text.
func (t *TextView) SetSpans(spans []TextSpan) *TextView {
	if t == nil {
		return nil
	}
	cloned := cloneTextSpans(spans)
	var builder strings.Builder
	for _, span := range cloned {
		builder.WriteString(span.Text)
	}
	t.textMu.Lock()
	t.text = builder.String()
	t.spans = cloned
	t.textMu.Unlock()
	t.resetSelectionLayout()
	t.announceLive(builder.String())
	t.RequestLayout()
	return t
}

// Spans returns a copy of formatting spans. Plain text is returned as one span.
func (t *TextView) Spans() []TextSpan {
	if t == nil {
		return nil
	}
	t.textMu.RLock()
	defer t.textMu.RUnlock()
	if len(t.spans) > 0 {
		return cloneTextSpans(t.spans)
	}
	if t.text == "" {
		return nil
	}
	return []TextSpan{{Text: t.text}}
}

// SetMaxWidth caps the measured and drawn text width and truncates with an
// ellipsis when the text does not fit.
func (t *TextView) SetMaxWidth(width float32) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.maxWidth = max(width, 0)
		t.ellipsis = true
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetEllipsis controls whether text longer than the available width is
// truncated with an ellipsis.
func (t *TextView) SetEllipsis(enabled bool) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.ellipsis = enabled
		if enabled {
			t.overflowMode = TextOverflowEllipsis
		} else {
			t.overflowMode = TextOverflowClip
		}
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetWrapMode controls automatic line wrapping.
func (t *TextView) SetWrapMode(mode TextWrapMode) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.wrapMode = mode
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetWhitespaceMode controls whether whitespace is preserved or normalized.
func (t *TextView) SetWhitespaceMode(mode TextWhitespaceMode) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.whitespaceMode = mode
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetTextOverflow selects clipping or ellipsis when the line budget is
// exceeded.
func (t *TextView) SetTextOverflow(mode TextOverflowMode) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.overflowMode = mode
		t.ellipsis = mode == TextOverflowEllipsis
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetMaxLines limits displayed lines. Zero means unlimited.
func (t *TextView) SetMaxLines(lines int) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.maxLines = max(lines, 0)
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetTextTransform changes displayed casing without changing GetText or copied
// text.
func (t *TextView) SetTextTransform(mode TextTransformMode) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.textTransform = mode
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetVerticalAlignment controls placement of the text block within the View.
func (t *TextView) SetVerticalAlignment(alignment TextVerticalAlignment) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.verticalAlign = alignment
		t.textMu.Unlock()
		t.requestStateRefresh(true)
	}
	return t
}

// SetTextShadows replaces shadow passes drawn behind text.
func (t *TextView) SetTextShadows(shadows ...TextShadow) *TextView {
	if t != nil {
		t.textMu.Lock()
		t.shadows = append(t.shadows[:0], shadows...)
		t.textMu.Unlock()
		t.requestStateRefresh(false)
	}
	return t
}

// SaveViewState saves the text for automatic Window state restoration.
func (t *TextView) SaveViewState(_ *View, state StateWriter) {
	if t == nil || state == nil {
		return
	}
	state.PutString("text", t.GetText())
	if spans := t.Spans(); len(spans) > 0 && hasStyledTextSpans(spans) {
		if data, err := json.Marshal(spans); err == nil {
			state.PutBytes("textSpans", data)
		}
	}
}

// RestoreViewState restores text saved by SaveViewState.
func (t *TextView) RestoreViewState(_ *View, state StateReader) {
	if t == nil || state == nil {
		return
	}
	if text, ok := state.GetString("text"); ok {
		if data, exists := state.GetBytes("textSpans"); exists {
			var spans []TextSpan
			if json.Unmarshal(data, &spans) == nil {
				t.SetSpans(spans)
				return
			}
		}
		t.SetText(text)
	}
}

// SetGravity aligns the text within its content box.
func (t *TextView) SetGravity(g Gravity) *TextView {
	if t == nil {
		return nil
	}
	switch g & GravityCenterHorizontal {
	case GravityCenterHorizontal:
		t.textAlign = Center
	case GravityRight:
		t.textAlign = End
	default:
		t.textAlign = Start
	}
	t.Invalidate()
	return t
}

func (t *TextView) paint(v *View) Paint {
	return Paint{
		Color:         v.resolvedTextColor().Alpha(v.effectiveAlpha()),
		TextSize:      v.resolvedFontSize(),
		Bold:          v.resolvedBold() || v.resolvedFontWeight() >= 600,
		FontWeight:    v.resolvedFontWeight(),
		FontFamily:    v.resolvedFontFamily(),
		FontFamilies:  v.resolvedFontFamilySet(),
		Italic:        v.resolvedItalic(),
		LetterSpacing: v.resolvedLetterSpacing(),
		Align:         t.textAlign,
	}
}

// MeasureContent implements Measurer.
func (t *TextView) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	config := t.layoutConfig()
	if c == nil {
		lineCount := int64(1)
		if config.maxLines > 0 {
			lineCount = int64(config.maxLines)
		}
		return Size{Height: v.resolvedFontSize() * 1.4 * float32(lineCount)}
	}
	if hasStyledTextSpans(config.spans) {
		layout := t.layoutRichText(v, c, config, width.Size)
		return Size{Width: layout.width, Height: layout.height}
	}
	layout := t.layoutText(v, c, config, width.Size)
	return Size{Width: layout.width, Height: layout.height}
}

// DrawContent implements Drawer.
func (t *TextView) DrawContent(v *View, c Canvas, bounds Rect) {
	config := t.layoutConfig()
	if config.text == "" {
		return
	}
	if hasStyledTextSpans(config.spans) {
		layout := t.layoutRichText(v, c, config, bounds.Width())
		t.drawRichText(v, c, bounds, layout, config)
		return
	}
	layout := t.layoutText(v, c, config, bounds.Width())
	t.drawTextLayout(v, c, bounds, layout, config)
}

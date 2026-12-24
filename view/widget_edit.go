package view

import (
	"strings"
)

// EditText is a text editor with caret, selection and clipboard editing
// (Ctrl+C/X/V). It starts as a single-line field; SetMultiline enables soft
// wrapping and vertical editing. IME composition is drawn inline through
// OnComposition, and committed text arrives through OnTextInput.
type EditText struct {
	*View

	text        []rune
	hint        string
	selStart    int
	selEnd      int
	dragging    bool
	changed     bool
	onSubmit    func(string)
	multiline   bool
	minLines    int
	lineSpacing float32
	password    bool

	offsets      []float32 // cumulative DIP width of text[:i], len(text)+1
	offsetsDirty bool
	scrollX      float32
	scrollY      float32
	scrollLine   float32 // actual rendered line extent including line spacing
	scrollHeight float32 // laid-out text height used by the native scrollbar
	scrollbar    *Scrollbar
	lastCaret    int

	lines      []editTextLine
	linesDirty bool
	linesWidth float32
	preferredX float32
	preferX    bool

	undo      []editTextSnapshot
	redo      []editTextSnapshot
	undoLimit int

	composing         bool
	composition       []rune
	compositionCursor int
	caretBounds       Rect
	caretValid        bool
}

type editTextLine struct {
	start int
	end   int
	width float32
	xs    []float32
}

type editTextSnapshot struct {
	text     []rune
	selStart int
	selEnd   int
}

// NewEditText creates a single-line text field.
func NewEditText(ctx Context, text ...string) *EditText {
	e := &EditText{minLines: 1, linesDirty: true, undoLimit: 100, lastCaret: -1}
	e.View = NewCustomView(ctx, e)
	e.SetFocusable(true)
	e.SetClickable(true)
	e.SetPadding(8, 4, 8, 4)
	if len(text) > 0 {
		e.text = []rune(text[0])
	}
	e.selStart = len(e.text)
	e.selEnd = len(e.text)
	e.offsetsDirty = true
	e.applyTheme(themeOf(ctx))
	return e
}

// SetText replaces the text and moves the caret to the end.
func (e *EditText) SetText(s string) *EditText {
	if e == nil {
		return nil
	}
	e.text = []rune(s)
	e.selStart = len(e.text)
	e.selEnd = len(e.text)
	e.changed = false
	e.offsetsDirty = true
	e.linesDirty = true
	e.scrollX = 0
	e.scrollY = 0
	e.lastCaret = -1
	e.preferX = false
	e.undo = nil
	e.redo = nil
	e.clearComposition(nil)
	e.RequestLayout()
	e.Invalidate()
	return e
}

// SetUndoLimit sets the maximum number of retained edit snapshots. Zero
// disables undo and redo.
func (e *EditText) SetUndoLimit(limit int) *EditText {
	if e == nil {
		return nil
	}
	e.undoLimit = max(limit, 0)
	e.trimUndo()
	return e
}

// SetScrollbar enables an interactive vertical scrollbar for a bounded
// multiline editor. The scrollbar reuses the same geometry and wrapper paint
// options as ScrollView, but scrolls the editor's own text layout.
func (e *EditText) SetScrollbar(options ScrollbarOptions) *EditText {
	if e == nil {
		return nil
	}
	e.scrollbar = NewScrollbar(options)
	e.linesDirty = true
	e.RequestLayout()
	e.Invalidate()
	return e
}

// ScrollOffset returns the current vertical internal scroll offset.
func (e *EditText) ScrollOffset() float32 {
	if e == nil {
		return 0
	}
	return e.scrollY
}

// CanUndo reports whether an edit can be reverted.
func (e *EditText) CanUndo() bool { return e != nil && len(e.undo) > 0 }

// CanRedo reports whether an undone edit can be reapplied.
func (e *EditText) CanRedo() bool { return e != nil && len(e.redo) > 0 }

// Undo restores the text and selection from the previous edit.
func (e *EditText) Undo() bool {
	if e == nil || e.View == nil || len(e.undo) == 0 {
		return false
	}
	last := len(e.undo) - 1
	snapshot := e.undo[last]
	e.undo = e.undo[:last]
	e.redo = append(e.redo, e.currentSnapshot())
	e.restoreSnapshot(e.View, snapshot)
	return true
}

// Redo reapplies the most recently undone edit.
func (e *EditText) Redo() bool {
	if e == nil || e.View == nil || len(e.redo) == 0 {
		return false
	}
	last := len(e.redo) - 1
	snapshot := e.redo[last]
	e.redo = e.redo[:last]
	e.undo = append(e.undo, e.currentSnapshot())
	e.trimUndo()
	e.restoreSnapshot(e.View, snapshot)
	return true
}

// SetMultiline enables soft-wrapped, multi-line editing. Switching back to a
// single line converts embedded line breaks to spaces.
func (e *EditText) SetMultiline(multiline bool) *EditText {
	if e == nil || e.multiline == multiline {
		return e
	}
	e.multiline = multiline
	if !multiline {
		e.text = []rune(singleLineText(string(e.text)))
		e.selStart = clampInt(e.selStart, 0, len(e.text))
		e.selEnd = clampInt(e.selEnd, 0, len(e.text))
	}
	e.offsetsDirty = true
	e.linesDirty = true
	e.scrollX = 0
	e.scrollY = 0
	e.lastCaret = -1
	e.preferX = false
	e.undo = nil
	e.redo = nil
	e.RequestLayout()
	e.Invalidate()
	return e
}

// Multiline reports whether soft wrapping and vertical editing are enabled.
func (e *EditText) Multiline() bool {
	return e != nil && e.multiline
}

// SetPassword masks every character with a bullet while keeping the real text
// for editing and callbacks.
func (e *EditText) SetPassword(enabled bool) *EditText {
	if e == nil || e.password == enabled {
		return e
	}
	e.password = enabled
	e.offsetsDirty = true
	e.linesDirty = true
	e.RequestLayout()
	e.Invalidate()
	return e
}

// IsPassword reports whether the field masks its text.
func (e *EditText) IsPassword() bool { return e != nil && e.password }

func maskedRunes(runes []rune) []rune {
	out := make([]rune, len(runes))
	for i := range out {
		out[i] = '•'
	}
	return out
}

// SetMinLines sets the preferred visible line count. Values below one are
// ignored.
func (e *EditText) SetMinLines(lines int) *EditText {
	if e == nil || lines < 1 {
		return e
	}
	e.minLines = lines
	e.RequestLayout()
	e.Invalidate()
	return e
}

// SetLineSpacing sets extra vertical space between visual lines in DIPs.
func (e *EditText) SetLineSpacing(spacing float32) *EditText {
	if e == nil {
		return e
	}
	e.lineSpacing = max(spacing, 0)
	e.linesDirty = true
	e.RequestLayout()
	e.Invalidate()
	return e
}

// GetText returns the current text.
func (e *EditText) GetText() string {
	if e == nil {
		return ""
	}
	return string(e.text)
}

// SetHint sets the placeholder shown while the field is empty.
func (e *EditText) SetHint(hint string) *EditText {
	if e == nil {
		return nil
	}
	e.hint = hint
	e.RequestLayout()
	e.Invalidate()
	return e
}

// Hint returns the placeholder.
func (e *EditText) Hint() string {
	if e == nil {
		return ""
	}
	return e.hint
}

// GetHint is an alias for Hint.
func (e *EditText) GetHint() string { return e.Hint() }

// IsComposing reports whether an IME composition is active.
func (e *EditText) IsComposing() bool {
	return e != nil && e.composing
}

// CompositionText returns the current IME composition string.
func (e *EditText) CompositionText() string {
	if e == nil {
		return ""
	}
	return string(e.composition)
}

// SetSelection selects [start,end) in rune positions and moves the caret to
// end.
func (e *EditText) SetSelection(start, end int) *EditText {
	if e == nil {
		return nil
	}
	e.selStart = clampInt(start, 0, len(e.text))
	e.selEnd = clampInt(end, 0, len(e.text))
	e.preferX = false
	e.Invalidate()
	return e
}

// ReplaceSelection replaces the current selection with text, keeps the caret
// after the inserted text and records one undo step.
func (e *EditText) ReplaceSelection(text string) *EditText {
	if e == nil || e.View == nil {
		return e
	}
	e.replaceSelection(e.View, []rune(text))
	return e
}

// SelectAll selects the whole text.
func (e *EditText) SelectAll() *EditText {
	if e == nil {
		return nil
	}
	e.selStart = 0
	e.selEnd = len(e.text)
	e.preferX = false
	e.Invalidate()
	return e
}

// CaretPosition returns the caret position in runes.
func (e *EditText) CaretPosition() int {
	if e == nil {
		return 0
	}
	return e.selEnd
}

// Selection returns the normalized selection as rune indexes. The range is
// empty when the caret is collapsed.
func (e *EditText) Selection() (start, end int) {
	if e == nil {
		return 0, 0
	}
	return e.normalizedSelection()
}

// SelectedText returns the text inside the current selection.
func (e *EditText) SelectedText() string {
	if e == nil {
		return ""
	}
	start, end := e.normalizedSelection()
	if start < 0 {
		start = 0
	}
	if end > len(e.text) {
		end = len(e.text)
	}
	if start >= end {
		return ""
	}
	return string(e.text[start:end])
}

// Copy copies the selected text to the system clipboard. It returns false when
// nothing is selected or the context has no clipboard.
func (e *EditText) Copy() bool {
	if e == nil || e.View == nil {
		return false
	}
	start, end := e.normalizedSelection()
	if start == end {
		return false
	}
	clipboard := e.clipboardAdapter()
	if clipboard == nil {
		return false
	}
	return clipboard.WriteText(string(e.text[start:end])) == nil
}

func (e *EditText) clipboardAdapter() Clipboard {
	if e == nil || e.ctx == nil {
		return nil
	}
	host, ok := e.ctx.(ClipboardHost)
	if !ok {
		return nil
	}
	return host.Clipboard()
}

// Cut copies the selection to the clipboard and deletes it.
func (e *EditText) Cut() bool {
	if e == nil || e.View == nil || !e.Copy() {
		return false
	}
	e.replaceSelection(e.View, nil)
	return true
}

// Paste inserts clipboard text at the caret, replacing the selection.
func (e *EditText) Paste() bool {
	if e == nil || e.View == nil {
		return false
	}
	clipboard := e.clipboardAdapter()
	if clipboard == nil {
		return false
	}
	text, err := clipboard.ReadText()
	if err != nil {
		return false
	}
	text = e.cleanInput(text)
	if text == "" {
		return false
	}
	e.replaceSelection(e.View, []rune(text))
	return true
}

func singleLineText(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		switch r {
		case '\r', '\n', '\t':
			return ' '
		default:
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}
	}, text)
}

func (e *EditText) cleanInput(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		switch r {
		case '\r':
			return '\n'
		case '\n':
			if e != nil && e.multiline {
				return '\n'
			}
			return ' '
		case '\t':
			return ' '
		default:
			if r < 0x20 || r == 0x7f {
				return -1
			}
			return r
		}
	}, text)
}

// OnSubmit installs a callback invoked when Enter is pressed.
func (e *EditText) OnSubmit(fn func(string)) *EditText {
	if e != nil {
		e.onSubmit = fn
	}
	return e
}

// OnThemeChanged re-applies theme-derived colors and metrics.
func (e *EditText) OnThemeChanged(_ *View, theme *Theme) {
	e.applyTheme(theme)
	e.offsetsDirty = true
}

func (e *EditText) applyTheme(t *Theme) {
	if e == nil {
		return
	}
	if t == nil {
		t = LightTheme()
	}
	if !e.bgSet {
		e.bg = t.Surface
	}
	if !e.borderSet {
		e.borderWidth = 1
		if e.HasFocus() {
			e.borderColor = t.Accent
		} else {
			e.borderColor = t.Border
		}
	}
	if !e.radiusSet {
		e.radius = t.radius()
	}
	if !e.minHeightSet {
		e.minHeight = t.fontSize()*2 + 8
	}
	e.RequestLayout()
	e.Invalidate()
}

// MeasureContent implements Measurer.

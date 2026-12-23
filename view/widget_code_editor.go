package view

import (
	"strings"
)

// CodeTokenKind identifies a syntax highlighting category.
type CodeTokenKind uint8

const (
	CodeTokenText CodeTokenKind = iota
	CodeTokenKeyword
	CodeTokenString
	CodeTokenNumber
	CodeTokenComment
	CodeTokenOperator
)

// CodeToken is a contiguous syntax-highlighted run. Token text must preserve
// the source text exactly.
type CodeToken struct {
	Text string
	Kind CodeTokenKind
}

// CodeHighlighter returns tokens for one logical source line.
type CodeHighlighter func(line string) []CodeToken

// CodeEditor is a multiline source editor with line numbers, syntax
// highlighting, configurable tab insertion and automatic indentation.
type CodeEditor struct {
	*EditText

	language         string
	tabSize          int
	lineNumbers      bool
	highlightCurrent bool
	readOnly         bool
	highlighter      CodeHighlighter
	completion       CompletionProvider
	completionPopup  *editorCompletion
	gutterWidthPx    float32
	lineHeightPx     float32
	lastCaret        int
}

// NewCodeEditor creates an empty source editor.
func NewCodeEditor(ctx Context) *CodeEditor {
	field := NewEditText(ctx)
	editor := &CodeEditor{
		EditText:         field,
		language:         "text",
		tabSize:          4,
		lineNumbers:      true,
		highlightCurrent: true,
		lastCaret:        -1,
	}
	field.View.content = editor
	field.SetMultiline(true)
	field.SetMinLines(8)
	field.SetPadding(8, 6, 10, 6)
	editor.SetAccessibilityRole(AccessibilityTextField)
	return editor
}

// SetMultiline is retained for a chain-friendly API. CodeEditor is always
// multiline.
func (e *CodeEditor) SetMultiline(bool) *CodeEditor {
	if e != nil && e.EditText != nil {
		e.EditText.SetMultiline(true)
	}
	return e
}

// SetText replaces the source and places the caret at the end.
func (e *CodeEditor) SetText(text string) *CodeEditor {
	if e == nil {
		return nil
	}
	e.EditText.SetText(text)
	return e
}

// SetLanguage selects a built-in highlighter. Unknown languages use plain
// text. Built-ins are go, javascript/typescript, json, python, shell, sql and
// c/c++/java/csharp style lexing.
func (e *CodeEditor) SetLanguage(language string) *CodeEditor {
	if e == nil {
		return nil
	}
	e.language = strings.ToLower(strings.TrimSpace(language))
	if e.language == "" {
		e.language = "text"
	}
	e.Invalidate()
	return e
}

// Language returns the selected built-in language.
func (e *CodeEditor) Language() string {
	if e == nil {
		return ""
	}
	return e.language
}

// SetHighlighter replaces built-in highlighting. Passing nil restores it.
func (e *CodeEditor) SetHighlighter(highlighter CodeHighlighter) *CodeEditor {
	if e == nil {
		return nil
	}
	e.highlighter = highlighter
	e.Invalidate()
	return e
}

// SetTabSize sets the number of spaces inserted by Tab and Shift+Tab.
func (e *CodeEditor) SetTabSize(size int) *CodeEditor {
	if e == nil {
		return nil
	}
	e.tabSize = min(max(size, 1), 16)
	return e
}

// SetLineNumbers controls the source gutter.
func (e *CodeEditor) SetLineNumbers(visible bool) *CodeEditor {
	if e != nil && e.lineNumbers != visible {
		e.lineNumbers = visible
		e.RequestLayout()
		e.Invalidate()
	}
	return e
}

// SetHighlightCurrentLine controls the active-line background.
func (e *CodeEditor) SetHighlightCurrentLine(enabled bool) *CodeEditor {
	if e != nil && e.highlightCurrent != enabled {
		e.highlightCurrent = enabled
		e.Invalidate()
	}
	return e
}

// SetReadOnly prevents text mutations while retaining selection, scrolling and
// copy behavior.
func (e *CodeEditor) SetReadOnly(readOnly bool) *CodeEditor {
	if e != nil {
		e.readOnly = readOnly
	}
	return e
}

// ReadOnly reports whether mutation is disabled.
func (e *CodeEditor) ReadOnly() bool { return e != nil && e.readOnly }

// SetSelection selects a rune range and returns the CodeEditor for chaining.
func (e *CodeEditor) SetSelection(start, end int) *CodeEditor {
	if e != nil {
		e.EditText.SetSelection(start, end)
	}
	return e
}

// SelectAll selects the complete source.
func (e *CodeEditor) SelectAll() *CodeEditor {
	if e != nil {
		e.EditText.SelectAll()
	}
	return e
}

// MeasureContent implements Measurer.
func (e *CodeEditor) SaveViewState(v *View, state StateWriter) {
	if e == nil || e.EditText == nil || state == nil {
		return
	}
	e.EditText.SaveViewState(v, state)
	state.PutString("language", e.language)
}

// RestoreViewState restores source, selection and language.
func (e *CodeEditor) RestoreViewState(v *View, state StateReader) {
	if e == nil || e.EditText == nil || state == nil {
		return
	}
	e.EditText.RestoreViewState(v, state)
	if language, ok := state.GetString("language"); ok {
		e.SetLanguage(language)
	}
}

// HighlightCode applies a lightweight, allocation-conscious lexer suitable
// for editor display. Unknown languages are rendered as plain text.

package view

import "strings"

// CompletionItem is one code-editor completion suggestion. ReplaceStart and
// ReplaceEnd are rune positions in the source text.
type CompletionItem struct {
	Label        string
	Detail       string
	InsertText   string
	ReplaceStart int
	ReplaceEnd   int
}

// CompletionProvider supplies suggestions for the current source and caret.
type CompletionProvider interface {
	Complete(text string, caret int) []CompletionItem
}

// CompletionFunc adapts a function to CompletionProvider.
type CompletionFunc func(text string, caret int) []CompletionItem

func (f CompletionFunc) Complete(text string, caret int) []CompletionItem {
	if f == nil {
		return nil
	}
	return f(text, caret)
}

// SetCompletionProvider installs the code-completion source. Passing nil
// disables completion.
func (e *CodeEditor) SetCompletionProvider(provider CompletionProvider) *CodeEditor {
	if e == nil {
		return nil
	}
	e.closeCompletion()
	e.completion = provider
	return e
}

// ShowCompletions requests suggestions for the current caret.
func (e *CodeEditor) ShowCompletions() bool {
	if e == nil || e.completion == nil || e.IsComposing() {
		return false
	}
	start, end := e.Selection()
	if start != end {
		e.closeCompletion()
		return false
	}
	text := e.GetText()
	caret := e.CaretPosition()
	items := e.completion.Complete(text, caret)
	if len(items) == 0 {
		e.closeCompletion()
		return false
	}
	if len(items) > 12 {
		items = items[:12]
	}
	anchor, ok := e.CaretRectInWindow()
	if !ok {
		return false
	}
	e.closeCompletion()
	popup := &editorCompletion{editor: e, items: items, selected: 0}
	content := NewLinearLayout(e.ctx, Vertical)
	content.SetPadding(4, 4, 4, 4)
	content.SetGap(1)
	content.SetBackgroundColor(e.Theme().Surface)
	content.SetBorder(1, e.Theme().Border)
	content.SetRadius(e.Theme().radius())
	for i, item := range items {
		i, item := i, item
		row := NewButton(e.ctx)
		row.SetPadding(8, 4, 8, 4)
		row.SetTextSize(12)
		row.SetTextColor(e.Theme().Text)
		row.SetBackgroundColor(Transparent)
		row.SetText(completionLabel(item, i == 0))
		row.OnClick(func(*Event) { popup.accept(i) })
		content.AddView(row, LayoutParams{Width: MatchParent})
		popup.rows = append(popup.rows, row)
	}
	popup.popover = NewPopover(e.ctx, content,
		WithAnchorRect(anchor),
		WithWidth(280),
		WithOffset(0, 2),
		WithDismiss(func() {
			if e.completionPopup == popup {
				e.completionPopup = nil
			}
		}),
	)
	if !popup.popover.Show() {
		return false
	}
	e.completionPopup = popup
	return true
}

// CloseCompletions dismisses the completion popup.
func (e *CodeEditor) CloseCompletions() { e.closeCompletion() }

func (e *CodeEditor) refreshCompletion() {
	if e == nil || e.completion == nil {
		return
	}
	e.ShowCompletions()
}

func (e *CodeEditor) closeCompletion() {
	if e == nil || e.completionPopup == nil {
		return
	}
	popup := e.completionPopup
	e.completionPopup = nil
	popup.popover.Dismiss()
}

func (e *CodeEditor) handleCompletionKey(ev *Event) bool {
	if e == nil || e.completionPopup == nil || ev == nil {
		return false
	}
	popup := e.completionPopup
	switch ev.Key {
	case KeyDown:
		popup.selectIndex(popup.selected + 1)
	case KeyUp:
		popup.selectIndex(popup.selected - 1)
	case KeyTab, KeyEnter:
		popup.accept(popup.selected)
	case KeyEscape:
		e.closeCompletion()
	default:
		return false
	}
	ev.PreventDefault()
	ev.StopPropagation()
	return true
}

type editorCompletion struct {
	editor   *CodeEditor
	popover  *Popover
	items    []CompletionItem
	rows     []*Button
	selected int
}

func (c *editorCompletion) selectIndex(index int) {
	if c == nil || len(c.items) == 0 {
		return
	}
	if index < 0 {
		index = len(c.items) - 1
	}
	if index >= len(c.items) {
		index = 0
	}
	c.selected = index
	for i, row := range c.rows {
		row.SetText(completionLabel(c.items[i], i == index))
		if i == index {
			row.SetBackgroundColor(c.editor.Theme().SurfaceHover)
		} else {
			row.SetBackgroundColor(Transparent)
		}
	}
}

func (c *editorCompletion) accept(index int) {
	if c == nil || index < 0 || index >= len(c.items) || c.editor == nil {
		return
	}
	item := c.items[index]
	insert := item.InsertText
	if insert == "" {
		insert = item.Label
	}
	c.editor.closeCompletion()
	c.editor.SetSelection(item.ReplaceStart, item.ReplaceEnd)
	c.editor.ReplaceSelection(insert)
}

func completionLabel(item CompletionItem, selected bool) string {
	prefix := "  "
	if selected {
		prefix = "› "
	}
	if item.Detail == "" {
		return prefix + item.Label
	}
	return prefix + item.Label + "    " + strings.TrimSpace(item.Detail)
}

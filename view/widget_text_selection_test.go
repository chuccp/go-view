package view

import (
	"testing"
)

func TestTextViewSelectionCopySelectAllAndKeyboard(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 360, 80)
	text := NewTextView(ctx, "生成内容可以复制")
	if !text.IsSelectable() {
		t.Fatal("TextView selection should be enabled by default")
	}
	root.SetContent(text)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	text.SetSelection(0, len([]rune("生成内容")))
	if got := text.SelectedText(); got != "生成内容" {
		t.Fatalf("SelectedText = %q", got)
	}
	if !text.Copy() || ctx.clipboard != "生成内容" {
		t.Fatalf("clipboard = %q", ctx.clipboard)
	}

	text.ClearSelection()
	text.HandleKeyDown(text.View, &Event{Key: KeyA, CtrlKey: true})
	if start, end := text.Selection(); start != 0 || end != len([]rune(text.GetText())) {
		t.Fatalf("select-all range = %d..%d", start, end)
	}
	text.HandleKeyDown(text.View, &Event{Key: KeyC, CtrlKey: true})
	if ctx.clipboard != text.GetText() {
		t.Fatalf("keyboard clipboard = %q", ctx.clipboard)
	}
}

func TestTextViewPointerSelectionAndWordDoubleClick(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 360, 80)
	text := NewTextView(ctx, "alpha beta gamma")
	root.SetContent(text)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	text.HandleMouseDown(text.View, &Event{
		Button: MouseLeft, OffsetX: 2, OffsetY: 10,
	})
	text.HandleMouseMove(text.View, &Event{
		Buttons: MouseLeft, OffsetX: 70, OffsetY: 10,
	})
	text.HandleMouseUp(text.View, &Event{Button: MouseLeft})
	if start, end := text.Selection(); start >= end {
		t.Fatalf("pointer selection = %d..%d", start, end)
	}

	text.HandleDblClick(text.View, &Event{
		Button: MouseLeft, OffsetX: 10, OffsetY: 10,
	})
	if got := text.SelectedText(); got != "alpha" {
		t.Fatalf("double-click selection = %q", got)
	}
}

func TestTextViewBlurClearsSelection(t *testing.T) {
	text := NewTextView(&testContext{}, "selected text")
	text.SetSelection(0, 4)
	text.HandleBlur(text.View, &Event{Type: EventBlur})
	if start, end := text.Selection(); start != end {
		t.Fatalf("selection remained after blur: %d..%d", start, end)
	}
}

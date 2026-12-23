package view

import "testing"

func TestMarkdownSelectionIsDefaultAndCopies(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 420, 260)
	markdown := NewMarkdownView(ctx).SetMarkdown(
		"### 总体摘要\n\n画面为片尾字幕。\n\n男子随后进入室内。",
	)
	if !markdown.IsSelectable() {
		t.Fatal("Markdown selection should be enabled by default")
	}
	root.SetContent(markdown)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	markdown.SelectAll()
	if markdown.SelectedText() == "" {
		t.Fatal("Markdown select-all produced no rendered text")
	}
	if !markdown.Copy() || ctx.clipboard != markdown.SelectedText() {
		t.Fatalf("Markdown clipboard = %q", ctx.clipboard)
	}

	markdown.ClearSelection()
	markdown.HandleMarkdownKeyDown(&Event{Key: KeyA, CtrlKey: true})
	markdown.HandleMarkdownKeyDown(&Event{Key: KeyC, CtrlKey: true})
	if ctx.clipboard != markdown.SelectedText() {
		t.Fatalf("Markdown keyboard clipboard = %q", ctx.clipboard)
	}
}

func TestMarkdownPointerSelectionTracksRenderedLines(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 420, 260)
	markdown := NewMarkdownView(ctx).SetMarkdown(
		"第一行可以拖选\n\n第二行也可以拖选",
	)
	root.SetContent(markdown)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	markdown.HandleMarkdownMouseDown(markdown.View, &Event{
		Button: MouseLeft, OffsetX: 2, OffsetY: 4,
	})
	markdown.HandleMarkdownMouseMove(markdown.View, &Event{
		Buttons: MouseLeft, OffsetX: 180, OffsetY: 4,
	})
	markdown.HandleMarkdownMouseUp()

	if selected := markdown.SelectedText(); selected == "" {
		t.Fatal("Markdown pointer drag selected no text")
	}
}

func TestMarkdownUsesTextCursorOverSelectableContent(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 420, 260)
	markdown := NewMarkdownView(ctx).SetMarkdown("可以拖拽选中的摘要正文")
	root.SetContent(markdown)
	root.Process()

	root.mouseMove(20, 12)
	if ctx.cursor != CursorText {
		t.Fatalf("Markdown cursor = %v, want text cursor", ctx.cursor)
	}
}

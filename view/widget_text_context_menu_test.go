package view

import (
	"strings"
	"testing"

	"github.com/chuccp/go-view/i18n"
)

type textMenuTestContext struct {
	*testContext
	items []ContextMenuItem
	x, y  float32
	shown bool
}

func (c *textMenuTestContext) NewContextMenu(items []ContextMenuItem) ContextMenuSession {
	return &textMenuTestSession{ctx: c, items: append([]ContextMenuItem(nil), items...)}
}

type textMenuTestSession struct {
	ctx   *textMenuTestContext
	items []ContextMenuItem
	open  bool
}

func (s *textMenuTestSession) Show(x, y float32, _ func(*ContextMenuResult)) bool {
	s.ctx.items = append([]ContextMenuItem(nil), s.items...)
	s.ctx.x, s.ctx.y = x, y
	s.ctx.shown = true
	s.open = true
	return true
}

func (s *textMenuTestSession) Close() bool {
	if !s.open {
		return false
	}
	s.open = false
	return true
}

func TestTextViewContextMenuCopiesSelectionAndAll(t *testing.T) {
	oldLocale := i18n.Locale()
	i18n.SetLocale("zh-CN")
	t.Cleanup(func() { i18n.SetLocale(oldLocale) })

	base := &testContext{}
	ctx := &textMenuTestContext{testContext: base}
	root, canvas := newTestRoot(ctx, 360, 120)
	text := NewTextView(ctx, "右键复制全部内容")
	root.SetContent(text)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	text.SetSelection(0, len([]rune("右键")))
	text.HandleContextMenu(text.View, &Event{ClientX: 20, ClientY: 30})
	if !ctx.shown || ctx.x != 20 || ctx.y != 30 {
		t.Fatalf("context menu request = shown=%v at %.1f,%.1f", ctx.shown, ctx.x, ctx.y)
	}
	if len(ctx.items) != 4 {
		t.Fatalf("context menu items = %d", len(ctx.items))
	}
	if !strings.Contains(ctx.items[0].Label, "复制") ||
		!strings.Contains(ctx.items[1].Label, "复制全部") {
		t.Fatalf("context menu labels = %q / %q", ctx.items[0].Label, ctx.items[1].Label)
	}
	ctx.items[0].Action()
	if base.clipboard != "右键" {
		t.Fatalf("copy selection clipboard = %q", base.clipboard)
	}
	ctx.items[1].Action()
	if base.clipboard != text.GetText() {
		t.Fatalf("copy all clipboard = %q", base.clipboard)
	}
}

func TestMarkdownContextMenuCopiesRenderedText(t *testing.T) {
	oldLocale := i18n.Locale()
	i18n.SetLocale("zh-CN")
	t.Cleanup(func() { i18n.SetLocale(oldLocale) })

	base := &testContext{}
	ctx := &textMenuTestContext{testContext: base}
	root, canvas := newTestRoot(ctx, 420, 220)
	markdown := NewMarkdownView(ctx).SetMarkdown("### 摘要\n\n右键复制全部内容")
	root.SetContent(markdown)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	markdown.HandleContextMenu(markdown.View, &Event{ClientX: 20, ClientY: 20})
	if !ctx.shown || len(ctx.items) != 4 {
		t.Fatal("Markdown context menu was not requested")
	}
	ctx.items[1].Action()
	if !strings.Contains(base.clipboard, "右键复制全部内容") ||
		strings.Contains(base.clipboard, "###") {
		t.Fatalf("Markdown clipboard = %q", base.clipboard)
	}
}

func TestContextMenuRowKeepsHoverOverChildText(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 360, 160)
	menu := BuildContextMenuView(ctx, []ContextMenuItem{
		{Label: "复制", Shortcut: "Ctrl+C"},
	}, nil)
	if menu.BaseView().borderWidth != 0 {
		t.Fatalf("context menu border width = %v, want no outline", menu.BaseView().borderWidth)
	}
	if menu.BaseView().radius <= 0 {
		t.Fatal("context menu surface is not rounded")
	}
	root.SetContent(menu)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	rows := root.content.FindViewsByTag[View]("TextContextMenuItem")
	if len(rows) != 1 {
		t.Fatalf("menu rows = %d", len(rows))
	}
	labels := rows[0].FindViewsByTag[TextView]("TextView")
	if len(labels) == 0 {
		t.Fatal("menu label was not built")
	}
	bounds := labels[0].BoundsInWindow()
	root.mouseMove(
		(bounds.Left+bounds.Right)/2,
		(bounds.Top+bounds.Bottom)/2,
	)
	if !rows[0].hovered {
		t.Fatal("moving over child text cleared the menu-row hover")
	}
}

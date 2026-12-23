package view

import "testing"

type cursorProbe struct {
	shape CursorShape
	x, y  float32
}

func (p *cursorProbe) CursorAt(_ *View, x, y float32) CursorShape {
	if p == nil {
		return CursorDefault
	}
	p.x, p.y = x, y
	return p.shape
}

func TestCursorFollowsHoveredView(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	container := NewFrameLayout(ctx)
	container.SetSize(200, 100)
	content := NewView(ctx).SetSize(100, 100).SetCursor(CursorText)
	container.AddView(content)
	root.SetContent(container)
	root.Process()

	root.mouseMove(50, 50)
	if ctx.cursor != CursorText {
		t.Fatalf("over view cursor = %v", ctx.cursor)
	}
	root.mouseMove(150, 50)
	if ctx.cursor != CursorDefault {
		t.Fatalf("outside view cursor = %v", ctx.cursor)
	}
	root.mouseMove(40, 40)
	if ctx.cursor != CursorText {
		t.Fatalf("re-enter cursor = %v", ctx.cursor)
	}
	root.mouseLeave()
	if ctx.cursor != CursorDefault {
		t.Fatalf("leave cursor = %v", ctx.cursor)
	}
}

func TestCursorProviderAndAncestor(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	outer := NewFrameLayout(ctx)
	outer.SetSize(200, 100)
	outer.SetCursor(CursorPointer)
	inner := NewCustomView(ctx, &cursorProbe{shape: CursorText})
	inner.SetSize(50, 50)
	outer.AddView(inner)
	root.SetContent(outer)
	root.Process()

	root.mouseMove(10, 10)
	if ctx.cursor != CursorText {
		t.Fatalf("provider cursor = %v", ctx.cursor)
	}
	root.mouseMove(150, 50)
	if ctx.cursor != CursorPointer {
		t.Fatalf("ancestor cursor = %v", ctx.cursor)
	}
}

func TestCursorProviderCoordinatesExcludePadding(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 120, 120)
	probe := &cursorProbe{shape: CursorText}
	content := NewCustomView(ctx, probe)
	content.SetSize(100, 100)
	content.SetPadding(10, 20, 0, 0)
	root.SetContent(content)
	root.Process()

	root.mouseMove(25, 45)
	if ctx.cursor != CursorText {
		t.Fatalf("cursor = %v", ctx.cursor)
	}
	if !near(probe.x, 15) || !near(probe.y, 25) {
		t.Fatalf("provider point = %v,%v", probe.x, probe.y)
	}
}

func TestCursorSetWhileHoveringRefreshes(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 100, 100)
	content := NewView(ctx).SetSize(100, 100)
	root.SetContent(content)
	root.Process()

	root.mouseMove(50, 50)
	if ctx.cursor != CursorDefault {
		t.Fatalf("initial cursor = %v", ctx.cursor)
	}
	content.SetCursor(CursorPointer)
	if ctx.cursor != CursorPointer {
		t.Fatalf("refreshed cursor = %v", ctx.cursor)
	}
	content.ClearCursor()
	if ctx.cursor != CursorDefault {
		t.Fatalf("cleared cursor = %v", ctx.cursor)
	}
}

func TestBuiltinCursorProviders(t *testing.T) {
	ctx := &testContext{}
	edit := NewEditText(ctx)
	if shape := edit.CursorAt(edit.View, 0, 0); shape != CursorText {
		t.Fatalf("edit cursor = %v", shape)
	}

	table := NewTableView(ctx)
	table.SetColumns([]TableColumn{{Title: "A", Width: 100, Resizable: true}})
	if shape := table.CursorAt(table.View, 100, 10); shape != CursorResizeEW {
		t.Fatalf("table boundary cursor = %v", shape)
	}
	if shape := table.CursorAt(table.View, 50, 10); shape != CursorDefault {
		t.Fatalf("table body cursor = %v", shape)
	}

	split := NewSplitView(ctx, SplitHorizontal)
	split.SetStart(NewView(ctx))
	split.SetEnd(NewView(ctx))
	root, _ := newTestRoot(ctx, 200, 100)
	root.SetContent(split)
	root.Process()
	root.mouseMove(100, 50)
	if ctx.cursor != CursorResizeEW {
		t.Fatalf("split cursor = %v", ctx.cursor)
	}
	root.mouseMove(50, 50)
	if ctx.cursor != CursorDefault {
		t.Fatalf("split pane cursor = %v", ctx.cursor)
	}
}

func TestCodeEditorReadOnlyCursor(t *testing.T) {
	ctx := &testContext{}
	editor := NewCodeEditor(ctx)
	if shape := editor.CursorAt(editor.View, 0, 0); shape != CursorText {
		t.Fatalf("editable editor cursor = %v", shape)
	}
	editor.SetReadOnly(true)
	if shape := editor.CursorAt(editor.View, 0, 0); shape != CursorDefault {
		t.Fatalf("read-only editor cursor = %v", shape)
	}
}

package view

import "testing"

func TestButtonDefaultsToSelectableTextAndPointerCursor(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 120)
	button := NewButton(ctx, "运行分析")
	root.SetContent(button)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	root.mouseMove(80, 30)
	if ctx.cursor != CursorPointer {
		t.Fatalf("button cursor = %v, want pointer", ctx.cursor)
	}
	if !button.IsSelectable() {
		t.Fatal("button label should be selectable by default")
	}

	button.HandleMouseDown(button.View, &Event{
		Button: MouseLeft, OffsetX: 10, OffsetY: 10,
	})
	button.HandleMouseMove(button.View, &Event{
		Buttons: MouseLeft, OffsetX: 100, OffsetY: 10,
	})
	button.HandleMouseUp(button.View, &Event{Button: MouseLeft})
	if selected := button.SelectedText(); selected == "" {
		t.Fatal("button label drag did not select text")
	}

	button.SetSelectable(false)
	button.ClearSelection()
	button.HandleMouseDown(button.View, &Event{
		Button: MouseLeft, OffsetX: 10, OffsetY: 10,
	})
	button.HandleMouseMove(button.View, &Event{
		Buttons: MouseLeft, OffsetX: 100, OffsetY: 10,
	})
	button.HandleMouseUp(button.View, &Event{Button: MouseLeft})
	if selected := button.SelectedText(); selected != "" {
		t.Fatalf("disabled button selection = %q", selected)
	}

	button.SetCursor(CursorText)
	root.refreshCursor()
	if ctx.cursor != CursorText {
		t.Fatalf("overridden button cursor = %v, want text cursor", ctx.cursor)
	}
}

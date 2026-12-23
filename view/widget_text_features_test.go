package view

import (
	"strings"
	"testing"
)

func TestEditTextSelectionAndPasswordMask(t *testing.T) {
	ctx := &testContext{}
	field := NewEditText(ctx, "secret")
	field.SetSelection(1, 4)
	if got := field.SelectedText(); got != "ecr" {
		t.Fatalf("SelectedText = %q", got)
	}
	field.SetPassword(true)
	field.SetSelection(0, len([]rune("secret")))
	if got := field.SelectedText(); got != "secret" {
		t.Fatalf("password SelectedText = %q", got)
	}

	root, canvas := newTestRoot(ctx, 200, 40)
	root.SetContent(field)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	found := false
	for _, call := range canvas.calls {
		if call.op == "text" && strings.Contains(call.text, "•") {
			found = true
			if strings.Contains(call.text, "secret") {
				t.Fatalf("password text leaked: %q", call.text)
			}
		}
	}
	if !found {
		t.Fatal("password field drew no masked text")
	}
}

func TestTextViewEllipsis(t *testing.T) {
	ctx := &testContext{}
	view := NewTextView(ctx, "abcdefghijklmnop").SetMaxWidth(50)
	root, canvas := newTestRoot(ctx, 200, 30)
	root.SetContent(view)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	for _, call := range canvas.calls {
		if call.op == "text" {
			if !strings.HasSuffix(call.text, "…") {
				t.Fatalf("expected ellipsized text, got %q", call.text)
			}
			if call.text == "abcdefghijklmnop" {
				t.Fatal("text was not truncated")
			}
			return
		}
	}
	t.Fatal("text was not drawn")
}

func TestCodeEditorSelection(t *testing.T) {
	ctx := &testContext{}
	editor := NewCodeEditor(ctx)
	editor.SetText("select * from users")
	editor.SetSelection(0, 6)
	if got := editor.SelectedText(); got != "select" {
		t.Fatalf("SelectedText = %q", got)
	}
	editor.ReplaceSelection("SELECT")
	if got := editor.GetText(); got != "SELECT * from users" {
		t.Fatalf("ReplaceSelection text = %q", got)
	}
	if start, end := editor.Selection(); start != 6 || end != 6 {
		t.Fatalf("caret after replace = %d/%d", start, end)
	}
}

func TestEventFilterPreemptsWidgetKeyHandling(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 160)
	editor := NewCodeEditor(ctx)
	editor.SetText("a")
	root.SetContent(editor)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if !editor.RequestFocus() {
		t.Fatal("editor did not take focus")
	}
	editor.SetSelection(1, 1)

	filtered := 0
	remove := editor.AddEventFilter(EventKeyDown, func(ev *Event) bool {
		if ev.Key == KeyTab {
			filtered++
			return true
		}
		return false
	})
	host.KeyDown(KeyTab, 0, false, false, false)
	if filtered != 1 {
		t.Fatalf("filter runs = %d", filtered)
	}
	if got := editor.GetText(); got != "a" {
		t.Fatalf("filtered Tab changed text to %q", got)
	}

	remove()
	host.KeyDown(KeyTab, 0, false, false, false)
	if got := editor.GetText(); got == "a" {
		t.Fatal("unfiltered Tab did not insert indentation")
	}
}

func TestCodeEditorWheelScrollKeepsViewport(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 80)
	editor := NewCodeEditor(ctx)
	lines := ""
	for i := 0; i < 50; i++ {
		lines += "line " + strings.Repeat("x", i) + "\n"
	}
	editor.SetText(lines)
	root.SetContent(editor)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	editor.SetSelection(0, 0)
	host.Paint(canvas)
	if !editor.RequestFocus() {
		t.Fatal("editor did not take focus")
	}

	host.MouseWheel(40, 40, 0, 3)
	if editor.scrollY <= 0 {
		t.Fatalf("wheel did not scroll: %v", editor.scrollY)
	}
	scrolled := editor.scrollY
	host.Paint(canvas)
	if !near(editor.scrollY, scrolled) {
		t.Fatalf("paint snapped back to the caret: %v -> %v", scrolled, editor.scrollY)
	}

	host.MouseWheel(40, 40, 1, 0)
	if editor.scrollX <= 0 {
		t.Fatalf("horizontal wheel did not scroll: %v", editor.scrollX)
	}
	scrolledX := editor.scrollX
	host.Paint(canvas)
	if !near(editor.scrollX, scrolledX) {
		t.Fatalf("paint snapped back horizontally: %v -> %v", scrolledX, editor.scrollX)
	}
}

func TestCaretRectInWindow(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 60)
	editor := NewEditText(ctx, "abc")
	root.SetContent(editor)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	editor.SetSelection(2, 2)
	host.Paint(canvas)
	rect, ok := editor.CaretRectInWindow()
	if !ok || rect.Left <= 0 || rect.Top < 0 {
		t.Fatalf("caret rect = %+v ok=%v", rect, ok)
	}
}

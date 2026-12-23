package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestEditTextMultilineEnterWrapAndVerticalNavigation(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 120, 100)
	edit := NewEditText(ctx, "abcdefghijklmnopqrst").
		SetMultiline(true).
		SetMinLines(3)
	root.SetContent(edit)
	root.Process()

	if !edit.Multiline() {
		t.Fatal("Multiline() = false")
	}
	if len(edit.lines) < 2 {
		t.Fatalf("wrapped lines = %d, want at least 2", len(edit.lines))
	}
	if edit.GetHeight() < edit.logicalLineHeight(edit.View)*3 {
		t.Fatalf("height = %v, want at least three lines", edit.GetHeight())
	}

	root.setFocus(edit.View, true)
	edit.SetSelection(len(edit.text), len(edit.text))
	edit.HandleKeyDown(edit.View, &Event{Key: KeyUp})
	if edit.CaretPosition() >= len(edit.text) {
		t.Fatalf("Up did not move to the previous visual line: caret=%d", edit.CaretPosition())
	}
	if lineIndexAt(edit.lines, edit.CaretPosition()) != 0 {
		t.Fatalf("caret row = %d, want 0", lineIndexAt(edit.lines, edit.CaretPosition()))
	}

	edit.SetSelection(len(edit.text), len(edit.text))
	edit.HandleKeyDown(edit.View, &Event{Key: KeyHome})
	lastLine := edit.lines[len(edit.lines)-1]
	if edit.CaretPosition() != lastLine.start {
		t.Fatalf("Home caret = %d, want line start %d", edit.CaretPosition(), lastLine.start)
	}

	submitted := false
	edit.OnSubmit(func(string) { submitted = true })
	edit.SetSelection(5, 5)
	edit.HandleKeyDown(edit.View, &Event{Key: KeyEnter})
	if !strings.Contains(edit.GetText(), "\n") {
		t.Fatalf("multiline Enter did not insert newline: %q", edit.GetText())
	}
	if submitted {
		t.Fatal("plain Enter submitted a multiline editor")
	}

	edit.HandleKeyDown(edit.View, &Event{Key: KeyEnter, CtrlKey: true})
	if !submitted {
		t.Fatal("Ctrl+Enter did not submit a multiline editor")
	}
}

func TestEditTextMultilineMousePasteAndSingleLineConversion(t *testing.T) {
	ctx := &testContext{clipboard: "first\nsecond", clipboardSet: true}
	root, _ := newTestRoot(ctx, 100, 80)
	edit := NewEditText(ctx, "abcdefghijklmnop").
		SetMultiline(true)
	root.SetContent(edit)
	root.Process()
	root.setFocus(edit.View, true)

	lineHeight := edit.logicalLineHeight(edit.View)
	edit.HandleMouseDown(edit.View, &Event{
		Button:  MouseLeft,
		OffsetX: 0,
		OffsetY: lineHeight * 1.5,
	})
	if lineIndexAt(edit.lines, edit.CaretPosition()) != 1 {
		t.Fatalf("mouse caret row = %d, want 1", lineIndexAt(edit.lines, edit.CaretPosition()))
	}

	edit.SetSelection(0, 0)
	if !edit.Paste() {
		t.Fatal("Paste returned false")
	}
	if !strings.Contains(edit.GetText(), "first\nsecond") {
		t.Fatalf("multiline Paste text = %q", edit.GetText())
	}

	edit.SetMultiline(false)
	if strings.Contains(edit.GetText(), "\n") {
		t.Fatalf("single-line conversion kept newline: %q", edit.GetText())
	}
}

func TestEditTextMultilineXML(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": {
			Data: []byte(`<LinearLayout layout_width="match_parent" layout_height="match_parent">
<EditText id="@+id/notes" layout_width="match_parent" layout_height="120" multiline="true" minLines="4" lineSpacing="2" />
</LinearLayout>`),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &testContext{res: resources}
	root, err := resources.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	edit, ok := FindWidget[EditText](root, ID("notes"))
	if !ok {
		t.Fatal("multiline EditText was not inflated")
	}
	if !edit.Multiline() || edit.minLines != 4 || edit.lineSpacing != 2 {
		t.Fatalf("multiline=%v minLines=%d spacing=%v",
			edit.Multiline(), edit.minLines, edit.lineSpacing)
	}
}

func TestEditTextUndoRedo(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 80)
	edit := NewEditText(ctx, "abc")
	root.SetContent(edit)
	root.Process()
	root.setFocus(edit.View, true)

	edit.HandleTextInput(edit.View, &Event{Rune: 'd'})
	edit.HandleTextInput(edit.View, &Event{Rune: 'e'})
	if edit.GetText() != "abcde" {
		t.Fatalf("text = %q", edit.GetText())
	}
	edit.HandleKeyDown(edit.View, &Event{Key: KeyZ, CtrlKey: true})
	if edit.GetText() != "abcd" {
		t.Fatalf("undo text = %q, want abcd", edit.GetText())
	}
	if !edit.CanUndo() || !edit.CanRedo() {
		t.Fatalf("undo=%v redo=%v after undo", edit.CanUndo(), edit.CanRedo())
	}
	edit.HandleKeyDown(edit.View, &Event{Key: KeyZ, CtrlKey: true, ShiftKey: true})
	if edit.GetText() != "abcde" {
		t.Fatalf("redo text = %q, want abcde", edit.GetText())
	}

	edit.SetSelection(0, len(edit.text))
	edit.HandleTextInput(edit.View, &Event{Text: "replacement"})
	if edit.GetText() != "replacement" {
		t.Fatalf("replace text = %q", edit.GetText())
	}
	if !edit.Undo() || edit.GetText() != "abcde" {
		t.Fatalf("undo replacement text = %q", edit.GetText())
	}
	if !edit.Redo() || edit.GetText() != "replacement" {
		t.Fatalf("redo replacement text = %q", edit.GetText())
	}
}

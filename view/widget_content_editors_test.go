package view

import (
	"strings"
	"testing"
)

func TestComboBoxOverlaySelection(t *testing.T) {
	ctx, host := newOverlayTestContext(360, 240)
	combo := NewComboBox(ctx, "Go", "Rust", "Swift")
	combo.SetID(1)
	host.SetContentView(combo)
	var selectedIndex = -1
	var selectedValue string
	combo.OnSelected(func(index int, value string) {
		selectedIndex, selectedValue = index, value
	})
	paintHost(host, 360, 240)
	if !combo.RequestFocus() {
		t.Fatal("combo box did not take focus")
	}
	combo.Open()
	if !combo.IsOpen() || !host.HasOverlay() {
		t.Fatal("combo box popup did not open")
	}
	var rust *View
	walkTree(host.root.overlay, func(v *View) {
		if item, ok := v.content.(*comboBoxItem); ok && item.label == "Rust" {
			rust = v
		}
	})
	if rust == nil || !rust.PerformClick() {
		t.Fatal("Rust suggestion was not clickable")
	}
	if combo.Value() != "Rust" || combo.SelectedIndex() != 1 || selectedIndex != 1 || selectedValue != "Rust" {
		t.Fatalf("combo value=%q selected=%d callback=%d/%q", combo.Value(), combo.SelectedIndex(), selectedIndex, selectedValue)
	}
	if combo.IsOpen() || host.HasOverlay() {
		t.Fatal("combo popup did not close after selection")
	}
}

func TestAutocompleteFiltersWhilePopupRemainsTypable(t *testing.T) {
	ctx, host := newOverlayTestContext(360, 240)
	auto := NewAutocomplete(ctx, "Go", "Python", "PyTorch", "Ruby")
	host.SetContentView(auto)
	paintHost(host, 360, 240)
	auto.RequestFocus()
	auto.HandleTextInput(auto.View, &Event{Text: "py"})
	if !auto.IsOpen() {
		t.Fatal("autocomplete popup did not open on input")
	}
	if len(auto.filtered) != 2 || auto.items[auto.filtered[0]] != "Python" || auto.items[auto.filtered[1]] != "PyTorch" {
		t.Fatalf("filtered suggestions = %v", auto.filtered)
	}
	auto.popup.HandleTextInput(auto.popup.View, &Event{Text: "th"})
	if auto.Value() != "pyth" || len(auto.filtered) != 1 || auto.items[auto.filtered[0]] != "Python" {
		t.Fatalf("popup text edit value=%q filtered=%v", auto.Value(), auto.filtered)
	}
	auto.popup.HandleKeyDown(auto.popup.View, &Event{Key: KeyEnter})
	if auto.Value() != "Python" || auto.IsOpen() {
		t.Fatalf("autocomplete choose value=%q open=%v", auto.Value(), auto.IsOpen())
	}
}

func TestRichTextFormattingEditingUndoAndState(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 420, 240)
	editor := NewRichTextEditor(ctx)
	editor.SetSpans([]RichTextSpan{
		{Text: "Hello", Style: RichTextStyle{Bold: true}},
		{Text: " world", Style: RichTextStyle{Italic: true, Underline: true}},
	})
	root.SetContent(editor)
	root.Process()
	editor.SetSelection(0, 5).ToggleItalic()
	spans := editor.Spans()
	if len(spans) != 2 || !spans[0].Style.Bold || !spans[0].Style.Italic {
		t.Fatalf("formatted spans = %+v", spans)
	}
	editor.SetSelection(len([]rune(editor.GetText())), len([]rune(editor.GetText())))
	editor.SetActiveStyle(RichTextStyle{Bold: true})
	editor.HandleTextInput(editor.View, &Event{Text: "!"})
	if editor.GetText() != "Hello world!" || len(spansForPrefix(editor, "Hello world!")) == 0 {
		t.Fatalf("edited rich text = %q", editor.GetText())
	}
	if !editor.Undo() || editor.GetText() != "Hello world" {
		t.Fatalf("rich undo text=%q", editor.GetText())
	}
	if !editor.Redo() || editor.GetText() != "Hello world!" {
		t.Fatalf("rich redo text=%q", editor.GetText())
	}
	editor.DrawContent(editor.View, canvas, Rect{Right: 420, Bottom: 220})

	state := newTestState()
	editor.SaveViewState(editor.View, state)
	restored := NewRichTextEditor(ctx)
	restored.RestoreViewState(restored.View, state)
	if restored.GetText() != editor.GetText() || len(restored.Spans()) != len(editor.Spans()) {
		t.Fatalf("restored rich text=%q spans=%+v", restored.GetText(), restored.Spans())
	}
}

func spansForPrefix(editor *RichTextEditor, prefix string) []RichTextSpan {
	var result []RichTextSpan
	remaining := []rune(prefix)
	for _, span := range editor.Spans() {
		if len(remaining) == 0 {
			break
		}
		count := min(len([]rune(span.Text)), len(remaining))
		remaining = remaining[count:]
		result = append(result, span)
	}
	return result
}

func TestMarkdownRenderingAndLinkActivation(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 360, 260)
	markdown := NewMarkdownView(ctx).SetMarkdown("# Release\n\nHello **world** and [docs](https://example.com).\n\n```go\nfmt.Println(\"ok\")\n```")
	var clickedURL string
	markdown.OnLinkClick(func(_, url string) { clickedURL = url })
	root.SetContent(markdown)
	root.Process()
	markdown.DrawContent(markdown.View, canvas, Rect{Right: 360, Bottom: 240})
	if len(markdown.blocks) < 3 || len(markdown.linkBoxes) == 0 {
		t.Fatalf("markdown blocks=%d links=%d", len(markdown.blocks), len(markdown.linkBoxes))
	}
	link := markdown.linkBoxes[0]
	markdown.HandleMouseDown(markdown.View, &Event{
		Button:  MouseLeft,
		OffsetX: (link.rect.Left + link.rect.Right) / 2,
		OffsetY: (link.rect.Top+link.rect.Bottom)/2 - markdown.scrollY,
	})
	if clickedURL != "https://example.com" {
		t.Fatalf("clicked URL = %q", clickedURL)
	}
	markdown.HandleKeyDown(markdown.View, &Event{Key: KeyPageDown})
	if markdown.ScrollOffset() < 0 {
		t.Fatal("markdown scroll became negative")
	}
}

func TestMarkdownWidthChangeRewraps(t *testing.T) {
	ctx := &testContext{}
	canvas := &fakeCanvas{}
	markdown := NewMarkdownView(ctx).SetMarkdown(
		strings.Repeat("window button layout render scroll update shadow cursor memory thread\n\n", 20),
	)
	markdown.layout(markdown.View, canvas, 600)
	wideLines := len(markdown.lines)
	markdown.layout(markdown.View, canvas, 300)
	narrowLines := len(markdown.lines)
	if narrowLines <= wideLines {
		t.Fatalf("width change did not reflow: wide=%d narrow=%d", wideLines, narrowLines)
	}
	for _, line := range markdown.lines {
		if len(line.runs) == 0 {
			continue
		}
		last := line.runs[len(line.runs)-1]
		if last.x+last.width > 300.01 {
			t.Fatalf("wrapped line exceeds width: %+v", last)
		}
	}
	builds := markdown.layoutBuilds
	markdown.layout(markdown.View, canvas, 600)
	if markdown.layoutBuilds != builds || len(markdown.lines) != wideLines {
		t.Fatalf("cached layout was rebuilt: builds=%d->%d lines=%d, want %d",
			builds, markdown.layoutBuilds, len(markdown.lines), wideLines)
	}
}

func TestMarkdownWrapsAtWordBoundaries(t *testing.T) {
	ctx := &testContext{}
	canvas := &fakeCanvas{}
	markdown := NewMarkdownView(ctx).SetMarkdown("alpha beta gamma delta")
	markdown.layout(markdown.View, canvas, 88)
	var lines []string
	for _, line := range markdown.lines {
		var text strings.Builder
		for _, run := range line.runs {
			text.WriteString(run.text)
		}
		lines = append(lines, strings.TrimSpace(text.String()))
	}
	want := []string{"alpha beta", "gamma", "delta"}
	if len(lines) != len(want) {
		t.Fatalf("wrapped lines = %#v, want %#v", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d = %q, want %q (all=%#v)", i, lines[i], want[i], lines)
		}
	}
	builds := markdown.layoutBuilds
	markdown.layout(markdown.View, canvas, 88.5)
	if markdown.layoutBuilds != builds {
		t.Fatal("same word-wrap interval rebuilt the layout")
	}
}

func TestMarkdownHonorsOuterScrollViewport(t *testing.T) {
	ctx := &testContext{}
	canvas := &fakeCanvas{}
	markdown := NewMarkdownView(ctx).SetMarkdown(
		strings.Repeat("window button layout render scroll update shadow cursor\n\n", 20),
	)
	markdown.layout(markdown.View, canvas, 360)
	bounds := Rect{Right: 360, Bottom: markdown.layoutHeight}
	markdown.setScrollViewport(0, 60)
	canvas.calls = nil
	markdown.DrawContent(markdown.View, canvas, bounds)
	topTexts := 0
	var top strings.Builder
	for _, call := range canvas.calls {
		if call.op == "text" {
			topTexts++
			top.WriteString(call.text)
		}
	}
	if topTexts == 0 || topTexts >= len(markdown.lines) {
		t.Fatalf("top viewport drew %d text runs for %d lines", topTexts, len(markdown.lines))
	}

	markdown.setScrollViewport(markdown.layoutHeight-60, 60)
	canvas.calls = nil
	markdown.DrawContent(markdown.View, canvas, bounds)
	var bottom strings.Builder
	for _, call := range canvas.calls {
		if call.op == "text" {
			bottom.WriteString(call.text)
		}
	}
	if bottom.Len() == 0 || bottom.String() == top.String() {
		t.Fatalf("bottom viewport did not cull to different content: top=%q bottom=%q", top.String(), bottom.String())
	}
}

func TestScrollViewDrawsScrollbarForMarkdownContent(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 400, 200)
	scroll := NewScrollView(ctx)
	scroll.Fill()
	markdown := NewMarkdownView(ctx).SetMarkdown(
		strings.Repeat("window button layout render scroll update shadow cursor\n\n", 20),
	)
	markdown.SetWidth(320)
	scroll.AddView(markdown, LayoutParams{Width: 320, Height: WrapContent})
	root.SetContent(scroll)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	host.MouseWheel(200, 80, 0, 1)
	if scroll.ScrollY() <= 0 {
		t.Fatal("markdown consumed wheel without scrolling its host ScrollView")
	}
	scroll.ScrollToTop()
	canvas.calls = nil
	root.Process()

	var wideThumb Rect
	var rounds int
	for _, call := range canvas.calls {
		if call.op == "round" {
			rounds++
			wideThumb = call.rect
		}
	}
	if rounds < 2 {
		t.Fatalf("outer scrollbar draw calls = %d, want track and thumb", rounds)
	}
	markdown.SetWidth(180)
	canvas.calls = nil
	root.Process()
	var narrowThumb Rect
	for _, call := range canvas.calls {
		if call.op == "round" {
			narrowThumb = call.rect
		}
	}
	if narrowThumb.Height() <= 0 || narrowThumb.Height() >= wideThumb.Height() {
		t.Fatalf("scrollbar thumb did not follow reflow: wide=%+v narrow=%+v", wideThumb, narrowThumb)
	}
}

func TestCodeEditorHighlightIndentAndState(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 480, 260)
	editor := NewCodeEditor(ctx).SetLanguage("go")
	editor.SetText("func main() {\n}")
	root.SetContent(editor)
	root.Process()
	caret := strings.Index(editor.GetText(), "{") + 1
	editor.SetSelection(caret, caret)
	editor.HandleKeyDown(editor.View, &Event{Key: KeyEnter})
	if editor.GetText() != "func main() {\n    \n}" {
		t.Fatalf("auto-indent text = %q", editor.GetText())
	}
	editor.SetSelection(len(editor.GetText()), len(editor.GetText()))
	editor.HandleKeyDown(editor.View, &Event{Key: KeyTab})
	if !strings.HasSuffix(editor.GetText(), "}   ") {
		t.Fatalf("tab text = %q", editor.GetText())
	}
	tokens := HighlightCode("func main() { return 42 }", "go")
	var rebuilt strings.Builder
	foundKeyword := false
	for _, token := range tokens {
		rebuilt.WriteString(token.Text)
		foundKeyword = foundKeyword || token.Kind == CodeTokenKeyword
	}
	if rebuilt.String() != "func main() { return 42 }" || !foundKeyword {
		t.Fatalf("highlight tokens = %+v", tokens)
	}
	editor.DrawContent(editor.View, canvas, Rect{Right: 480, Bottom: 240})
	state := newTestState()
	editor.SaveViewState(editor.View, state)
	restored := NewCodeEditor(ctx)
	restored.RestoreViewState(restored.View, state)
	if restored.GetText() != editor.GetText() || restored.Language() != "go" {
		t.Fatalf("restored code text=%q language=%q", restored.GetText(), restored.Language())
	}
}

func TestDiffViewerParsingDrawingAndScroll(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 480, 180)
	diff := "--- a/main.go\n+++ b/main.go\n@@ -1,2 +1,3 @@\n package main\n-old\n+new\n+added\n"
	viewer := NewDiffViewer(ctx).SetDiff(diff)
	root.SetContent(viewer)
	root.Process()
	lines := viewer.Lines()
	if len(lines) != 7 {
		t.Fatalf("diff lines = %d: %+v", len(lines), lines)
	}
	if lines[4].Kind != DiffRemoved || lines[4].OldLine != 2 ||
		lines[5].Kind != DiffAdded || lines[5].NewLine != 2 {
		t.Fatalf("parsed diff rows = %+v", lines)
	}
	viewer.HandleWheel(viewer.View, &Event{DeltaY: 2})
	if viewer.scrollY <= 0 {
		t.Fatal("diff did not scroll")
	}
	viewer.DrawContent(viewer.View, canvas, Rect{Right: 480, Bottom: 160})
}

func TestAdvancedContentControlsXMLInflate(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"layout/main.xml": `<LinearLayout orientation="vertical">
			<ComboBox id="@+id/combo" text="Go" items="Go|Rust" selection="1" filterOnInput="true" />
			<Autocomplete id="@+id/auto" items="Apple|Apricot" openOnInput="true" />
			<RichTextEditor id="@+id/rich" text="Styled" />
			<Markdown id="@+id/markdown" text="# Title" />
			<CodeEditor id="@+id/code" text="package main" language="go" tabSize="2" readOnly="true" />
			<DiffViewer id="@+id/diff" text="diff --git a/x b/x&#10;@@ -1 +1 @@&#10;-old&#10;+new" lineNumbers="true" />
		</LinearLayout>`,
	})
	view, err := res.Inflate(&testContext{}, "main")
	if err != nil {
		t.Fatal(err)
	}
	combo, ok := FindWidget[ComboBox](view, ID("combo"))
	if !ok || combo.Value() != "Rust" || combo.SelectedIndex() != 1 {
		t.Fatalf("combo = %#v, %v", combo, ok)
	}
	auto, ok := FindWidget[Autocomplete](view, ID("auto"))
	if !ok || !auto.autoOpen || len(auto.Items()) != 2 {
		t.Fatalf("autocomplete = %#v, %v", auto, ok)
	}
	rich, ok := FindWidget[RichTextEditor](view, ID("rich"))
	if !ok || rich.GetText() != "Styled" {
		t.Fatalf("rich = %#v, %v", rich, ok)
	}
	markdown, ok := FindWidget[MarkdownView](view, ID("markdown"))
	if !ok || markdown.Markdown() != "# Title" {
		t.Fatalf("markdown = %#v, %v", markdown, ok)
	}
	code, ok := FindWidget[CodeEditor](view, ID("code"))
	if !ok || code.Language() != "go" || code.tabSize != 2 || !code.ReadOnly() {
		t.Fatalf("code = %#v, %v", code, ok)
	}
	diff, ok := FindWidget[DiffViewer](view, ID("diff"))
	if !ok || len(diff.Lines()) != 4 {
		t.Fatalf("diff = %#v, %v", diff, ok)
	}
}

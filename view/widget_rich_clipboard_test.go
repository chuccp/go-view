package view

import (
	"reflect"
	"strings"
	"testing"
)

func TestRichTextEditorRichClipboardRoundTrip(t *testing.T) {
	ctx := &testContext{}
	source := NewRichTextEditor(ctx)
	source.SetSpans([]RichTextSpan{
		{Text: "Hello", Style: RichTextStyle{Bold: true, Color: RGB(255, 0, 0)}},
		{Text: " world\n", Style: RichTextStyle{Italic: true, Background: RGBA(0, 0, 255, 0.5)}},
	})
	source.SelectAll()
	if !source.Copy() {
		t.Fatal("Copy returned false")
	}
	if len(ctx.clipboardData.Items) != 3 {
		t.Fatalf("clipboard items = %+v", ctx.clipboardData.Items)
	}
	if mime := ctx.clipboardData.Items[0].MIME; mime != richTextClipboardMIME {
		t.Fatalf("first MIME = %q", mime)
	}
	htmlText := string(ctx.clipboardData.Items[1].Data)
	for _, want := range []string{"<b>", "<i>", "color:#ff0000", "background-color:rgba", "<br>"} {
		if !strings.Contains(htmlText, want) {
			t.Fatalf("HTML %q does not contain %q", htmlText, want)
		}
	}
	if text := string(ctx.clipboardData.Items[2].Data); text != "Hello world\n" {
		t.Fatalf("plain text = %q", text)
	}

	target := NewRichTextEditor(ctx)
	if !target.Paste() {
		t.Fatal("Paste returned false")
	}
	if got, want := target.Spans(), source.Spans(); !reflect.DeepEqual(got, want) {
		t.Fatalf("spans = %+v, want %+v", got, want)
	}
}

func TestRichTextEditorRichCut(t *testing.T) {
	ctx := &testContext{}
	source := NewRichTextEditor(ctx)
	source.SetSpans([]RichTextSpan{
		{Text: "first", Style: RichTextStyle{Bold: true}},
		{Text: " second", Style: RichTextStyle{}},
	})
	source.SetSelection(0, len([]rune("first")))
	if !source.Cut() {
		t.Fatal("Cut returned false")
	}
	if source.GetText() != " second" {
		t.Fatalf("text after cut = %q", source.GetText())
	}
	target := NewRichTextEditor(ctx)
	if !target.Paste() {
		t.Fatal("Paste returned false")
	}
	if target.GetText() != "first" {
		t.Fatalf("pasted text = %q", target.GetText())
	}
	if spans := target.Spans(); len(spans) != 1 || !spans[0].Style.Bold {
		t.Fatalf("pasted spans = %+v", spans)
	}
}

func TestRichTextEditorPlainTextPasteFallback(t *testing.T) {
	ctx := &testContext{}
	if err := ctx.WriteText("plain"); err != nil {
		t.Fatal(err)
	}
	editor := NewRichTextEditor(ctx)
	editor.SetActiveStyle(RichTextStyle{Italic: true})
	if !editor.Paste() {
		t.Fatal("Paste returned false")
	}
	if editor.GetText() != "plain" {
		t.Fatalf("text = %q", editor.GetText())
	}
	if spans := editor.Spans(); len(spans) != 1 || !spans[0].Style.Italic {
		t.Fatalf("spans = %+v", spans)
	}
}

func TestRichTextEditorHTMLClipboardRoundTrip(t *testing.T) {
	ctx := &testContext{}
	source := NewRichTextEditor(ctx)
	source.SetSpans([]RichTextSpan{
		{Text: "Hello", Style: RichTextStyle{Bold: true, Color: RGB(255, 0, 0)}},
		{Text: " world\n", Style: RichTextStyle{Italic: true, Background: RGBA(0, 0, 255, 0.5)}},
	})
	source.SelectAll()
	if !source.Copy() {
		t.Fatal("Copy returned false")
	}
	var htmlItem ClipboardItem
	for _, item := range ctx.clipboardData.Items {
		if item.MIME == htmlClipboardMIME {
			htmlItem = item
		}
	}
	if len(htmlItem.Data) == 0 {
		t.Fatal("HTML item is missing")
	}
	if err := ctx.Write(ClipboardData{Items: []ClipboardItem{htmlItem}}); err != nil {
		t.Fatal(err)
	}
	target := NewRichTextEditor(ctx)
	if !target.Paste() {
		t.Fatal("Paste from HTML returned false")
	}
	if got, want := target.Spans(), source.Spans(); !reflect.DeepEqual(got, want) {
		t.Fatalf("spans = %+v, want %+v", got, want)
	}
}

func TestRichTextEditorPasteExternalHTML(t *testing.T) {
	ctx := &testContext{}
	err := ctx.Write(ClipboardData{Items: []ClipboardItem{{
		MIME: htmlClipboardMIME,
		Data: []byte(`<p><b>Hello</b> <span style="color:#ff0000;font-style:italic">red</span><br>next</p>`),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	editor := NewRichTextEditor(ctx)
	if !editor.Paste() {
		t.Fatal("Paste returned false")
	}
	if text := editor.GetText(); !strings.Contains(text, "Hello red\nnext") {
		t.Fatalf("text = %q", text)
	}
	spans := editor.Spans()
	if len(spans) == 0 || !spans[0].Style.Bold || !strings.Contains(spans[0].Text, "Hello") {
		t.Fatalf("leading span = %+v", spans)
	}
	foundRed := false
	for _, span := range spans {
		if span.Style.Italic && span.Style.Color == (Color{R: 255, A: 255}) &&
			strings.Contains(span.Text, "red") {
			foundRed = true
		}
	}
	if !foundRed {
		t.Fatalf("red italic span not found: %+v", spans)
	}
}

func TestRichTextHTML(t *testing.T) {
	htmlText := richTextHTML([]RichTextSpan{{
		Text:  "<b>\n",
		Style: RichTextStyle{Underline: true, Strikethrough: true},
	}})
	for _, want := range []string{"&lt;b&gt;", "<br>", "<u>", "<s>", "</u>", "</s>"} {
		if !strings.Contains(htmlText, want) {
			t.Fatalf("HTML %q does not contain %q", htmlText, want)
		}
	}
}

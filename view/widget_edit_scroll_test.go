package view

import (
	"fmt"
	"strings"
	"testing"
)

// compactLineCanvas simulates a native font whose measured line box does not
// equal its nominal fontSize*1.4. Hit testing must follow the measured box.
type compactLineCanvas struct {
	*fakeCanvas
}

func (c *compactLineCanvas) MeasureText(s string, p Paint) Size {
	size := c.fakeCanvas.MeasureText(s, p)
	if p.TextSize > 0 {
		size.Height = p.TextSize * 1.1
	}
	return size
}

func longPromptEditorForScrollTest(t *testing.T, ctx Context, host *ViewHost, options ScrollbarOptions) *EditText {
	t.Helper()
	var b strings.Builder
	for i := 0; i < 45; i++ {
		fmt.Fprintf(&b, "line %02d abcdefghijklmnop\n", i)
	}
	editor := NewEditText(ctx, b.String())
	editor.SetMultiline(true)
	editor.SetTextSize(14)
	editor.SetLineSpacing(5)
	editor.SetPadding(8, 4, 8, 4)
	editor.SetScrollbar(options)
	editor.SetSelection(0, 0)
	host.SetContentView(editor)
	return editor
}

func TestEditTextMultilineScrollbarWheelAndAccurateCaret(t *testing.T) {
	ctx, host := newOverlayTestContext(320, 140)
	track := RGBA(201, 31, 41, 255)
	thumb := RGBA(31, 171, 81, 255)
	editor := longPromptEditorForScrollTest(t, ctx, host, ScrollbarOptions{
		Visible: true, Interactive: true, Width: 8, MinThumbSize: 24,
		TrackColor: track, ThumbColor: thumb,
	})
	canvas := &compactLineCanvas{fakeCanvas: &fakeCanvas{}}
	host.Paint(canvas)
	viewport := editor.View.contentSize().Height
	if editor.scrollHeight <= viewport {
		t.Fatalf("test editor should overflow viewport: content=%.1f viewport=%.1f", editor.scrollHeight, viewport)
	}
	trackCalls, thumbCalls := 0, 0
	for _, call := range canvas.calls {
		if call.op != "round" {
			continue
		}
		if call.paint.Color == track {
			trackCalls++
		}
		if call.paint.Color == thumb {
			thumbCalls++
		}
	}
	if trackCalls == 0 || thumbCalls == 0 {
		t.Fatalf("multiline editor scrollbar was not drawn: track calls=%d thumb calls=%d", trackCalls, thumbCalls)
	}

	host.MouseWheel(90, 70, 0, 1)
	wheelOffset := editor.ScrollOffset()
	if wheelOffset <= 0 {
		t.Fatal("wheel input did not scroll the multiline editor")
	}
	host.Paint(canvas)
	if got := editor.ScrollOffset(); got != wheelOffset {
		t.Fatalf("redraw snapped the wheel offset back to the caret: %v -> %v", wheelOffset, got)
	}
	row := int(wheelOffset/editor.scrollLine) + 2
	if row <= 0 || row >= len(editor.lines) {
		t.Fatalf("cannot choose visible row %d from %d lines", row, len(editor.lines))
	}
	lineHeight := editor.scrollLine
	clickYContent := float32(row)*lineHeight - wheelOffset + lineHeight/2
	if clickYContent <= 0 || clickYContent >= viewport {
		t.Fatalf("chosen click position outside viewport: %.1f of %.1f", clickYContent, viewport)
	}
	base := editor.View.BoundsInWindow()
	clickX := base.Left + editor.View.padding.Left + 2
	clickY := base.Top + editor.View.padding.Top + clickYContent
	host.MouseDown(clickX, clickY, MouseLeft)
	host.MouseUp(clickX, clickY, MouseLeft)
	if got, want := editor.CaretPosition(), editor.lines[row].start; got != want {
		t.Fatalf("click mapped to caret %d, want line %d start %d (lineHeight=%.2f scroll=%.2f)", got, row, want, lineHeight, wheelOffset)
	}

	runes := []rune(editor.GetText())
	editor.SetSelection(len(runes), len(runes))
	host.Paint(canvas)
	maxScroll := max(0, editor.scrollHeight-viewport)
	if editor.ScrollOffset() < maxScroll-0.5 {
		t.Fatalf("caret at end was not revealed: scroll=%.2f max=%.2f", editor.ScrollOffset(), maxScroll)
	}
	// The thumb is interactive: dragging it upward scrolls away from the
	// caret without moving or resetting it.
	cursorBefore := editor.CaretPosition()
	size := editor.View.contentSize()
	trackRect := editor.scrollbar.trackRect(Rect{Right: size.Width, Bottom: size.Height}, AxisVertical)
	thumbHeight := editor.scrollbar.thumbExtent(trackRect.Height(), size.Height, editor.scrollHeight)
	trackX := trackRect.Left + trackRect.Width()/2
	dragStartY := trackRect.Bottom - thumbHeight/2
	dragEndY := trackRect.Top + thumbHeight/2
	windowX := base.Left + editor.View.padding.Left + trackX
	windowY := base.Top + editor.View.padding.Top + dragStartY
	host.MouseDown(windowX, windowY, MouseLeft)
	host.MouseMove(windowX, base.Top+editor.View.padding.Top+dragEndY)
	host.MouseUp(windowX, base.Top+editor.View.padding.Top+dragEndY, MouseLeft)
	if got := editor.ScrollOffset(); got >= maxScroll-0.5 {
		t.Fatalf("dragging scrollbar thumb to top did not scroll: offset=%.2f max=%.2f", got, maxScroll)
	}
	if got := editor.CaretPosition(); got != cursorBefore {
		t.Fatalf("scrollbar drag moved the caret from %d to %d", cursorBefore, got)
	}
}

func TestEditTextMultilineDrawsGlyphsAtCaretMeasurementBoundaries(t *testing.T) {
	ctx, host := newOverlayTestContext(360, 120)
	text := "儿童适宜性：危险模仿，ABC"
	editor := NewEditText(ctx, text)
	editor.SetMultiline(true)
	editor.SetTextSize(14)
	editor.SetSelection(0, 0)
	host.SetContentView(editor)
	canvas := &fakeCanvas{}
	host.Paint(canvas)
	if len(editor.lines) != 1 {
		t.Fatalf("test text should occupy one line, got %d", len(editor.lines))
	}
	line := editor.lines[0]
	runeCount := len([]rune(text))
	if len(line.xs) != runeCount+1 {
		t.Fatalf("measured character positions = %d, want %d", len(line.xs), runeCount+1)
	}
	var glyphDraws []drawCall
	for _, call := range canvas.calls {
		if call.op == "text" {
			glyphDraws = append(glyphDraws, call)
		}
	}
	if len(glyphDraws) != runeCount {
		t.Fatalf("multiline text was not painted at measured glyph positions: got %d text draws for %d characters", len(glyphDraws), runeCount)
	}
	for index, call := range glyphDraws {
		if call.text != string([]rune(text)[index:index+1]) {
			t.Fatalf("glyph draw %d = %q, want rune %q", index, call.text, string([]rune(text)[index]))
		}
		if call.rect.Left != line.xs[index] {
			t.Fatalf("glyph %q drawn at x=%.2f, caret measurement boundary x=%.2f", call.text, call.rect.Left, line.xs[index])
		}
	}
	boundary := 6 // the character 危, immediately after the punctuation mark.
	editor.HandleMouseDown(editor.View, &Event{
		Type: EventMouseDown, Button: MouseLeft, OffsetX: line.xs[boundary], OffsetY: editor.scrollLine / 2,
	})
	editor.HandleMouseUp(editor.View, &Event{Type: EventMouseUp, Button: MouseLeft})
	if got := editor.CaretPosition(); got != boundary {
		t.Fatalf("click at measured boundary %d produced caret %d", boundary, got)
	}
	host.Paint(canvas)
	caret, ok := editor.CaretRectInWindow()
	if !ok {
		t.Fatal("caret rectangle was not cached after paint")
	}
	wantCaretX := editor.View.BoundsInWindow().Left + editor.View.padding.Left + line.xs[boundary]
	if diff := caret.Left - wantCaretX; diff < -0.5 || diff > 0.5 {
		t.Fatalf("caret drawn at x=%.2f but hit-test boundary is x=%.2f", caret.Left, wantCaretX)
	}
}

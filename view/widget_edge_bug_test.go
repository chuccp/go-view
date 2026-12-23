package view

import "testing"

func TestWidgetsHandleDegenerateInputs(t *testing.T) {
	ctx := &testContext{}
	canvas := &fakeCanvas{}
	zero := Rect{}

	chart := NewChart(ctx).
		SetMax(-10).
		SetType(ChartLine).
		SetSeries(ChartSeries{Name: "empty"})
	chart.DrawContent(chart.View, canvas, zero)

	avatar := NewAvatar(ctx, "  ")
	avatar.SetSize(0)
	avatar.DrawContent(avatar.View, canvas, zero)

	progress := NewProgressBar(ctx)
	progress.SetMax(0)
	progress.SetValue(-10)
	progress.DrawContent(progress.View, canvas, Rect{Right: 120, Bottom: 8})
	if got := progress.Value(); got != 0 {
		t.Fatalf("negative progress = %v, want 0", got)
	}
	progress.SetValue(1_000)
	if got := progress.Value(); got != 100 {
		t.Fatalf("oversized progress = %v, want 100", got)
	}

	scroll := NewScrollView(ctx)
	scroll.ScrollTo(100).ScrollBy(-50).ScrollToBottom()
	if got := scroll.ScrollY(); got != 0 {
		t.Fatalf("empty scroll offset = %v, want 0", got)
	}
}

func TestRichTextStyleRangesAreClamped(t *testing.T) {
	editor := NewRichTextEditor(&testContext{})
	editor.SetText("hello")
	editor.ApplyStyle(-100, 100, RichTextStyle{Bold: true})
	spans := editor.Spans()
	if len(spans) != 1 || spans[0].Text != "hello" || !spans[0].Style.Bold {
		t.Fatalf("clamped styles = %+v", spans)
	}
	editor.ApplyStyle(100, -100, RichTextStyle{Italic: true})
	spans = editor.Spans()
	if len(spans) != 1 || spans[0].Text != "hello" || !spans[0].Style.Italic {
		t.Fatalf("reversed range styles = %+v", spans)
	}
}

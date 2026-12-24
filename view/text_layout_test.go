package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

func drawnTextCalls(canvas *fakeCanvas) []drawCall {
	var out []drawCall
	for _, call := range canvas.calls {
		if call.op == "text" {
			out = append(out, call)
		}
	}
	return out
}

func TestTextViewWordWrappingAndLineHeight(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 120, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "one two three")
	text.SetTextSize(10)
	text.SetWidth(50)
	text.SetWrapMode(TextWrapWords)
	text.SetLineHeightMultiplier(2)
	root.AddView(text)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	calls := drawnTextCalls(canvas)
	if len(calls) != 2 || calls[0].text != "one two" || calls[1].text != "three" {
		t.Fatalf("wrapped text calls = %#v", calls)
	}
	if text.GetHeight() != 2*10*1.4*2 {
		t.Fatalf("wrapped height = %v, want %v", text.GetHeight(), 2*10*1.4*2)
	}
}

func TestTextViewMaxLinesEllipsisAndWhitespace(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 120, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "one   two\nthree")
	text.SetTextSize(10)
	text.SetWidth(50)
	text.SetWrapMode(TextWrapWords)
	text.SetWhitespaceMode(TextWhitespaceNormal)
	text.SetMaxLines(1)
	text.SetTextOverflow(TextOverflowEllipsis)
	root.AddView(text)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	calls := drawnTextCalls(canvas)
	if len(calls) != 1 || !strings.HasSuffix(calls[0].text, "…") {
		t.Fatalf("max-line text calls = %#v", calls)
	}
	if strings.Contains(calls[0].text, "\n") {
		t.Fatalf("whitespace normalization leaked a newline: %q", calls[0].text)
	}
	if got := text.GetText(); got != "one   two\nthree" {
		t.Fatalf("display style changed source text to %q", got)
	}
}

func TestTextViewTransformDecorationsItalicAndShadow(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 160, 50, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "hello")
	text.SetTextSize(12)
	text.SetTextTransform(TextTransformUppercase)
	text.SetFontFamily("Inter")
	text.SetFontWeight(600)
	text.SetItalic(true)
	text.SetUnderline(true)
	text.SetStrikeThrough(true)
	text.SetTextShadows(TextShadow{
		OffsetX: 2, OffsetY: 3, Color: RGB(255, 0, 0),
	})
	root.AddView(text)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	texts := drawnTextCalls(canvas)
	if len(texts) != 2 || texts[0].text != "HELLO" || texts[1].text != "HELLO" {
		t.Fatalf("transformed/shadow text calls = %#v", texts)
	}
	if !texts[1].paint.Italic || texts[1].paint.FontFamily != "Inter" ||
		texts[1].paint.FontWeight != 600 || texts[0].paint.Color != RGB(255, 0, 0) {
		t.Fatalf("text paints = shadow:%+v main:%+v", texts[0].paint, texts[1].paint)
	}
	decorationCount := 0
	for _, call := range canvas.calls {
		if call.op == "rect" && call.paint.Color == texts[1].paint.Color {
			decorationCount++
		}
	}
	if decorationCount < 2 {
		t.Fatalf("decoration rectangles = %d, want underline and strike-through", decorationCount)
	}
	if got := text.GetText(); got != "hello" {
		t.Fatalf("display transform changed source text to %q", got)
	}
}

func TestTextViewVerticalAlignment(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 120, nil)
	root := NewFrameLayout(ctx)
	top := NewTextView(ctx, "text")
	top.SetSize(60, 80)
	top.SetTextSize(10)
	top.SetVerticalAlignment(TextVerticalTop)
	bottom := NewTextView(ctx, "text")
	bottom.SetSize(60, 80)
	bottom.SetTextSize(10)
	bottom.SetVerticalAlignment(TextVerticalBottom)
	root.AddView(top)
	root.AddView(bottom)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	var topY, bottomY float32
	for _, call := range drawnTextCalls(canvas) {
		if topY == 0 {
			topY = call.rect.Top
		} else {
			bottomY = call.rect.Top
		}
	}
	if bottomY <= topY {
		t.Fatalf("baseline positions top=%v bottom=%v", topY, bottomY)
	}
}

type paragraphCountCanvas struct {
	fakeCanvas
	counts map[string]int
}

func (c *paragraphCountCanvas) MeasureText(s string, p Paint) Size {
	if c.counts == nil {
		c.counts = make(map[string]int)
	}
	c.counts[s]++
	return c.fakeCanvas.MeasureText(s, p)
}

func TestPlainTextReusesUnchangedParagraphLayouts(t *testing.T) {
	ctx := &testContext{}
	text := NewTextView(ctx, "first\nsecond")
	text.SetTextSize(14)
	canvas := &paragraphCountCanvas{}

	first := text.layoutText(text.View, canvas, text.layoutConfig(), 0)
	if len(first.lines) != 2 {
		t.Fatalf("first layout lines = %d, want 2", len(first.lines))
	}
	if stats := text.TextLayoutCacheStats(); stats.Paragraphs != 2 || stats.Reused != 0 {
		t.Fatalf("first cache stats = %+v", stats)
	}
	if canvas.counts["first"] == 0 || canvas.counts["second"] == 0 {
		t.Fatalf("initial measurements = %v", canvas.counts)
	}

	canvas.counts = make(map[string]int)
	text.SetText("changed\nsecond")
	second := text.layoutText(text.View, canvas, text.layoutConfig(), 0)
	if len(second.lines) != 2 || second.lines[1].text != "second" {
		t.Fatalf("updated layout = %+v", second)
	}
	if stats := text.TextLayoutCacheStats(); stats.Paragraphs != 2 || stats.Reused != 1 {
		t.Fatalf("partial cache stats = %+v", stats)
	}
	if canvas.counts["second"] != 0 || canvas.counts["changed"] == 0 {
		t.Fatalf("measurements after one-paragraph edit = %v", canvas.counts)
	}

	canvas.counts = make(map[string]int)
	text.layoutText(text.View, canvas, text.layoutConfig(), 0)
	if stats := text.TextLayoutCacheStats(); stats.Paragraphs != 2 || stats.Reused != 2 {
		t.Fatalf("full cache stats = %+v", stats)
	}
	if len(canvas.counts) != 0 {
		t.Fatalf("unchanged layout measured text again: %v", canvas.counts)
	}
}

func TestWholeWordWrappingKeepsOversizedWordsIntact(t *testing.T) {
	ctx := &testContext{}
	text := NewTextView(ctx, "abcdef gh")
	text.SetTextSize(10)
	text.SetWrapMode(TextWrapWholeWords)
	canvas := &fakeCanvas{}
	layout := text.layoutText(text.View, canvas, text.layoutConfig(), 30)
	if len(layout.lines) != 2 ||
		layout.lines[0].text != "abcdef" ||
		layout.lines[1].text != "gh" {
		t.Fatalf("whole-word lines = %#v", layout.lines)
	}
	if layout.lines[0].width <= 30 {
		t.Fatalf("oversized whole word width = %v, want over limit", layout.lines[0].width)
	}
	if mode, err := parseTextWrapMode("keep-words"); err != nil || mode != TextWrapWholeWords {
		t.Fatalf("parseTextWrapMode(keep-words) = %v, %v", mode, err)
	}
}

func TestTextViewLetterSpacingParticipatesInMeasurement(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 160, 50, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "ABCD")
	text.SetTextSize(10)
	text.SetLetterSpacing(5)
	root.AddView(text)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	if text.GetWidth() != 4*10*0.6+3*5 {
		t.Fatalf("letter-spaced width = %v, want %v", text.GetWidth(), 4*10*0.6+3*5)
	}
	calls := drawnTextCalls(canvas)
	if len(calls) != 1 || calls[0].paint.LetterSpacing != 5 {
		t.Fatalf("letter-spaced paint = %#v", calls)
	}
}

func TestXMLParsesTextLayoutProperties(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<TextView id="@+id/label" layout_width="120dp" text="  hello   world  " ` +
				`fontWeight="600" fontFamily="Inter, Noto Sans, sans-serif" letterSpacing="1dp" italic="true" underline="true" strikeThrough="true" ` +
				`lineHeightMultiplier="1.5" textWrap="words" whitespaceMode="normal" ` +
				`textOverflow="ellipsis" maxLines="2" textTransform="uppercase" ` +
				`textVerticalAlign="bottom" textShadow="2dp 3dp 0dp #ff0000" />`,
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	text, ok := root.FindViewById[TextView]("label")
	if !ok {
		t.Fatal("label was not inflated")
	}
	if !text.resolvedItalic() || !text.resolvedUnderline() || !text.resolvedStrikeThrough() ||
		text.resolvedFontWeight() != 600 ||
		text.resolvedFontFamily() != "Inter" ||
		text.resolvedLetterSpacing() != 1 ||
		text.resolvedLineHeightMultiplier() != 1.5 ||
		text.wrapMode != TextWrapWords ||
		text.whitespaceMode != TextWhitespaceNormal ||
		text.overflowMode != TextOverflowEllipsis ||
		text.maxLines != 2 ||
		text.textTransform != TextTransformUppercase ||
		text.verticalAlign != TextVerticalBottom ||
		len(text.shadows) != 1 ||
		text.shadows[0].Color != RGB(255, 0, 0) {
		t.Fatalf("inflated text style is incomplete: %+v", text)
	}
	families := text.resolvedFontFamilyList()
	if len(families) != 3 || families[0] != "Inter" || families[1] != "Noto Sans" ||
		families[2] != "sans-serif" {
		t.Fatalf("inflated font fallback order = %v", families)
	}
}

func TestFontFamilyFallbackOrderIsRetainedAndInherited(t *testing.T) {
	ctx := &testContext{}
	root := NewFrameLayout(ctx)
	root.SetFontFamilies("Inter", "Noto Sans", "Segoe UI")
	text := NewTextView(ctx, "fallback")
	root.AddView(text)

	paint := text.paint(text.View)
	if paint.FontFamilyCount() != 3 ||
		paint.FontFamilyAt(0) != "Inter" ||
		paint.FontFamilyAt(1) != "Noto Sans" ||
		paint.FontFamilyAt(2) != "Segoe UI" {
		t.Fatalf("inherited font chain = %d %q %q %q",
			paint.FontFamilyCount(), paint.FontFamilyAt(0),
			paint.FontFamilyAt(1), paint.FontFamilyAt(2))
	}

	run := newRichRune('x', 0, &TextStyle{
		FontFamily:    "Source Serif",
		FontFallbacks: []string{"Georgia", "Noto Serif"},
	}, text.View, paint)
	if run.paint.FontFamilyCount() != 3 ||
		run.paint.FontFamilyAt(0) != "Source Serif" ||
		run.paint.FontFamilyAt(1) != "Georgia" ||
		run.paint.FontFamilyAt(2) != "Noto Serif" {
		t.Fatalf("rich fallback chain = %d %q %q %q",
			run.paint.FontFamilyCount(), run.paint.FontFamilyAt(0),
			run.paint.FontFamilyAt(1), run.paint.FontFamilyAt(2))
	}
}

func TestThemeFontFamilyAppliesWithoutExplicitLocalFont(t *testing.T) {
	theme := LightTheme()
	theme.FontFamily = "Microsoft YaHei, Segoe UI"
	ctx := &testContext{theme: theme}
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "微软雅黑")
	root.AddView(text)

	paint := text.paint(text.View)
	if paint.FontFamilyCount() != 2 ||
		paint.FontFamilyAt(0) != "Microsoft YaHei" ||
		paint.FontFamilyAt(1) != "Segoe UI" {
		t.Fatalf("theme font chain = %d %q %q",
			paint.FontFamilyCount(), paint.FontFamilyAt(0), paint.FontFamilyAt(1))
	}

	text.SetFontFamily("Inter")
	if got := text.resolvedFontFamily(); got != "Inter" {
		t.Fatalf("explicit local font did not override theme default: %q", got)
	}
	if got := text.resolvedFontFamilyList(); len(got) != 1 || got[0] != "Inter" {
		t.Fatalf("explicit local font chain = %#v", got)
	}
}

func TestTextLayoutMetricsReportFontResolutionSupport(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 40, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "text")
	text.SetFontFamily("Inter")
	root.AddView(text)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	metrics := text.TextLayoutMetrics()
	if len(metrics) != 1 || len(metrics[0].FontRuns) != 1 {
		t.Fatalf("font diagnostics = %#v", metrics)
	}
	run := metrics[0].FontRuns[0]
	if run.Text != "text" || run.Family != "Inter" || run.Resolved {
		t.Fatalf("fallback font diagnostics = %+v", run)
	}
}

func TestTextViewStyledSpansParticipateInLayoutAndPaint(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 240, 80, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx)
	text.SetTextSize(10)
	text.SetSpans([]TextSpan{
		{Text: "plain "},
		{
			Text: "large",
			Style: &TextStyle{
				FontSize:       20,
				FontWeight:     700,
				Italic:         true,
				Underline:      true,
				Strikethrough:  true,
				Color:          RGB(220, 20, 20),
				Background:     RGBA(10, 20, 30, 0.25),
				BaselineOffset: 3,
			},
		},
		{Text: " text"},
	})
	root.AddView(text)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	if got := text.GetText(); got != "plain large text" {
		t.Fatalf("GetText = %q", got)
	}
	spans := text.Spans()
	if len(spans) != 3 || spans[1].Style == nil || spans[1].Style.FontSize != 20 {
		t.Fatalf("Spans = %#v", spans)
	}
	spans[1].Style.FontSize = 99
	if text.Spans()[1].Style.FontSize != 20 {
		t.Fatal("Spans exposed mutable internal style pointer")
	}

	var styledCall *drawCall
	backgroundFound := false
	for index := range canvas.calls {
		call := &canvas.calls[index]
		if call.op == "text" && call.text == "large" {
			styledCall = call
		}
		if call.op == "rect" && call.paint.Color == RGBA(10, 20, 30, 0.25) {
			backgroundFound = true
		}
	}
	if styledCall == nil {
		t.Fatalf("styled span was not drawn: %#v", canvas.calls)
	}
	if styledCall.paint.TextSize != 20 || styledCall.paint.FontWeight != 700 ||
		!styledCall.paint.Bold || !styledCall.paint.Italic ||
		styledCall.paint.Color != RGB(220, 20, 20) {
		t.Fatalf("styled span paint = %+v", styledCall.paint)
	}
	if !backgroundFound {
		t.Fatal("styled span background was not drawn")
	}
}

func TestStyledSpansReportSharedBaselineAndPerGlyphBounds(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 160, 60, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx)
	text.SetSpans([]TextSpan{
		{Text: "a", Style: &TextStyle{FontSize: 10}},
		{
			Text: "B",
			Style: &TextStyle{
				FontSize:       20,
				BaselineOffset: 3,
			},
		},
	})
	root.AddView(text)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	metrics := text.TextLayoutMetrics()
	if len(metrics) != 1 || len(metrics[0].Glyphs) != 2 {
		t.Fatalf("styled glyph metrics = %#v", metrics)
	}
	line := metrics[0]
	if line.Ascent <= 0 || line.Descent <= 0 ||
		line.Ascent+line.Descent > line.Bounds.Height() {
		t.Fatalf("styled line box ascent=%v descent=%v bounds=%v",
			line.Ascent, line.Descent, line.Bounds)
	}
	first, second := line.Glyphs[0], line.Glyphs[1]
	if first.SourceRune != 0 || second.SourceRune != 1 ||
		!near(first.Bounds.Right, second.Bounds.Left) ||
		first.Bounds.Width() <= 0 || second.Bounds.Width() <= 0 {
		t.Fatalf("styled glyph bounds = %+v %+v", first, second)
	}
}

type asymmetricTextMetricsCanvas struct {
	fakeCanvas
}

func (c *asymmetricTextMetricsCanvas) MeasureTextMetrics(
	text string,
	paint Paint,
) TextMeasurement {
	size := c.fakeCanvas.MeasureText(text, paint)
	return TextMeasurement{
		Width: size.Width, Height: size.Height,
		Ascent:  size.Height * 0.7,
		Descent: size.Height * 0.3,
	}
}

func TestTextViewMetricsUseCanvasAscentAndDescent(t *testing.T) {
	ctx := &testContext{}
	text := NewTextView(ctx, "abc")
	text.SetTextSize(10)
	canvas := &asymmetricTextMetricsCanvas{}
	config := text.layoutConfig()
	layout := text.layoutText(text.View, canvas, config, 0)
	text.drawTextLayout(
		text.View,
		canvas,
		Rect{Right: 120, Bottom: 40},
		layout,
		config,
	)

	metrics := text.TextLayoutMetrics()
	if len(metrics) != 1 ||
		!near(metrics[0].Ascent, 14*0.7) ||
		!near(metrics[0].Descent, 14*0.3) ||
		!near(metrics[0].Baseline-metrics[0].Bounds.Top, metrics[0].Ascent) {
		t.Fatalf("canvas text metrics = %#v", metrics)
	}
}

func TestTextViewStyledSpansWrapWithoutChangingSource(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 160, 100, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx)
	text.SetWidth(60)
	text.SetTextSize(10)
	text.SetWrapMode(TextWrapWords)
	text.SetSpans([]TextSpan{
		{Text: "one "},
		{Text: "two", Style: &TextStyle{FontSize: 20, Color: RGB(255, 0, 0)}},
		{Text: " three"},
	})
	root.AddView(text)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	calls := drawnTextCalls(canvas)
	if len(calls) < 2 {
		t.Fatalf("styled text did not wrap: %#v", calls)
	}
	if got := text.GetText(); got != "one two three" {
		t.Fatalf("wrapping changed source text to %q", got)
	}
}

func TestTextViewMultiLineSelectionMapsWrappedTextToSource(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 120, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "one two three")
	text.SetTextSize(10)
	text.SetWidth(50)
	text.SetWrapMode(TextWrapWords)
	root.AddView(text)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	metrics := text.TextLayoutMetrics()
	if len(metrics) != 2 || metrics[0].Text != "one two" ||
		metrics[1].Text != "three" || len(metrics[1].GlyphOffsets) != 6 ||
		metrics[1].SourceRunes[0] != 8 || metrics[1].Baseline <= metrics[0].Baseline {
		t.Fatalf("text layout metrics = %#v", metrics)
	}

	text.HandleMouseDown(text.View, &Event{
		Type: EventMouseDown, Button: MouseLeft, OffsetX: 1, OffsetY: 1,
	})
	text.HandleMouseMove(text.View, &Event{
		Type: EventMouseMove, OffsetX: 1, OffsetY: 15,
	})
	if got := text.SelectedText(); got != "one two " {
		t.Fatalf("multi-line SelectedText = %q, want %q", got, "one two ")
	}
}

func TestTextViewStyledSpanSelectionUsesSourceRuneOffsets(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 240, 80, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx)
	text.SetTextSize(10)
	text.SetSpans([]TextSpan{
		{Text: "plain "},
		{Text: "large", Style: &TextStyle{FontSize: 20}},
		{Text: " text"},
	})
	root.AddView(text)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	start := text.indexAt(text.View, 36, 1)
	end := text.indexAt(text.View, 36+60, 1)
	if start != 6 || end != 11 {
		t.Fatalf("styled span indices = %d/%d, want 6/11", start, end)
	}
	text.selectionStart, text.selectionEnd = start, end
	if got := text.SelectedText(); got != "large" {
		t.Fatalf("styled span SelectedText = %q", got)
	}
}

func TestRichTextReusesUnchangedParagraphLayouts(t *testing.T) {
	ctx := &testContext{}
	text := NewTextView(ctx)
	text.SetTextSize(14)
	text.SetSpans([]TextSpan{
		{Text: "first", Style: &TextStyle{Color: RGB(200, 10, 10)}},
		{Text: "\nsecond", Style: &TextStyle{FontWeight: 700}},
	})
	canvas := &paragraphCountCanvas{}

	first := text.layoutRichText(text.View, canvas, text.layoutConfig(), 0)
	if len(first.lines) != 2 {
		t.Fatalf("first rich layout lines = %d, want 2", len(first.lines))
	}
	if stats := text.TextLayoutCacheStats(); stats.Paragraphs != 2 || stats.Reused != 0 {
		t.Fatalf("first rich cache stats = %+v", stats)
	}
	canvas.counts = make(map[string]int)

	text.SetSpans([]TextSpan{
		{Text: "changed", Style: &TextStyle{Color: RGB(200, 10, 10)}},
		{Text: "\nsecond", Style: &TextStyle{FontWeight: 700}},
	})
	second := text.layoutRichText(text.View, canvas, text.layoutConfig(), 0)
	if len(second.lines) != 2 || second.lines[1].text != "second" {
		t.Fatalf("changed rich layout = %+v", second.lines)
	}
	if stats := text.TextLayoutCacheStats(); stats.Paragraphs != 2 || stats.Reused != 1 {
		t.Fatalf("partial rich cache stats = %+v", stats)
	}
	if canvas.counts["second"] != 0 || canvas.counts["changed"] == 0 {
		t.Fatalf("rich measurements after one-paragraph edit = %v", canvas.counts)
	}
}

func TestVisualTextClustersResolveRightToLeftRuns(t *testing.T) {
	clusters := VisualTextClusters("abc אבג")
	var rightToLeft []string
	for _, cluster := range clusters {
		if cluster.RightToLeft {
			rightToLeft = append(rightToLeft, cluster.Text)
		}
	}
	if got := strings.Join(rightToLeft, ""); got != "גבא" {
		t.Fatalf("right-to-left clusters = %q, want גבא", got)
	}
}

func TestTextViewRightToLeftSelectionUsesVisualPositions(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 40, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx, "אבג")
	text.SetTextSize(10)
	root.AddView(text)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	metrics := text.TextLayoutMetrics()
	if len(metrics) != 1 || len(metrics[0].SourceRunes) != 3 ||
		metrics[0].SourceRunes[0] != 2 ||
		metrics[0].SourceRunes[1] != 1 ||
		metrics[0].SourceRunes[2] != 0 {
		t.Fatalf("right-to-left metrics = %#v", metrics)
	}
	if len(metrics[0].Glyphs) != 3 ||
		metrics[0].Glyphs[0].SourceRune != 2 ||
		metrics[0].Glyphs[1].SourceRune != 1 ||
		metrics[0].Glyphs[2].SourceRune != 0 ||
		!metrics[0].Glyphs[0].RightToLeft ||
		metrics[0].Glyphs[0].Bounds.Left >= metrics[0].Glyphs[1].Bounds.Left {
		t.Fatalf("right-to-left glyph geometry = %#v", metrics[0].Glyphs)
	}
	start := text.indexAt(text.View, 1, 1)
	end := text.indexAt(text.View, 17, 1)
	if start != 3 || end != 0 {
		t.Fatalf("right-to-left selection indices = %d/%d, want 3/0", start, end)
	}
	text.selectionStart, text.selectionEnd = start, end
	if got := text.SelectedText(); got != "אבג" {
		t.Fatalf("right-to-left SelectedText = %q", got)
	}
}

func TestStyledSpansFollowVisualRightToLeftOrder(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 120, 40, nil)
	root := NewFrameLayout(ctx)
	text := NewTextView(ctx)
	text.SetTextSize(10)
	text.SetSpans([]TextSpan{
		{Text: "א", Style: &TextStyle{Color: RGB(255, 0, 0)}},
		{Text: "ב", Style: &TextStyle{Color: RGB(0, 255, 0)}},
		{Text: "ג", Style: &TextStyle{Color: RGB(0, 0, 255)}},
	})
	root.AddView(text)
	host.SetContentView(root)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	calls := drawnTextCalls(canvas)
	if len(calls) != 3 || calls[0].text != "ג" ||
		calls[1].text != "ב" || calls[2].text != "א" {
		t.Fatalf("visual RTL styled order = %#v", calls)
	}
}

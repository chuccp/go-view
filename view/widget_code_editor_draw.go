package view

import (
	"strconv"
	"strings"
)

func (e *CodeEditor) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if e == nil || e.EditText == nil {
		return Size{}
	}
	p := e.codePaint(v)
	if c == nil {
		lines := max(e.minLines, logicalLineCount(e.text))
		return Size{Height: float32(lines) * v.resolvedFontSize() * 1.5}
	}
	e.lines = e.EditText.layoutLines(c, p, e.text, 0)
	e.linesDirty = false
	e.linesWidth = 0
	gutter := e.gutterWidth(c, p)
	e.gutterWidthPx = gutter
	widthOut := gutter + 12
	for _, line := range e.lines {
		widthOut = max(widthOut, gutter+12+line.width)
	}
	lineHeight := e.codeLineHeight(c, p)
	e.lineHeightPx = lineHeight
	desiredHeight := float32(max(e.minLines, len(e.lines))) * lineHeight
	return Size{Width: widthOut, Height: desiredHeight}
}

// DrawContent paints syntax tokens, line numbers, selection and caret.
func (e *CodeEditor) DrawContent(v *View, c Canvas, bounds Rect) {
	if e == nil || e.EditText == nil || v == nil || c == nil {
		return
	}
	p := e.codePaint(v)
	render, renderLines, caret, compositionStart, compositionEnd := e.codeRenderState(c, p)
	lineHeight := e.codeLineHeight(c, p)
	gutter := e.gutterWidth(c, p)
	e.gutterWidthPx = gutter
	e.lineHeightPx = lineHeight
	textLeft := bounds.Left + gutter + 8
	viewportWidth := max(bounds.Right-textLeft, 1)
	maxLineWidth := float32(0)
	for _, line := range renderLines {
		maxLineWidth = max(maxLineWidth, line.width)
	}
	e.scrollX = clampFloat(e.scrollX, 0, max(0, maxLineWidth-viewportWidth))

	caretRow := lineIndexAt(renderLines, caret)
	caretLine := renderLines[caretRow]
	caretX := lineOffsetX(c, p, render, caretLine, caret)
	caretY := float32(caretRow) * lineHeight
	caretMoved := caret != e.lastCaret
	e.lastCaret = caret
	e.updateCodeScroll(bounds, caretMoved, caretX, caretY, lineHeight, viewportWidth, maxLineWidth, len(renderLines))

	first := max(0, int(e.scrollY/lineHeight))
	last := min(len(renderLines), first+int(bounds.Height()/lineHeight)+2)
	if e.highlightCurrent && v.HasFocus() {
		top := bounds.Top + caretY - e.scrollY
		c.DrawRect(
			Rect{Left: textLeft, Top: top, Right: bounds.Right, Bottom: top + lineHeight},
			Paint{Color: v.Theme().SurfaceHover.Alpha(0.45 * v.effectiveAlpha())},
		)
	}
	if !e.composing && e.selStart != e.selEnd {
		e.drawCodeSelection(v, c, p, textLeft, lineHeight)
	}
	e.drawCodeLines(v, c, p, bounds, render, renderLines, first, last, lineHeight, gutter, textLeft, compositionStart, compositionEnd)
	e.drawCodeCaret(v, c, p, bounds, textLeft, caretX, caretY, lineHeight)
}

func (e *CodeEditor) codeRenderState(c Canvas, p Paint) (render []rune, lines []editTextLine, caret, compositionStart, compositionEnd int) {
	if e.linesDirty || e.linesWidth != 0 || len(e.lines) == 0 {
		e.lines = e.EditText.layoutLines(c, p, e.text, 0)
		e.linesDirty = false
		e.linesWidth = 0
	}
	render = e.text
	caret = e.selEnd
	compositionStart, compositionEnd = e.compositionRange()
	if e.composing {
		start, end := e.normalizedSelection()
		render = make([]rune, 0, len(e.text)-(end-start)+len(e.composition))
		render = append(render, e.text[:start]...)
		compositionStart = len(render)
		render = append(render, e.composition...)
		compositionEnd = len(render)
		render = append(render, e.text[end:]...)
		caret = compositionStart + clampInt(e.compositionCursor, 0, len(e.composition))
	}
	lines = e.lines
	if e.composing {
		lines = e.EditText.layoutLines(c, p, render, 0)
	}
	return render, lines, caret, compositionStart, compositionEnd
}

func (e *CodeEditor) updateCodeScroll(
	bounds Rect,
	caretMoved bool,
	caretX, caretY, lineHeight, viewportWidth, maxLineWidth float32,
	lineCount int,
) {
	if caretMoved && caretY-e.scrollY > bounds.Height()-lineHeight {
		e.scrollY = caretY - bounds.Height() + lineHeight
	}
	if caretMoved && caretY < e.scrollY {
		e.scrollY = caretY
	}
	maxScrollY := max(0, float32(lineCount)*lineHeight-bounds.Height())
	e.scrollY = clampFloat(e.scrollY, 0, maxScrollY)
	if caretMoved && caretX-e.scrollX > viewportWidth-4 {
		e.scrollX = caretX - viewportWidth + 4
	}
	if caretMoved && caretX < e.scrollX {
		e.scrollX = caretX
	}
	e.scrollX = clampFloat(e.scrollX, 0, max(0, maxLineWidth-viewportWidth))
}

func (e *CodeEditor) drawCodeLines(
	v *View,
	c Canvas,
	p Paint,
	bounds Rect,
	render []rune,
	renderLines []editTextLine,
	first, last int,
	lineHeight, gutter, textLeft float32,
	compositionStart, compositionEnd int,
) {
	for index := first; index < last; index++ {
		line := renderLines[index]
		top := bounds.Top + float32(index)*lineHeight - e.scrollY
		if e.lineNumbers {
			numberPaint := p
			numberPaint.Color = v.Theme().TextMuted.Alpha(v.effectiveAlpha())
			label := strconv.Itoa(index + 1)
			size := c.MeasureText(label, numberPaint)
			c.DrawText(label, bounds.Left+gutter-size.Width-6, top+lineHeight*0.78, numberPaint)
		}
		e.drawCodeTokens(v, c, p, render, line, textLeft-e.scrollX, top, lineHeight, compositionStart, compositionEnd)
	}
	if e.lineNumbers {
		c.DrawRect(
			Rect{Left: bounds.Left + gutter, Top: bounds.Top, Right: bounds.Left + gutter + 1, Bottom: bounds.Bottom},
			Paint{Color: v.Theme().Border.Alpha(v.effectiveAlpha())},
		)
	}
}

func (e *CodeEditor) drawCodeCaret(
	v *View,
	c Canvas,
	p Paint,
	bounds Rect,
	textLeft, caretX, caretY, lineHeight float32,
) {
	caretRect := Rect{
		Left:   textLeft + caretX - e.scrollX,
		Top:    bounds.Top + caretY - e.scrollY,
		Right:  textLeft + caretX - e.scrollX + 1,
		Bottom: bounds.Top + caretY - e.scrollY + lineHeight,
	}
	e.EditText.drawCaretAt(v, c, p, caretRect)
	e.caretBounds = Rect{
		Left:   v.padding.Left + caretRect.Left,
		Top:    v.padding.Top + caretRect.Top,
		Right:  v.padding.Left + caretRect.Right,
		Bottom: v.padding.Top + caretRect.Bottom,
	}
	e.caretValid = true
}

func (e *CodeEditor) drawCodeSelection(v *View, c Canvas, p Paint, textLeft, lineHeight float32) {
	start, end := e.normalizedSelection()
	color := v.Theme().Accent.Alpha(0.28 * v.effectiveAlpha())
	for index, line := range e.lines {
		from := max(start, line.start)
		to := min(end, line.end)
		if from > to {
			continue
		}
		x1 := lineOffsetX(c, p, e.text, line, from)
		x2 := lineOffsetX(c, p, e.text, line, to)
		if end > line.end && line.end < len(e.text) && e.text[line.end] == '\n' {
			x2 += p.TextSize * 0.5
		}
		top := float32(index)*lineHeight - e.scrollY
		c.DrawRect(
			Rect{Left: textLeft + x1 - e.scrollX, Top: top, Right: textLeft + x2 - e.scrollX, Bottom: top + lineHeight},
			Paint{Color: color},
		)
	}
}

func (e *CodeEditor) drawCodeTokens(
	v *View,
	c Canvas,
	p Paint,
	render []rune,
	line editTextLine,
	x, top, lineHeight float32,
	compositionStart, compositionEnd int,
) {
	renderSource := string(render[line.start:line.end])
	tokens := e.tokens(renderSource)
	position := line.start
	renderX := x
	for _, token := range tokens {
		tokenRunes := []rune(token.Text)
		runStart := position
		runEnd := position + len(tokenRunes)
		if runEnd > line.end {
			runEnd = line.end
			tokenRunes = render[runStart:runEnd]
			token.Text = string(tokenRunes)
		}
		if len(tokenRunes) == 0 {
			continue
		}
		width := c.MeasureText(token.Text, p).Width
		e.drawTokenRanges(v, c, p, token, runStart, runEnd, renderX, top+lineHeight*0.78, compositionStart, compositionEnd)
		renderX += width
		position = runEnd
	}
	if position < line.end {
		rest := string(render[position:line.end])
		c.DrawText(rest, renderX, top+lineHeight*0.78, p)
	}
	if compositionStart >= 0 {
		from := max(compositionStart, line.start)
		to := min(compositionEnd, line.end)
		if from < to {
			startX := lineOffsetX(c, p, render, line, from)
			endX := lineOffsetX(c, p, render, line, to)
			y := top + lineHeight - 1
			c.DrawRect(
				Rect{Left: x + startX, Top: y, Right: x + endX, Bottom: y + 1},
				Paint{Color: v.Theme().Accent},
			)
		}
	}
}

func (e *CodeEditor) drawTokenRanges(
	v *View,
	c Canvas,
	p Paint,
	token CodeToken,
	start, end int,
	x, baseline float32,
	compositionStart, compositionEnd int,
) {
	runes := []rune(token.Text)
	normalColor := codeTokenColor(v, token.Kind)
	compositionColor := v.Theme().Accent
	for i := 0; i < len(runes); {
		position := start + i
		next := end
		color := normalColor
		if compositionStart >= 0 && position >= compositionStart && position < compositionEnd {
			next = min(next, compositionEnd)
			color = compositionColor
		} else if compositionStart >= 0 && position < compositionStart {
			next = min(next, compositionStart)
		}
		if next <= position {
			next = end
		}
		text := string(runes[i:min(next-start, len(runes))])
		tokenPaint := p
		tokenPaint.Color = color
		c.DrawText(text, x, baseline, tokenPaint)
		x += c.MeasureText(text, p).Width
		i += min(next-start, len(runes))
	}
}

func (e *CodeEditor) compositionRange() (int, int) {
	if e == nil || !e.composing {
		return -1, -1
	}
	start, _ := e.normalizedSelection()
	return start, start + len(e.composition)
}

func (e *CodeEditor) tokens(line string) []CodeToken {
	if e == nil {
		return []CodeToken{{Text: line, Kind: CodeTokenText}}
	}
	var tokens []CodeToken
	if e.highlighter != nil {
		tokens = e.highlighter(line)
	} else {
		tokens = HighlightCode(line, e.language)
	}
	var joined strings.Builder
	for _, token := range tokens {
		joined.WriteString(token.Text)
	}
	if joined.String() != line {
		return []CodeToken{{Text: line, Kind: CodeTokenText}}
	}
	return tokens
}

func (e *CodeEditor) gutterWidth(c Canvas, p Paint) float32 {
	if !e.lineNumbers {
		return 0
	}
	digits := max(2, len(strconv.Itoa(len(e.lines))))
	return c.MeasureText(strings.Repeat("0", digits), p).Width + 14
}

func (e *CodeEditor) codeLineHeight(c Canvas, p Paint) float32 {
	height := c.MeasureText("Ag", p).Height
	if height <= 0 {
		height = p.TextSize * 1.4
	}
	return max(height, p.TextSize*1.5)
}

func (e *CodeEditor) codePaint(v *View) Paint {
	return Paint{
		Color:     v.resolvedTextColor().Alpha(v.effectiveAlpha()),
		TextSize:  v.resolvedFontSize(),
		Bold:      v.resolvedBold(),
		Monospace: true,
		Align:     Start,
	}
}

// OnMouseDown places the caret in the source below the gutter.

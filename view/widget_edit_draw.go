package view

func (e *EditText) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if e == nil {
		return Size{}
	}
	fontSize := v.resolvedFontSize()
	if c == nil {
		lines := 1
		if e.multiline {
			lines = max(e.minLines, logicalLineCount(e.text))
		}
		return Size{Height: float32(lines) * (fontSize*1.4 + e.lineSpacing)}
	}
	p := e.paint(v)
	line := c.MeasureText("Ag", p)
	lineHeight := e.lineHeight(v, line)
	if e.multiline {
		logical := e.logicalLines(c, p)
		desiredW := float32(0)
		for _, item := range logical {
			desiredW = max(desiredW, item.width)
		}
		wrapWidth := desiredW
		if width.Mode != MeasureUnspecified && width.Size > 0 {
			wrapWidth = width.Size
		}
		wrapWidth = max(wrapWidth-e.scrollbarGutter(), 1)
		visual := e.layoutLines(c, p, e.text, wrapWidth)
		e.lines = visual
		e.linesDirty = false
		e.linesWidth = wrapWidth
		desiredH := float32(len(visual)) * lineHeight
		if e.minLines > 0 {
			desiredH = max(desiredH, float32(e.minLines)*lineHeight)
		}
		e.scrollLine = lineHeight
		e.scrollHeight = desiredH
		return Size{Width: desiredW, Height: desiredH}
	}
	e.updateOffsets(c, p)
	textWidth := e.offsets[len(e.offsets)-1]
	if len(e.text) == 0 && e.hint != "" {
		hintWidth := c.MeasureText(e.hint, e.hintPaint(v)).Width
		if hintWidth > textWidth {
			textWidth = hintWidth
		}
	}
	return Size{Width: textWidth, Height: line.Height}
}

// DrawContent implements Drawer.
func (e *EditText) DrawContent(v *View, c Canvas, bounds Rect) {
	if e == nil || c == nil {
		return
	}
	p := e.paint(v)
	line := c.MeasureText("Ag", p)
	if line.Height <= 0 {
		line.Height = v.resolvedFontSize() * 1.4
	}
	lineHeight := e.lineHeight(v, line)
	if e.multiline {
		e.scrollLine = lineHeight
		e.drawMultiline(v, c, bounds, p, lineHeight)
		return
	}
	y := bounds.Top + (bounds.Height()-line.Height)/2
	if e.composing {
		e.drawSingleLineComposition(v, c, bounds, p, line, y)
		return
	}
	e.updateOffsets(c, p)
	textWidth := e.offsets[len(e.offsets)-1]
	maxScroll := max(0, textWidth-bounds.Width())
	caretX := e.offsetAt(e.selEnd)
	if caretX-e.scrollX > bounds.Width()-2 {
		e.scrollX = caretX - bounds.Width() + 2
	}
	if caretX < e.scrollX {
		e.scrollX = caretX
	}
	e.scrollX = clampFloat(e.scrollX, 0, maxScroll)

	if e.selStart != e.selEnd {
		start, end := e.normalizedSelection()
		x1 := e.offsets[start] - e.scrollX
		x2 := e.offsets[end] - e.scrollX
		sel := v.Theme().Accent.Alpha(0.28)
		c.DrawRect(Rect{Left: x1, Top: y, Right: x2, Bottom: y + line.Height}, Paint{Color: sel})
	}
	if len(e.text) == 0 {
		if e.hint != "" {
			hp := e.hintPaint(v)
			c.DrawText(e.hint, -e.scrollX, y+line.Height*0.8, hp)
		}
	} else {
		display := e.text
		if e.password {
			display = maskedRunes(display)
		}
		c.DrawText(string(display), -e.scrollX, y+line.Height*0.8, p)
	}
	caretLocalX := caretX - e.scrollX
	e.drawCaret(v, c, p, caretLocalX, y, line.Height)
	e.cacheCaret(v, caretLocalX, y, line.Height)
}

func (e *EditText) drawSingleLineComposition(
	v *View,
	c Canvas,
	bounds Rect,
	p Paint,
	line Size,
	y float32,
) {
	start, end := e.normalizedSelection()
	prefixRunes := e.text[:start]
	suffixRunes := e.text[end:]
	compositeRunes := e.composition
	cursor := clampInt(e.compositionCursor, 0, len(e.composition))
	cursorRunes := e.composition[:cursor]
	if e.password {
		prefixRunes = maskedRunes(prefixRunes)
		suffixRunes = maskedRunes(suffixRunes)
		compositeRunes = maskedRunes(compositeRunes)
		cursorRunes = maskedRunes(cursorRunes)
	}
	prefix := string(prefixRunes)
	suffix := string(suffixRunes)
	composite := string(compositeRunes)
	cursorText := string(cursorRunes)

	prefixW := c.MeasureText(prefix, p).Width
	compositeW := c.MeasureText(composite, p).Width
	cursorW := c.MeasureText(cursorText, p).Width
	totalW := prefixW + compositeW + c.MeasureText(suffix, p).Width
	caretX := prefixW + cursorW
	maxScroll := max(0, totalW-bounds.Width())
	if caretX-e.scrollX > bounds.Width()-2 {
		e.scrollX = caretX - bounds.Width() + 2
	}
	if caretX < e.scrollX {
		e.scrollX = caretX
	}
	e.scrollX = clampFloat(e.scrollX, 0, maxScroll)

	baseline := y + line.Height*0.8
	x := -e.scrollX
	if prefix != "" {
		c.DrawText(prefix, x, baseline, p)
	}
	x += prefixW
	if composite != "" {
		c.DrawText(composite, x, baseline, p)
		underline := v.Theme().Accent.Alpha(0.85 * v.effectiveAlpha())
		c.DrawRect(
			Rect{Left: x, Top: y + line.Height - 1, Right: x + compositeW, Bottom: y + line.Height},
			Paint{Color: underline},
		)
	}
	x += compositeW
	if suffix != "" {
		c.DrawText(suffix, x, baseline, p)
	}

	caretLocalX := caretX - e.scrollX
	e.drawCaret(v, c, p, caretLocalX, y, line.Height)
	e.cacheCaret(v, caretLocalX, y, line.Height)
}

func (e *EditText) drawMultiline(v *View, c Canvas, bounds Rect, p Paint, lineHeight float32) {
	render := e.text
	compositionStart, compositionEnd := -1, -1
	caret := e.selEnd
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
	if e.password {
		render = maskedRunes(render)
	}

	width := max(bounds.Width()-e.scrollbarGutter(), 1)
	lines := e.layoutLines(c, p, render, width)
	if !e.composing {
		e.lines = lines
		e.linesDirty = false
		e.linesWidth = width
	}
	caretRow := lineIndexAt(lines, caret)
	caretX := lineOffsetX(c, p, render, lines[caretRow], caret)
	caretY := float32(caretRow) * lineHeight
	e.scrollHeight = float32(len(lines)) * lineHeight
	maxScrollY := max(0, e.scrollHeight-bounds.Height())
	caretMoved := caret != e.lastCaret
	e.lastCaret = caret
	if caretMoved && caretY-e.scrollY > bounds.Height()-lineHeight {
		e.scrollY = caretY - bounds.Height() + lineHeight
	}
	if caretMoved && caretY < e.scrollY {
		e.scrollY = caretY
	}
	e.scrollY = clampFloat(e.scrollY, 0, maxScrollY)

	if !e.composing && e.selStart != e.selEnd {
		e.drawMultilineSelection(v, c, p, render, lines, lineHeight)
	}
	if compositionStart >= 0 {
		e.drawCompositionUnderline(v, c, p, render, lines, compositionStart, compositionEnd, lineHeight)
	}

	if len(render) == 0 && e.hint != "" {
		hp := e.hintPaint(v)
		y := bounds.Top + lineHeight*0.8
		c.DrawText(e.hint, 0, y, hp)
	} else {
		for i, item := range lines {
			if item.start == item.end {
				continue
			}
			y := bounds.Top + float32(i)*lineHeight - e.scrollY + lineHeight*0.8
			e.drawMeasuredLine(c, p, render, item, y)
		}
	}

	caretBounds := Rect{
		Left:   bounds.Left + caretX,
		Top:    bounds.Top + caretY - e.scrollY,
		Right:  bounds.Left + caretX + 1,
		Bottom: bounds.Top + caretY - e.scrollY + lineHeight,
	}
	e.drawCaretAt(v, c, p, caretBounds)
	e.cacheCaretAt(v, bounds, caretBounds)
	if e.scrollbar != nil {
		e.scrollbar.Draw(c, bounds, e.scrollY, e.scrollHeight, bounds.Height(), AxisVertical)
	}
}

// drawMeasuredLine paints each grapheme at the same measured advance positions
// that lineOffsetX/indexAtX use for the caret, selection and composition
// underline. Drawing a CJK line as one DirectWrite layout can shape glyphs at
// positions that differ from GDI prefix measurements; drawing it as one run
// then leaves the caret visibly inside a glyph. Using the measured positions
// for both paint and hit testing keeps the caret on the actual character
// boundary, as standard text editors do with a shared text layout.
func (e *EditText) drawMeasuredLine(c Canvas, p Paint, render []rune, line editTextLine, y float32) {
	if e == nil || c == nil || line.start < 0 || line.end > len(render) {
		return
	}
	position := line.start
	for _, cluster := range TextClusters(string(render[line.start:line.end])) {
		index := position - line.start
		if index >= len(line.xs) {
			break
		}
		c.DrawText(cluster, line.xs[index], y, p)
		position += len([]rune(cluster))
	}
}

func (e *EditText) scrollbarGutter() float32 {
	if e == nil || e.scrollbar == nil {
		return 0
	}
	options := e.scrollbar.Options()
	if !options.Visible {
		return 0
	}
	return options.Width + 4
}

func (e *EditText) drawMultilineSelection(
	v *View,
	c Canvas,
	p Paint,
	render []rune,
	lines []editTextLine,
	lineHeight float32,
) {
	start, end := e.normalizedSelection()
	selection := v.Theme().Accent.Alpha(0.28)
	for i, item := range lines {
		from := max(start, item.start)
		to := min(end, item.end)
		if from > to {
			continue
		}
		if from == to && end == start {
			continue
		}
		x1 := lineOffsetX(c, p, render, item, from)
		x2 := lineOffsetX(c, p, render, item, to)
		if end > item.end && item.end < len(render) && render[item.end] == '\n' {
			x2 += 4
		}
		y := float32(i)*lineHeight - e.scrollY
		c.DrawRect(
			Rect{Left: x1, Top: y, Right: x2, Bottom: y + lineHeight},
			Paint{Color: selection},
		)
	}
}

func (e *EditText) drawCompositionUnderline(
	v *View,
	c Canvas,
	p Paint,
	render []rune,
	lines []editTextLine,
	start, end int,
	lineHeight float32,
) {
	underline := v.Theme().Accent.Alpha(0.85 * v.effectiveAlpha())
	for i, item := range lines {
		from := max(start, item.start)
		to := min(end, item.end)
		if from >= to {
			continue
		}
		x1 := lineOffsetX(c, p, render, item, from)
		x2 := lineOffsetX(c, p, render, item, to)
		y := float32(i)*lineHeight + lineHeight - e.scrollY - 1
		c.DrawRect(
			Rect{Left: x1, Top: y, Right: x2, Bottom: y + 1},
			Paint{Color: underline},
		)
	}
}

func (e *EditText) drawCaret(v *View, c Canvas, p Paint, x, y, height float32) {
	if v == nil || v.root == nil || !v.root.active || !v.HasFocus() {
		return
	}
	caret := Paint{Color: p.Color}
	c.DrawRect(Rect{Left: x, Top: y, Right: x + 1, Bottom: y + height}, caret)
}

func (e *EditText) drawCaretAt(v *View, c Canvas, p Paint, bounds Rect) {
	if v == nil || v.root == nil || !v.root.active || !v.HasFocus() {
		return
	}
	caret := Paint{Color: p.Color}
	c.DrawRect(bounds, caret)
}

func (e *EditText) cacheCaret(v *View, x, y, height float32) {
	if e == nil || v == nil {
		return
	}
	e.caretBounds = Rect{
		Left:   v.padding.Left + x,
		Top:    v.padding.Top + y,
		Right:  v.padding.Left + x + 1,
		Bottom: v.padding.Top + y + height,
	}
	e.caretValid = true
}

func (e *EditText) cacheCaretAt(v *View, content, caret Rect) {
	if e == nil || v == nil {
		return
	}
	e.caretBounds = Rect{
		Left:   v.padding.Left + content.Left + caret.Left,
		Top:    v.padding.Top + content.Top + caret.Top,
		Right:  v.padding.Left + content.Left + caret.Right,
		Bottom: v.padding.Top + content.Top + caret.Bottom,
	}
	e.caretValid = true
}

func (e *EditText) lineHeight(v *View, measured Size) float32 {
	if measured.Height <= 0 {
		measured.Height = v.resolvedFontSize() * 1.4
	}
	return measured.Height + max(e.lineSpacing, 0)
}

func (e *EditText) logicalLines(c Canvas, p Paint) []editTextLine {
	return layoutEditTextLines(c, p, e.text, 0)
}

func (e *EditText) layoutLines(c Canvas, p Paint, text []rune, width float32) []editTextLine {
	return layoutEditTextLines(c, p, text, width)
}

func layoutEditTextLines(c Canvas, p Paint, text []rune, width float32) []editTextLine {
	if c == nil {
		return []editTextLine{{}}
	}
	if width < 0 {
		width = 0
	}
	lines := make([]editTextLine, 0, logicalLineCount(text))
	position := 0
	for {
		start := position
		end := position
		for end < len(text) && text[end] != '\n' {
			next := end + 1
			if width > 0 && next > start &&
				c.MeasureText(string(text[start:next]), p).Width > width {
				break
			}
			end = next
		}
		lines = append(lines, makeEditTextLine(c, p, text, start, end))
		if end >= len(text) {
			break
		}
		if text[end] == '\n' {
			position = end + 1
			if position == len(text) {
				lines = append(lines, makeEditTextLine(c, p, text, position, position))
				break
			}
			continue
		}
		position = end
	}
	return lines
}

func makeEditTextLine(c Canvas, p Paint, text []rune, start, end int) editTextLine {
	xs := make([]float32, end-start+1)
	for i := 1; i < len(xs); i++ {
		xs[i] = c.MeasureText(string(text[start:start+i]), p).Width
	}
	return editTextLine{start: start, end: end, width: xs[len(xs)-1], xs: xs}
}

func logicalLineCount(text []rune) int {
	count := 1
	for _, r := range text {
		if r == '\n' {
			count++
		}
	}
	return count
}

func lineIndexAt(lines []editTextLine, position int) int {
	if len(lines) == 0 {
		return 0
	}
	row := 0
	for i, item := range lines {
		if position >= item.start && position <= item.end {
			row = i
		}
	}
	return row
}

func lineOffsetX(c Canvas, p Paint, text []rune, line editTextLine, position int) float32 {
	position = clampInt(position, line.start, line.end)
	index := position - line.start
	if index >= 0 && index < len(line.xs) {
		return line.xs[index]
	}
	if c == nil || position <= line.start {
		return 0
	}
	return c.MeasureText(string(text[line.start:position]), p).Width
}

func lineIndexAtX(line editTextLine, x float32) int {
	if x <= 0 || len(line.xs) <= 1 {
		return line.start
	}
	for i := 1; i < len(line.xs); i++ {
		mid := (line.xs[i-1] + line.xs[i]) / 2
		if x < mid {
			return line.start + i - 1
		}
	}
	return line.end
}

// CaretBounds implements CaretProvider.
func (e *EditText) CaretBounds(v *View) (Rect, bool) {
	if e == nil || v == nil || !e.caretValid {
		return Rect{}, false
	}
	return e.caretBounds, true
}

// CaretRectInWindow returns the caret in window DIP coordinates, suitable as a
// Popover anchor for completion lists.
func (e *EditText) CaretRectInWindow() (Rect, bool) {
	if e == nil || e.View == nil {
		return Rect{}, false
	}
	local, ok := e.CaretBounds(e.View)
	if !ok {
		return Rect{}, false
	}
	base := e.View.BoundsInWindow()
	return Rect{
		Left:   base.Left + local.Left,
		Top:    base.Top + local.Top,
		Right:  base.Left + local.Right,
		Bottom: base.Top + local.Bottom,
	}, true
}

func (e *EditText) paint(v *View) Paint { return textPaint(v) }

func (e *EditText) hintPaint(v *View) Paint {
	p := e.paint(v)
	p.Color = v.Theme().TextMuted.Alpha(v.effectiveAlpha())
	return p
}

func (e *EditText) updateOffsets(c Canvas, p Paint) {
	if e == nil || c == nil {
		return
	}
	n := len(e.text)
	if len(e.offsets) != n+1 {
		e.offsets = make([]float32, n+1)
	}
	e.offsets[0] = 0
	runes := e.text
	if e.password {
		runes = maskedRunes(runes)
	}
	for i := 1; i <= n; i++ {
		e.offsets[i] = c.MeasureText(string(runes[:i]), p).Width
	}
	e.offsetsDirty = false
}

func (e *EditText) offsetAt(index int) float32 {
	if e == nil {
		return 0
	}
	if len(e.offsets) != len(e.text)+1 {
		return float32(index) * 8
	}
	index = clampInt(index, 0, len(e.text))
	return e.offsets[index]
}

func (e *EditText) indexAt(v *View, x, y float32) int {
	if e == nil {
		return 0
	}
	if e.multiline {
		if len(e.lines) == 0 {
			return clampInt(e.selEnd, 0, len(e.text))
		}
		lineSize := e.scrollLine
		if lineSize <= 0 {
			lineSize = e.logicalLineHeight(v)
		}
		row := 0
		if lineSize > 0 {
			row = int((y + e.scrollY) / lineSize)
		}
		row = clampInt(row, 0, len(e.lines)-1)
		return lineIndexAtX(e.lines[row], x)
	}
	x += e.scrollX
	n := len(e.text)
	if len(e.offsets) != n+1 || e.offsetsDirty {
		avg := v.resolvedFontSize() * 0.55
		if avg <= 0 {
			avg = 8
		}
		return clampInt(int((x+avg/2)/avg), 0, n)
	}
	for i := 0; i < n; i++ {
		mid := (e.offsets[i] + e.offsets[i+1]) / 2
		if x < mid {
			return i
		}
	}
	return n
}

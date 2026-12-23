package view

import (
	"strings"
	"unicode"
)

type textLayoutConfig struct {
	text           string
	maxWidth       float32
	wrapMode       TextWrapMode
	whitespaceMode TextWhitespaceMode
	overflowMode   TextOverflowMode
	maxLines       int
	transform      TextTransformMode
	verticalAlign  TextVerticalAlignment
	shadows        []TextShadow
	spans          []TextSpan
}

type textLayoutLine struct {
	text    string
	sources []int
	width   float32
	height  float32
	ascent  float32
	descent float32
}

type textLayoutResult struct {
	lines      []textLayoutLine
	width      float32
	height     float32
	lineHeight float32
	display    string
	truncated  bool
}

func (t *TextView) configureDefaultAlignment() {
	if t != nil {
		t.verticalAlign = TextVerticalCenter
	}
}

func (t *TextView) layoutConfig() textLayoutConfig {
	if t == nil {
		return textLayoutConfig{}
	}
	t.textMu.RLock()
	defer t.textMu.RUnlock()
	overflow := t.overflowMode
	if t.ellipsis {
		overflow = TextOverflowEllipsis
	}
	return textLayoutConfig{
		text:           t.text,
		maxWidth:       t.maxWidth,
		wrapMode:       t.wrapMode,
		whitespaceMode: t.whitespaceMode,
		overflowMode:   overflow,
		maxLines:       t.maxLines,
		transform:      t.textTransform,
		verticalAlign:  t.verticalAlign,
		shadows:        append([]TextShadow(nil), t.shadows...),
		spans:          cloneTextSpans(t.spans),
	}
}

func (t *TextView) layoutText(
	v *View,
	c Canvas,
	config textLayoutConfig,
	availableWidth float32,
) textLayoutResult {
	paint := t.paint(v)
	display, sources := transformDisplayTextWithSources(
		config.text,
		config.transform,
		config.whitespaceMode,
	)
	limit := max(availableWidth, 0)
	if config.maxWidth > 0 && (limit <= 0 || config.maxWidth < limit) {
		limit = config.maxWidth
	}

	var lines []textLayoutLine
	paragraphs := strings.Split(display, "\n")
	sourceCursor := 0
	canvasID := layoutCanvasIdentity(c)
	scale := densityOf(v.ctx)
	oldCache, oldLineHeights := t.layoutCacheSnapshot()
	nextCache := make(map[textParagraphKey][]textLayoutLine)
	nextLineHeights := make(map[textLineHeightKey]float32, 1)
	stats := TextLayoutCacheStats{Paragraphs: len(paragraphs)}
	paintKey := textPaintCacheKey(paint)
	for _, paragraph := range paragraphs {
		paragraphRunes := len([]rune(paragraph))
		paragraphSources := sources[sourceCursor : sourceCursor+paragraphRunes]
		sourceCursor += paragraphRunes + 1
		key := textParagraphKey{
			canvas:     canvasID,
			scale:      scale,
			text:       paragraph,
			wrap:       config.wrapMode,
			transform:  config.transform,
			whitespace: config.whitespaceMode,
			limit:      limit,
			paint:      paintKey,
		}
		paragraphLines, reused := oldCache[key]
		if canvasID != nil && reused {
			paragraphLines = cloneTextLayoutLines(paragraphLines)
			stats.Reused++
		} else {
			paragraphLines = paragraphLines[:0]
			if config.wrapMode == TextWrapNone || limit <= 0 {
				line := measureTextLine(c, paragraph, paint)
				line.sources = localRuneIndexes(paragraphRunes)
				paragraphLines = append(paragraphLines, line)
			} else {
				for _, part := range wrapTextLine(c, paragraph, paint, limit, config.wrapMode) {
					line := measureTextLine(c, part.text, paint)
					line.sources = localRuneIndexes(part.end - part.start)
					for index := range line.sources {
						line.sources[index] += part.start
					}
					paragraphLines = append(paragraphLines, line)
				}
			}
		}
		if canvasID != nil {
			nextCache[key] = cloneTextLayoutLines(paragraphLines)
		}
		for _, paragraphLine := range paragraphLines {
			line := paragraphLine
			line.sources = make([]int, len(paragraphLine.sources))
			for index, localSource := range paragraphLine.sources {
				if localSource >= 0 && localSource < len(paragraphSources) {
					line.sources[index] = paragraphSources[localSource]
				} else {
					line.sources[index] = -1
				}
			}
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		lines = append(lines, measureTextLine(c, "", paint))
	}

	truncated := false
	if config.maxLines > 0 && len(lines) > config.maxLines {
		lines = lines[:config.maxLines]
		truncated = true
	}
	for index := range lines {
		line := &lines[index]
		overLimit := limit > 0 && line.width > limit
		lastTruncated := truncated && index == len(lines)-1
		if config.overflowMode == TextOverflowEllipsis && (overLimit || lastTruncated) {
			if limit <= 0 {
				line.text += "…"
			} else {
				line.text = ellipsizeText(c, line.text+"…", paint, limit)
			}
			if lastTruncated && !strings.HasSuffix(line.text, "…") {
				line.text += "…"
			}
			prefixRunes := len([]rune(strings.TrimSuffix(line.text, "…")))
			if prefixRunes < len(line.sources) {
				line.sources = append(line.sources[:prefixRunes], -1)
			} else if strings.HasSuffix(line.text, "…") {
				line.sources = append(line.sources, -1)
			}
			measured := measureTextLine(c, line.text, paint)
			line.width, line.height = measured.width, measured.height
			line.ascent, line.descent = measured.ascent, measured.descent
			truncated = true
		}
	}

	lineHeightKey := textLineHeightKey{
		canvas:         canvasID,
		scale:          scale,
		paint:          paintKey,
		fixedHeight:    v.resolvedLineHeight(),
		heightMultiple: v.resolvedLineHeightMultiplier(),
	}
	lineHeight, cachedHeight := t.cachedTextLineHeight(oldLineHeights, lineHeightKey)
	if !cachedHeight {
		lineHeight = resolvedTextLineHeight(v, c, paint)
	}
	if canvasID != nil {
		nextLineHeights[lineHeightKey] = lineHeight
	}
	t.commitLayoutCache(nextCache, nextLineHeights, stats)
	width := float32(0)
	for _, line := range lines {
		width = max(width, line.width)
	}
	if limit > 0 && width > limit {
		width = limit
	}
	return textLayoutResult{
		lines:      lines,
		width:      width,
		height:     float32(len(lines)) * lineHeight,
		lineHeight: lineHeight,
		display:    display,
		truncated:  truncated,
	}
}

func localRuneIndexes(count int) []int {
	indexes := make([]int, count)
	for index := range indexes {
		indexes[index] = index
	}
	return indexes
}

func transformDisplayTextWithSources(
	text string,
	transform TextTransformMode,
	whitespace TextWhitespaceMode,
) (string, []int) {
	raw := []rune(text)
	runes := make([]rune, 0, len(raw))
	sources := make([]int, 0, len(raw))
	pendingSpace := false
	pendingSource := -1
	started := false
	if whitespace == TextWhitespacePreserve {
		for index, r := range raw {
			runes = append(runes, r)
			sources = append(sources, index)
		}
	} else {
		for index, r := range raw {
			if unicode.IsSpace(r) {
				if started && !pendingSpace {
					pendingSpace = true
					pendingSource = index
				}
				continue
			}
			if pendingSpace {
				runes = append(runes, ' ')
				sources = append(sources, pendingSource)
				pendingSpace = false
			}
			started = true
			runes = append(runes, r)
			sources = append(sources, index)
		}
	}
	titleNext := true
	for index, r := range runes {
		switch transform {
		case TextTransformUppercase:
			runes[index] = unicode.ToUpper(r)
		case TextTransformLowercase:
			runes[index] = unicode.ToLower(r)
		case TextTransformTitle:
			if unicode.IsSpace(r) {
				titleNext = true
				continue
			}
			if titleNext {
				runes[index] = unicode.ToTitle(r)
				titleNext = false
			} else {
				runes[index] = unicode.ToLower(r)
			}
		}
	}
	return string(runes), sources
}

func measureTextLine(c Canvas, text string, paint Paint) textLayoutLine {
	measured := MeasureTextMetrics(c, text, paint)
	return textLayoutLine{
		text:    text,
		width:   measured.Width,
		height:  measured.Height,
		ascent:  measured.Ascent,
		descent: measured.Descent,
	}
}

type textWrapPart struct {
	text       string
	start, end int
}

func wrapTextLine(
	c Canvas,
	text string,
	paint Paint,
	limit float32,
	mode TextWrapMode,
) []textWrapPart {
	if text == "" {
		return []textWrapPart{{}}
	}
	runes := []rune(text)
	lines := make([]textWrapPart, 0, 1)
	for start := 0; start < len(runes); {
		remaining := string(runes[start:])
		if c.MeasureText(remaining, paint).Width <= limit {
			lines = append(lines, textWrapPart{
				text: remaining, start: start, end: len(runes),
			})
			break
		}
		low, high := 1, len(runes)-start
		fit := 1
		for low <= high {
			middle := low + (high-low)/2
			if c.MeasureText(string(runes[start:start+middle]), paint).Width <= limit {
				fit = middle
				low = middle + 1
			} else {
				high = middle - 1
			}
		}
		breakAt := fit
		if mode == TextWrapWords || mode == TextWrapWholeWords {
			found := false
			for index := fit - 1; index > 0; index-- {
				if unicode.IsSpace(runes[start+index]) {
					breakAt = index + 1
					found = true
					break
				}
			}
			if !found && mode == TextWrapWholeWords {
				for index := fit; index < len(runes)-start; index++ {
					if unicode.IsSpace(runes[start+index]) {
						breakAt = index + 1
						found = true
						break
					}
				}
				if !found {
					breakAt = len(runes) - start
				}
			}
		}
		visibleEnd := breakAt
		if mode == TextWrapWords || mode == TextWrapWholeWords {
			for visibleEnd > 0 && unicode.IsSpace(runes[start+visibleEnd-1]) {
				visibleEnd--
			}
		}
		lines = append(lines, textWrapPart{
			text:  string(runes[start : start+visibleEnd]),
			start: start,
			end:   start + visibleEnd,
		})
		start += breakAt
	}
	return lines
}

func resolvedTextLineHeight(v *View, c Canvas, paint Paint) float32 {
	measured := c.MeasureText("Ag", paint).Height
	if measured <= 0 {
		measured = max(paint.TextSize, 1) * 1.4
	}
	if fixed := v.resolvedLineHeight(); fixed > 0 {
		return max(fixed, measured)
	}
	if multiplier := v.resolvedLineHeightMultiplier(); multiplier > 0 {
		return max(measured*multiplier, measured)
	}
	return measured
}

func (t *TextView) drawTextLayout(
	v *View,
	c Canvas,
	bounds Rect,
	layout textLayoutResult,
	config textLayoutConfig,
) {
	paint := t.paint(v)
	available := bounds.Width()
	if config.maxWidth > 0 && config.maxWidth < available {
		available = config.maxWidth
	}
	blockHeight := float32(len(layout.lines)) * layout.lineHeight
	top := bounds.Top
	switch config.verticalAlign {
	case TextVerticalCenter:
		top += (bounds.Height() - blockHeight) / 2
	case TextVerticalBottom:
		top += bounds.Height() - blockHeight
	}
	selectionStart, selectionEnd := t.normalizedSelection()
	selectionLines := make([]textSelectionLine, 0, len(layout.lines))
	for index, line := range layout.lines {
		anchor := bounds.Left
		switch paint.Align {
		case Center:
			anchor = bounds.Left + available/2
		case End:
			anchor = bounds.Left + available
		}
		textX := AlignedTextX(anchor, line.width, paint.Align)
		lineTop := top + float32(index)*layout.lineHeight
		leading := (layout.lineHeight - line.height) / 2
		baseline := lineTop + leading + line.ascent
		selectionLine := buildUniformSelectionLine(
			c, line, paint, textX, lineTop, layout.lineHeight,
			baseline, line.ascent, line.descent,
		)
		drawSelectionCells(
			v, c, selectionLine, selectionStart, selectionEnd,
		)
		selectionLines = append(selectionLines, selectionLine)

		for _, shadow := range config.shadows {
			shadowPaint := paint
			shadowPaint.Color = shadow.Color.Alpha(v.effectiveAlpha())
			drawTextShadow(
				c,
				line.text,
				anchor,
				baseline,
				Rect{
					Left: textX, Top: lineTop,
					Right: textX + line.width, Bottom: lineTop + layout.lineHeight,
				},
				shadowPaint,
				shadow,
			)
		}
		c.DrawText(line.text, anchor, baseline, paint)
		t.drawTextDecorations(v, c, paint, textX, line, baseline)
	}
	t.setSelectionLines(selectionLines)
}

func drawTextShadow(
	canvas Canvas,
	text string,
	anchor, baseline float32,
	bounds Rect,
	paint Paint,
	shadow TextShadow,
) {
	if canvas == nil || paint.Color.A == 0 {
		return
	}
	x := anchor + shadow.OffsetX
	y := baseline + shadow.OffsetY
	if shadow.Blur <= 0 {
		canvas.DrawText(text, x, y, paint)
		return
	}
	xBounds := bounds
	xBounds.Left += shadow.OffsetX
	xBounds.Right += shadow.OffsetX
	xBounds.Top += shadow.OffsetY
	xBounds.Bottom += shadow.OffsetY
	filterBounds := xBounds.Inflate(shadow.Blur * 3)
	filterCanvas, ok := canvas.(FilterCanvas)
	if !ok {
		// Direct platform canvases retain the offset fallback. Retained scenes
		// record the filter request so callers can query an unsupported path.
		canvas.DrawText(text, x, y, paint)
		return
	}
	canvas.Save()
	filterCanvas.BeginFilter(filterBounds, []Filter{{Blur: shadow.Blur}})
	canvas.DrawText(text, x, y, paint)
	filterCanvas.EndFilter()
	canvas.Restore()
}

type textSelectionLine struct {
	left        float32
	top, bottom float32
	baseline    float32
	ascent      float32
	descent     float32
	text        string
	offsets     []float32 // relative to the displayed line's left edge
	sources     []int     // source rune index for each displayed rune
	directions  []bool    // visual rune direction from left to right
	glyphs      []textGlyphGeometry
	fonts       []TextFontRun
}

type textGlyphGeometry struct {
	source      int
	left, right float32
	rightToLeft bool
}

func buildUniformSelectionLine(
	c Canvas,
	line textLayoutLine,
	paint Paint,
	x, top, height, baseline, ascent, descent float32,
) textSelectionLine {
	runes := []rune(line.text)
	logicalSources := append([]int(nil), line.sources...)
	for len(logicalSources) < len(runes) {
		logicalSources = append(logicalSources, -1)
	}
	if len(logicalSources) > len(runes) {
		logicalSources = logicalSources[:len(runes)]
	}
	offsets := []float32{0}
	sources := make([]int, 0, len(runes))
	directions := make([]bool, 0, len(runes))
	glyphs := make([]textGlyphGeometry, 0, len(runes))
	cursor := float32(0)
	for clusterIndex, cluster := range VisualTextClusters(line.text) {
		if clusterIndex > 0 {
			cursor += paint.LetterSpacing
			offsets[len(offsets)-1] = cursor
		}
		width := c.MeasureText(cluster.Text, paint).Width
		indices := make([]int, 0, cluster.End-cluster.Start)
		for index := cluster.Start; index < cluster.End; index++ {
			indices = append(indices, index)
		}
		if cluster.RightToLeft {
			for left, right := 0, len(indices)-1; left < right; left, right = left+1, right-1 {
				indices[left], indices[right] = indices[right], indices[left]
			}
		}
		part := width
		if len(indices) > 0 {
			part /= float32(len(indices))
		}
		for _, index := range indices {
			left := cursor
			cursor += part
			offsets = append(offsets, cursor)
			source := logicalSources[index]
			sources = append(sources, source)
			directions = append(directions, cluster.RightToLeft)
			glyphs = append(glyphs, textGlyphGeometry{
				source: source, left: left, right: cursor,
				rightToLeft: cluster.RightToLeft,
			})
		}
	}
	return textSelectionLine{
		left: x, top: top, bottom: top + height, baseline: baseline,
		ascent: ascent, descent: descent,
		text: line.text, offsets: offsets, sources: sources, directions: directions,
		glyphs: glyphs, fonts: InspectTextFontRuns(c, line.text, paint),
	}
}

// TextGlyphMetrics describes the horizontal cell used to place one visible
// source rune. Combining sequences share their cluster width across their
// constituent runes; SourceRune is -1 for a generated ellipsis.
type TextGlyphMetrics struct {
	SourceRune  int
	Bounds      Rect
	RightToLeft bool
}

// TextLineMetrics describes one displayed line and its source mapping.
type TextLineMetrics struct {
	Text         string
	Bounds       Rect // local to TextView content coordinates
	Baseline     float32
	Ascent       float32
	Descent      float32
	GlyphOffsets []float32 // left edge plus one cumulative offset per boundary
	SourceRunes  []int     // source rune for each displayed rune; -1 for ellipsis
	Glyphs       []TextGlyphMetrics
	FontRuns     []TextFontRun
}

// TextLayoutMetrics returns the geometry used by the most recent draw. It is
// empty before the first paint. Returned slices are independent copies.
func (t *TextView) TextLayoutMetrics() []TextLineMetrics {
	if t == nil {
		return nil
	}
	t.textMu.RLock()
	defer t.textMu.RUnlock()
	result := make([]TextLineMetrics, 0, len(t.selectionLines))
	for _, line := range t.selectionLines {
		offsets := make([]float32, len(line.offsets))
		for index, offset := range line.offsets {
			offsets[index] = line.left + offset
		}
		right := line.left
		if len(offsets) > 0 {
			right = offsets[len(offsets)-1]
		}
		glyphs := make([]TextGlyphMetrics, len(line.glyphs))
		for index, glyph := range line.glyphs {
			glyphs[index] = TextGlyphMetrics{
				SourceRune: glyph.source,
				Bounds: Rect{
					Left:   line.left + glyph.left,
					Top:    line.top,
					Right:  line.left + glyph.right,
					Bottom: line.bottom,
				},
				RightToLeft: glyph.rightToLeft,
			}
		}
		result = append(result, TextLineMetrics{
			Text:         line.text,
			Bounds:       Rect{Left: line.left, Top: line.top, Right: right, Bottom: line.bottom},
			Baseline:     line.baseline,
			Ascent:       line.ascent,
			Descent:      line.descent,
			GlyphOffsets: offsets,
			SourceRunes:  append([]int(nil), line.sources...),
			Glyphs:       glyphs,
			FontRuns:     append([]TextFontRun(nil), line.fonts...),
		})
	}
	return result
}

func drawSelectionCells(
	v *View,
	c Canvas,
	line textSelectionLine,
	start, end int,
) {
	if start >= end || len(line.sources) == 0 {
		return
	}
	color := v.Theme().Accent.Alpha(0.26 * v.effectiveAlpha())
	if !v.HasFocus() {
		color = v.Theme().TextMuted.Alpha(0.20 * v.effectiveAlpha())
	}
	for index, source := range line.sources {
		if source < start || source >= end {
			continue
		}
		c.DrawRect(Rect{
			Left: line.left + line.offsets[index], Top: line.top,
			Right: line.left + line.offsets[index+1], Bottom: line.bottom,
		}, Paint{Color: color})
	}
}

func (t *TextView) setSelectionLines(lines []textSelectionLine) {
	if t == nil {
		return
	}
	t.textMu.Lock()
	t.selectionLines = lines
	t.textMu.Unlock()
}

func (t *TextView) drawTextDecorations(
	v *View,
	c Canvas,
	paint Paint,
	x float32,
	line textLayoutLine,
	baseline float32,
) {
	thickness := max(v.resolvedFontSize()/14, 1)
	if v.resolvedStrikeThrough() {
		y := baseline - line.height*0.3
		c.DrawRect(Rect{
			Left: x, Top: y,
			Right: x + line.width, Bottom: y + thickness,
		}, Paint{Color: paint.Color})
	}
	if v.resolvedUnderline() {
		y := baseline + max(line.height*0.08, 1)
		c.DrawRect(Rect{
			Left: x, Top: y,
			Right: x + line.width, Bottom: y + thickness,
		}, Paint{Color: paint.Color})
	}
}

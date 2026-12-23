package view

import (
	"strings"
	"unicode"
)

type richTextRune struct {
	text           rune
	source         int
	paint          Paint
	background     Color
	underline      bool
	strikeThrough  bool
	baselineOffset float32
}

type richTextRun struct {
	text           string
	paint          Paint
	background     Color
	underline      bool
	strikeThrough  bool
	baselineOffset float32
	width          float32
	height         float32
	ascent         float32
	descent        float32
	sources        []int
}

type richTextLine struct {
	text    string
	runs    []richTextRun
	width   float32
	height  float32
	ascent  float32
	descent float32
}

type richTextLayout struct {
	lines      []richTextLine
	width      float32
	height     float32
	lineHeight float32
}

func hasStyledTextSpans(spans []TextSpan) bool {
	for _, span := range spans {
		if span.Style != nil {
			return true
		}
	}
	return false
}

func (t *TextView) layoutRichText(
	v *View,
	c Canvas,
	config textLayoutConfig,
	availableWidth float32,
) richTextLayout {
	base := t.paint(v)
	runes := materializeRichText(config, v, base)
	limit := max(availableWidth, 0)
	if config.maxWidth > 0 && (limit <= 0 || config.maxWidth < limit) {
		limit = config.maxWidth
	}

	paragraphs := splitRichParagraphs(runes)
	built := make([]richTextLine, 0, len(paragraphs))
	canvasID := layoutCanvasIdentity(c)
	scale := densityOf(v.ctx)
	oldCache := t.richLayoutCacheSnapshot()
	nextCache := make(map[richParagraphKey][]richTextLine)
	stats := TextLayoutCacheStats{Paragraphs: len(paragraphs)}
	for _, paragraph := range paragraphs {
		key := newRichParagraphKey(
			canvasID, scale, base, paragraph, config.wrapMode, limit,
		)
		lines, reused := oldCache[key]
		if canvasID != nil && reused {
			lines = cloneRichTextLines(lines)
			stats.Reused++
		} else {
			lines = layoutRichParagraph(c, paragraph, config.wrapMode, limit)
		}
		if canvasID != nil {
			nextCache[key] = cloneRichTextLines(lines)
		}
		built = append(built, lines...)
	}
	if len(built) == 0 {
		built = append(built, buildRichLine(c, nil))
	}

	truncated := false
	if config.maxLines > 0 && len(built) > config.maxLines {
		built = built[:config.maxLines]
		truncated = true
	}
	for index := range built {
		over := limit > 0 && built[index].width > limit
		lastTruncated := truncated && index == len(built)-1
		if config.overflowMode != TextOverflowEllipsis || (!over && !lastTruncated) {
			continue
		}
		runes := richRunesFromLine(built[index])
		runes = ellipsizeRichRunes(c, runes, limit, base, lastTruncated)
		built[index] = buildRichLine(c, runes)
		truncated = true
	}

	lineHeight := resolvedTextLineHeight(v, c, base)
	width := float32(0)
	for _, line := range built {
		lineHeight = max(lineHeight, line.height)
		width = max(width, line.width)
	}
	if limit > 0 && width > limit {
		width = limit
	}
	t.commitRichLayoutCache(nextCache, stats)
	return richTextLayout{
		lines:      built,
		width:      width,
		height:     float32(len(built)) * lineHeight,
		lineHeight: lineHeight,
	}
}

func layoutRichParagraph(
	c Canvas,
	paragraph []richTextRune,
	wrapMode TextWrapMode,
	limit float32,
) []richTextLine {
	if wrapMode == TextWrapNone || limit <= 0 {
		return []richTextLine{buildRichLine(c, paragraph)}
	}
	parts := wrapRichLine(c, paragraph, limit, wrapMode)
	lines := make([]richTextLine, 0, len(parts))
	for _, part := range parts {
		lines = append(lines, buildRichLine(c, part.run))
	}
	return lines
}

func materializeRichText(config textLayoutConfig, v *View, base Paint) []richTextRune {
	raw := []rune(config.text)
	styles := make([]*TextStyle, len(raw))
	position := 0
	for _, span := range config.spans {
		count := len([]rune(span.Text))
		for offset := 0; offset < count && position+offset < len(raw); offset++ {
			styles[position+offset] = span.Style
		}
		position += count
	}
	runes := make([]richTextRune, 0, len(raw))
	var pendingSpace *TextStyle
	pendingSource := -1
	started := false
	titleNext := true
	for index, r := range raw {
		if config.whitespaceMode == TextWhitespaceNormal && unicode.IsSpace(r) {
			if !started {
				continue
			}
			if pendingSpace == nil {
				pendingSpace = styles[index]
				pendingSource = index
			}
			continue
		}
		if pendingSpace != nil {
			runes = append(runes, newRichRune(' ', pendingSource, pendingSpace, v, base))
			pendingSpace = nil
			pendingSource = -1
			titleNext = true
		}
		started = true
		displayRune := transformTextRune(r, config.transform)
		if config.transform == TextTransformTitle {
			switch {
			case unicode.IsSpace(r):
				titleNext = true
			case titleNext:
				displayRune = unicode.ToTitle(r)
				titleNext = false
			default:
				displayRune = unicode.ToLower(r)
			}
		} else if unicode.IsSpace(r) {
			titleNext = true
		}
		runes = append(runes, newRichRune(
			displayRune,
			index,
			styles[index],
			v,
			base,
		))
	}
	return runes
}

func newRichRune(text rune, source int, style *TextStyle, v *View, base Paint) richTextRune {
	result := richTextRune{
		text:          text,
		source:        source,
		paint:         base,
		underline:     v.resolvedUnderline(),
		strikeThrough: v.resolvedStrikeThrough(),
	}
	if style == nil {
		return result
	}
	if style.FontFamily != "" || len(style.FontFallbacks) > 0 {
		families := make([]string, 0, len(style.FontFallbacks)+result.paint.FontFamilyCount())
		if style.FontFamily != "" {
			configured := splitFontFamilies(style.FontFamily)
			families = append(families, configured...)
			if len(configured) > 0 {
				result.paint.FontFamily = configured[0]
			}
		} else {
			for index := 0; index < result.paint.FontFamilyCount(); index++ {
				families = append(families, result.paint.FontFamilyAt(index))
			}
		}
		families = append(families, style.FontFallbacks...)
		result.paint.FontFamilies = NewFontFamilySet(families...)
	}
	if style.FontSize > 0 {
		result.paint.TextSize = style.FontSize
	}
	if style.FontWeight > 0 {
		result.paint.FontWeight = min(max(style.FontWeight, 100), 900)
		result.paint.Bold = result.paint.FontWeight >= 600
	}
	result.paint.Italic = style.Italic
	if style.Color.A != 0 {
		result.paint.Color = style.Color.Alpha(v.effectiveAlpha())
	}
	result.background = style.Background.Alpha(v.effectiveAlpha())
	result.underline = style.Underline
	result.strikeThrough = style.Strikethrough
	result.baselineOffset = style.BaselineOffset
	return result
}

func transformTextRune(r rune, transform TextTransformMode) rune {
	switch transform {
	case TextTransformUppercase:
		return unicode.ToUpper(r)
	case TextTransformLowercase:
		return unicode.ToLower(r)
	case TextTransformTitle:
		return r
	default:
		return r
	}
}

func splitRichParagraphs(runes []richTextRune) [][]richTextRune {
	var paragraphs [][]richTextRune
	start := 0
	for index, rune := range runes {
		if rune.text != '\n' {
			continue
		}
		paragraphs = append(paragraphs, append([]richTextRune(nil), runes[start:index]...))
		start = index + 1
	}
	paragraphs = append(paragraphs, append([]richTextRune(nil), runes[start:]...))
	return paragraphs
}

type richLinePart struct {
	run []richTextRune
}

func wrapRichLine(
	c Canvas,
	runes []richTextRune,
	limit float32,
	mode TextWrapMode,
) []richLinePart {
	if len(runes) == 0 {
		return []richLinePart{{}}
	}
	parts := make([]richLinePart, 0, 1)
	for start := 0; start < len(runes); {
		if richWidth(c, runes[start:]) <= limit {
			parts = append(parts, richLinePart{run: append([]richTextRune(nil), runes[start:]...)})
			break
		}
		low, high := 1, len(runes)-start
		fit := 1
		for low <= high {
			middle := low + (high-low)/2
			if richWidth(c, runes[start:start+middle]) <= limit {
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
				if unicode.IsSpace(runes[start+index].text) {
					breakAt = index + 1
					found = true
					break
				}
			}
			if !found && mode == TextWrapWholeWords {
				for index := fit; index < len(runes)-start; index++ {
					if unicode.IsSpace(runes[start+index].text) {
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
			for visibleEnd > 0 && unicode.IsSpace(runes[start+visibleEnd-1].text) {
				visibleEnd--
			}
		}
		parts = append(parts, richLinePart{
			run: append([]richTextRune(nil), runes[start:start+visibleEnd]...),
		})
		start += breakAt
	}
	return parts
}

func richWidth(c Canvas, runes []richTextRune) float32 {
	runs := coalesceRichRuns(c, runes)
	width := float32(0)
	for index, run := range runs {
		if index > 0 {
			width += runs[index-1].paint.LetterSpacing
		}
		width += run.width
	}
	return width
}

func coalesceRichRuns(c Canvas, runes []richTextRune) []richTextRun {
	if len(runes) == 0 {
		return nil
	}
	runs := make([]richTextRun, 0, len(runes))
	start := 0
	for index := 1; index <= len(runes); index++ {
		same := index < len(runes) && richRuneStyleEqual(runes[index-1], runes[index])
		if index < len(runes) && (runes[start].paint != runes[index].paint ||
			runes[start].background != runes[index].background ||
			runes[start].underline != runes[index].underline ||
			runes[start].strikeThrough != runes[index].strikeThrough ||
			runes[start].baselineOffset != runes[index].baselineOffset) {
			same = false
		}
		if same {
			continue
		}
		var text strings.Builder
		for _, rune := range runes[start:index] {
			text.WriteRune(rune.text)
		}
		value := text.String()
		measured := MeasureTextMetrics(c, value, runes[start].paint)
		runs = append(runs, richTextRun{
			text:           value,
			paint:          runes[start].paint,
			background:     runes[start].background,
			underline:      runes[start].underline,
			strikeThrough:  runes[start].strikeThrough,
			baselineOffset: runes[start].baselineOffset,
			width:          measured.Width,
			height:         measured.Height,
			ascent:         measured.Ascent,
			descent:        measured.Descent,
			sources:        richRuneSources(runes[start:index]),
		})
		start = index
	}
	return runs
}

func richRuneStyleEqual(a, b richTextRune) bool {
	return a.paint == b.paint &&
		a.background == b.background &&
		a.underline == b.underline &&
		a.strikeThrough == b.strikeThrough &&
		a.baselineOffset == b.baselineOffset
}

func buildRichLine(c Canvas, runes []richTextRune) richTextLine {
	var logical strings.Builder
	for _, rune := range runes {
		logical.WriteRune(rune.text)
	}
	clusters := VisualTextClusters(logical.String())
	runs := make([]richTextRun, 0, len(clusters))
	if len(clusters) == 0 {
		return richTextLine{}
	}
	var group []richTextRune
	var groupRTL bool
	flush := func() {
		if len(group) == 0 {
			return
		}
		var text strings.Builder
		for _, rune := range group {
			text.WriteRune(rune.text)
		}
		value := text.String()
		measured := MeasureTextMetrics(c, value, group[0].paint)
		runs = append(runs, richTextRun{
			text:           value,
			paint:          group[0].paint,
			background:     group[0].background,
			underline:      group[0].underline,
			strikeThrough:  group[0].strikeThrough,
			baselineOffset: group[0].baselineOffset,
			width:          measured.Width,
			height:         measured.Height,
			ascent:         measured.Ascent,
			descent:        measured.Descent,
			sources:        richRuneSources(group),
		})
		group = group[:0]
	}
	for _, cluster := range clusters {
		part := runes[cluster.Start:cluster.End]
		if len(part) == 0 {
			continue
		}
		canExtend := len(group) > 0 && groupRTL == cluster.RightToLeft &&
			richRuneStyleEqual(group[0], part[0])
		if !canExtend {
			flush()
			groupRTL = cluster.RightToLeft
		}
		if cluster.RightToLeft {
			group = append(append([]richTextRune(nil), part...), group...)
		} else {
			group = append(group, part...)
		}
	}
	flush()
	line := richTextLine{runs: runs}
	for index, run := range runs {
		if index > 0 {
			line.width += runs[index-1].paint.LetterSpacing
		}
		line.width += run.width
		line.ascent = max(line.ascent, run.ascent+run.baselineOffset)
		line.descent = max(line.descent, run.descent-run.baselineOffset)
		line.text += run.text
	}
	line.height = line.ascent + line.descent
	return line
}

func richRunesFromLine(line richTextLine) []richTextRune {
	var runes []richTextRune
	for _, run := range line.runs {
		for index, r := range []rune(run.text) {
			source := -1
			if index < len(run.sources) {
				source = run.sources[index]
			}
			runes = append(runes, richTextRune{
				text:           r,
				source:         source,
				paint:          run.paint,
				background:     run.background,
				underline:      run.underline,
				strikeThrough:  run.strikeThrough,
				baselineOffset: run.baselineOffset,
			})
		}
	}
	return runes
}

func richRuneSources(runes []richTextRune) []int {
	sources := make([]int, len(runes))
	for index, rune := range runes {
		sources[index] = rune.source
	}
	return sources
}

func ellipsizeRichRunes(
	c Canvas,
	runes []richTextRune,
	limit float32,
	fallback Paint,
	force bool,
) []richTextRune {
	ellipsisStyle := richTextRune{text: '…', source: -1, paint: fallback}
	if len(runes) > 0 {
		ellipsisStyle = runes[len(runes)-1]
		ellipsisStyle.text = '…'
		ellipsisStyle.source = -1
	}
	if limit <= 0 {
		if force {
			return append(runes, ellipsisStyle)
		}
		return runes
	}
	full := append(append([]richTextRune(nil), runes...), ellipsisStyle)
	if richWidth(c, full) <= limit {
		if force || richWidth(c, runes) > limit {
			return full
		}
		return runes
	}
	low, high := 0, len(runes)
	best := 0
	for low <= high {
		middle := low + (high-low)/2
		candidate := append(append([]richTextRune(nil), runes[:middle]...), ellipsisStyle)
		if richWidth(c, candidate) <= limit {
			best = middle
			low = middle + 1
		} else {
			high = middle - 1
		}
	}
	return append(append([]richTextRune(nil), runes[:best]...), ellipsisStyle)
}

func (t *TextView) drawRichText(
	v *View,
	c Canvas,
	bounds Rect,
	layout richTextLayout,
	config textLayoutConfig,
) {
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
		switch t.textAlign {
		case Center:
			anchor = bounds.Left + available/2
		case End:
			anchor = bounds.Left + available
		}
		cursor := AlignedTextX(anchor, line.width, t.textAlign)
		lineTop := top + float32(index)*layout.lineHeight
		lineAscent := line.ascent
		lineDescent := line.descent
		if line.height <= 0 {
			lineAscent = layout.lineHeight * 0.8
			lineDescent = layout.lineHeight - lineAscent
		}
		leading := max(layout.lineHeight-line.height, 0) / 2
		commonBaseline := lineTop + leading + lineAscent
		selectionLine := buildRichSelectionLine(
			c, line, cursor, lineTop, layout.lineHeight,
			commonBaseline, lineAscent, lineDescent,
		)
		selectionLines = append(selectionLines, selectionLine)
		backgroundCursor := cursor
		for runIndex, run := range line.runs {
			if runIndex > 0 {
				backgroundCursor += line.runs[runIndex-1].paint.LetterSpacing
			}
			if run.background.A != 0 {
				c.DrawRect(Rect{
					Left: backgroundCursor, Top: lineTop,
					Right: backgroundCursor + run.width, Bottom: lineTop + layout.lineHeight,
				}, Paint{Color: run.background})
			}
			backgroundCursor += run.width
		}
		drawSelectionCells(v, c, selectionLine, selectionStart, selectionEnd)
		for runIndex, run := range line.runs {
			if runIndex > 0 {
				cursor += line.runs[runIndex-1].paint.LetterSpacing
			}
			baseline := commonBaseline + run.baselineOffset
			for _, shadow := range config.shadows {
				shadowPaint := run.paint
				shadowPaint.Align = Start
				shadowPaint.Color = shadow.Color.Alpha(v.effectiveAlpha())
				drawTextShadow(
					c,
					run.text,
					cursor,
					baseline,
					Rect{
						Left: cursor, Top: lineTop,
						Right: cursor + run.width, Bottom: lineTop + layout.lineHeight,
					},
					shadowPaint,
					shadow,
				)
			}
			paint := run.paint
			paint.Align = Start
			c.DrawText(run.text, cursor, baseline, paint)
			thickness := max(paint.TextSize/14, 1)
			if run.strikeThrough {
				y := baseline - run.height*0.3
				c.DrawRect(Rect{
					Left: cursor, Top: y,
					Right: cursor + run.width, Bottom: y + thickness,
				}, Paint{Color: paint.Color})
			}
			if run.underline {
				y := baseline + max(run.height*0.08, 1)
				c.DrawRect(Rect{
					Left: cursor, Top: y,
					Right: cursor + run.width, Bottom: y + thickness,
				}, Paint{Color: paint.Color})
			}
			cursor += run.width
		}
	}
	t.setSelectionLines(selectionLines)
}

func buildRichSelectionLine(
	c Canvas,
	line richTextLine,
	lineLeft, top, height, baseline, ascent, descent float32,
) textSelectionLine {
	offsets := []float32{0}
	sources := make([]int, 0)
	directions := make([]bool, 0)
	glyphs := make([]textGlyphGeometry, 0)
	fonts := make([]TextFontRun, 0)
	cursor := float32(0)
	for runIndex, run := range line.runs {
		if runIndex > 0 {
			cursor += line.runs[runIndex-1].paint.LetterSpacing
			offsets[len(offsets)-1] = cursor
		}
		for clusterIndex, cluster := range VisualTextClusters(run.text) {
			if clusterIndex > 0 {
				cursor += run.paint.LetterSpacing
				offsets[len(offsets)-1] = cursor
			}
			indices := make([]int, 0, cluster.End-cluster.Start)
			for index := cluster.Start; index < cluster.End; index++ {
				indices = append(indices, index)
			}
			if cluster.RightToLeft {
				for left, right := 0, len(indices)-1; left < right; left, right = left+1, right-1 {
					indices[left], indices[right] = indices[right], indices[left]
				}
			}
			width := c.MeasureText(cluster.Text, run.paint).Width
			part := width
			if len(indices) > 0 {
				part /= float32(len(indices))
			}
			for _, index := range indices {
				left := cursor
				cursor += part
				offsets = append(offsets, cursor)
				source := -1
				if index < len(run.sources) {
					source = run.sources[index]
				}
				sources = append(sources, source)
				directions = append(directions, cluster.RightToLeft)
				glyphs = append(glyphs, textGlyphGeometry{
					source: source, left: left, right: cursor,
					rightToLeft: cluster.RightToLeft,
				})
			}
		}
		fonts = append(fonts, InspectTextFontRuns(c, run.text, run.paint)...)
		// The cluster loop already advanced cursor by the run width.
	}
	return textSelectionLine{
		left: lineLeft, top: top, bottom: top + height,
		baseline: baseline, ascent: ascent, descent: descent,
		text:    line.text,
		offsets: offsets, sources: sources, directions: directions,
		glyphs: glyphs, fonts: fonts,
	}
}

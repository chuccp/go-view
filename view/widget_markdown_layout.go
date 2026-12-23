package view

import (
	"math"
	"strconv"
	"unicode/utf8"
)

func (m *MarkdownView) runeWidth(v *View, c Canvas, r rune, style markdownTextStyle) float32 {
	if c == nil {
		return 0
	}
	return m.runeWidthPainted(c, r, markdownPaint(v, style))
}

func (m *MarkdownView) runeWidthPainted(c Canvas, r rune, paint Paint) float32 {
	if c == nil {
		return 0
	}
	if r >= 0 && r < 128 {
		if m.asciiGen == 0 || m.asciiPaint != paint {
			m.asciiPaint = paint
			m.asciiGen++
			if m.asciiGen == 0 {
				m.asciiSeen = [128]uint32{}
				m.asciiGen = 1
			}
		}
		if m.asciiSeen[r] == m.asciiGen {
			return m.asciiWidths[r]
		}
		width := c.MeasureText(string(r), paint).Width
		m.asciiSeen[r] = m.asciiGen
		m.asciiWidths[r] = width
		return width
	}
	key := markdownRuneWidthKey{r: r, paint: paint}
	if width, ok := m.runeWidths[key]; ok {
		return width
	}
	width := c.MeasureText(string(r), paint).Width
	if m.runeWidths == nil {
		m.runeWidths = make(map[markdownRuneWidthKey]float32)
	}
	m.runeWidths[key] = width
	return width
}

func (m *MarkdownView) inlineRunes(block *markdownBlock, style markdownTextStyle) []markdownRune {
	if !block.inlineReady {
		block.inline = parseMarkdownInline(block.text, style, "")
		block.inlineReady = true
	}
	return block.inline
}

func (m *MarkdownView) desiredMarkdownWidth(v *View, c Canvas) float32 {
	if c == nil || len(m.blocks) == 0 {
		return 320
	}
	width := float32(160)
	for i := range m.blocks {
		block := &m.blocks[i]
		for _, line := range block.code {
			for _, r := range line {
				width = max(width, m.runeWidth(v, c, r, markdownTextStyle{
					scale: 1,
					mono:  true,
				}))
			}
		}
		style := markdownTextStyle{scale: 1}
		if block.kind == markdownHeading {
			style = markdownTextStyle{
				format: RichTextStyle{Bold: true},
				scale:  max(1.15, 1.75-float32(block.level-1)*0.12),
			}
		} else if block.kind == markdownQuote {
			style = markdownTextStyle{format: RichTextStyle{Italic: true}, scale: 1}
		}
		for _, r := range m.inlineRunes(block, style) {
			width = max(width, m.runeWidth(v, c, r.r, r.style))
		}
	}
	return min(width, 960)
}

func (m *MarkdownView) layout(v *View, c Canvas, width float32) {
	if !m.layoutDirty {
		if cached, ok := m.cachedMarkdownLayout(width); ok {
			m.lines = cached.lines
			m.linkBoxes = cached.linkBoxes
			m.layoutWidth = width
			m.layoutHeight = cached.height
			return
		}
	}
	// Cached layouts are immutable and may still be referenced by another
	// width. Always build a miss in fresh backing storage.
	m.lines = nil
	m.linkBoxes = nil
	m.layoutWidth = width
	m.layoutMin = 0
	m.layoutMax = float32(math.Inf(1))
	y := float32(0)
	baseSize := v.resolvedFontSize()
	for i := range m.blocks {
		block := &m.blocks[i]
		before := baseSize * 0.55
		if block.kind == markdownHeading {
			before = baseSize * (0.75 + float32(block.level)*0.1)
		}
		if len(m.lines) > 0 {
			y += before
		}
		switch block.kind {
		case markdownRule:
			m.lines = append(m.lines, markdownLine{top: y, height: 12, rule: true})
			y += 12
		case markdownCode:
			for _, source := range block.code {
				line := markdownLine{top: y, height: baseSize * 1.55, code: true}
				if source != "" {
					style := markdownTextStyle{scale: 1, mono: true}
					p := markdownPaint(v, style)
					line.runs = []markdownLineRun{{
						text:  source,
						style: style,
						x:     baseSize * 0.7,
						width: c.MeasureText(source, p).Width,
					}}
				}
				m.lines = append(m.lines, line)
				y += line.height
			}
		case markdownHeading:
			style := markdownTextStyle{
				format: RichTextStyle{Bold: true},
				scale:  max(1.15, 1.75-float32(block.level-1)*0.12),
			}
			runes := m.inlineRunes(block, style)
			y = m.layoutWrapped(v, c, y, width, 0, nil, runes, false, false)
		case markdownQuote:
			style := markdownTextStyle{format: RichTextStyle{Italic: true}, scale: 1}
			runes := m.inlineRunes(block, style)
			prefix := []markdownRune{{r: '│', style: style}, {r: ' ', style: style}}
			y = m.layoutWrapped(v, c, y, width, baseSize*1.4, prefix, runes, true, false)
		case markdownList:
			marker := "• "
			if block.ordered {
				marker = strconv.Itoa(block.number) + ". "
			}
			style := markdownTextStyle{scale: 1}
			prefix := make([]markdownRune, 0, len(marker))
			for _, r := range marker {
				prefix = append(prefix, markdownRune{r: r, style: style})
			}
			runes := m.inlineRunes(block, style)
			indent := c.MeasureText(marker, markdownPaint(v, style)).Width
			y = m.layoutWrapped(v, c, y, width, indent, prefix, runes, false, false)
		default:
			style := markdownTextStyle{scale: 1}
			runes := m.inlineRunes(block, style)
			y = m.layoutWrapped(v, c, y, width, 0, nil, runes, false, false)
		}
	}
	m.layoutHeight = y
	m.layoutDirty = false
	m.layoutBuilds++
	m.cacheLayout(width)
}

func (m *MarkdownView) cacheLayout(width float32) {
	cost := len(m.source)*2 + len(m.lines)*96
	if cost <= 0 || cost > maxMarkdownLayoutCacheBytes {
		return
	}
	if m.layoutCache == nil {
		m.layoutCache = make(map[float32]markdownLayoutCacheEntry)
	}
	if cached, exists := m.layoutCache[width]; exists {
		m.layoutBytes -= cached.bytes
	} else {
		for len(m.layoutOrder) >= maxMarkdownLayoutCacheEntries ||
			(m.layoutBytes > 0 && m.layoutBytes+cost > maxMarkdownLayoutCacheBytes) {
			evictedWidth := m.layoutOrder[0]
			m.layoutOrder = m.layoutOrder[1:]
			m.layoutBytes -= m.layoutCache[evictedWidth].bytes
			delete(m.layoutCache, evictedWidth)
		}
		m.layoutOrder = append(m.layoutOrder, width)
	}
	m.layoutCache[width] = markdownLayoutCacheEntry{
		lines:     m.lines,
		linkBoxes: m.linkBoxes,
		height:    m.layoutHeight,
		minWidth:  m.layoutMin,
		maxWidth:  m.layoutMax,
		bytes:     cost,
	}
	m.layoutBytes += cost
}

func (m *MarkdownView) cachedMarkdownLayout(width float32) (markdownLayoutCacheEntry, bool) {
	if cached, ok := m.layoutCache[width]; ok {
		return cached, true
	}
	for i := len(m.layoutOrder) - 1; i >= 0; i-- {
		cached, ok := m.layoutCache[m.layoutOrder[i]]
		if !ok {
			continue
		}
		if width >= cached.minWidth && width < cached.maxWidth {
			return cached, true
		}
	}
	return markdownLayoutCacheEntry{}, false
}

func (m *MarkdownView) layoutWrapped(
	v *View,
	c Canvas,
	y, width, continuation float32,
	prefix []markdownRune,
	runes []markdownRune,
	quote, code bool,
) float32 {
	builder := &markdownWrapBuilder{
		m:            m,
		v:            v,
		c:            c,
		y:            y,
		width:        width,
		continuation: continuation,
		height:       max(v.resolvedFontSize()*1.55, 18),
		prefix:       prefix,
		runes:        runes,
		quote:        quote,
		code:         code,
	}
	builder.line = markdownLine{top: y, height: builder.height, quote: quote, code: code}
	builder.measureWidths()
	return builder.wrap()
}

type markdownWrapBuilder struct {
	m             *MarkdownView
	v             *View
	c             Canvas
	y             float32
	width         float32
	continuation  float32
	height        float32
	prefix        []markdownRune
	runes         []markdownRune
	quote         bool
	code          bool
	line          markdownLine
	x             float32
	hasText       bool
	pendingSpace  bool
	spaceRune     markdownRune
	lastStyle     markdownTextStyle
	lastPaint     Paint
	haveLastStyle bool
	widths        []float32
}

func (b *markdownWrapBuilder) measureRune(sample markdownRune) float32 {
	if !b.haveLastStyle || sample.style != b.lastStyle {
		b.lastStyle = sample.style
		b.lastPaint = markdownPaint(b.v, sample.style)
		b.haveLastStyle = true
	}
	return b.m.runeWidthPainted(b.c, sample.r, b.lastPaint)
}

func (b *markdownWrapBuilder) measureWidths() {
	if cap(b.m.widthScratch) < len(b.runes) {
		b.m.widthScratch = make([]float32, len(b.runes))
	}
	b.widths = b.m.widthScratch[:len(b.runes)]
	for i := range b.runes {
		b.widths[i] = b.measureRune(b.runes[i])
	}
}

func (b *markdownWrapBuilder) appendPrefix() {
	if len(b.prefix) == 0 {
		return
	}
	for _, r := range b.prefix {
		w := b.measureRune(r)
		appendMarkdownRun(&b.line, r, b.x, w)
		b.x += w
	}
	b.prefix = nil
}

func (b *markdownWrapBuilder) appendLine() {
	b.m.appendMarkdownLine(b.line)
	b.y += b.height
	b.x = b.continuation
	b.hasText = false
	b.line = markdownLine{top: b.y, height: b.height, quote: b.quote, code: b.code}
}

func (b *markdownWrapBuilder) appendRune(sample markdownRune, runeWidth float32) {
	appendMarkdownRun(&b.line, sample, b.x, runeWidth)
	b.x += runeWidth
	b.hasText = true
}

func (b *markdownWrapBuilder) appendWord(start, end int) {
	if start >= end {
		return
	}
	b.appendPrefix()
	wordWidth := float32(0)
	for i := start; i < end; i++ {
		wordWidth += b.widths[i]
	}
	spaceWidth := float32(0)
	if b.pendingSpace && b.hasText {
		b.spaceRune = b.runes[start-1]
		spaceWidth = b.measureRune(b.spaceRune)
	}
	if b.hasText && b.x+spaceWidth+wordWidth > b.width {
		b.m.layoutMax = min(b.m.layoutMax, b.x+spaceWidth+wordWidth)
		b.pendingSpace = false
		spaceWidth = 0
		b.appendLine()
	}
	if spaceWidth > 0 {
		b.appendRune(b.spaceRune, spaceWidth)
	}
	if b.x+wordWidth <= b.width {
		for i := start; i < end; i++ {
			runeWidth := b.widths[i]
			appendMarkdownRun(&b.line, b.runes[i], b.x, runeWidth)
			b.x += runeWidth
		}
		b.hasText = true
		b.pendingSpace = false
		return
	}
	// A single word wider than the available line still needs a
	// character fallback, as CJK text and URLs do.
	for i := start; i < end; i++ {
		runeWidth := b.widths[i]
		if (b.hasText || len(b.line.runs) > 0) && b.x+runeWidth > b.width {
			b.m.layoutMax = min(b.m.layoutMax, b.x+runeWidth)
			b.appendLine()
		}
		b.appendRune(b.runes[i], runeWidth)
	}
	b.pendingSpace = false
}

func (b *markdownWrapBuilder) wrap() float32 {
	for i := 0; i < len(b.runes); {
		if b.runes[i].r == '\n' {
			b.appendLine()
			b.pendingSpace = false
			i++
			continue
		}
		if b.runes[i].r == ' ' || b.runes[i].r == '\t' || b.runes[i].r == '\r' {
			if b.hasText {
				b.pendingSpace = true
				b.spaceRune = b.runes[i]
			}
			i++
			continue
		}
		start := i
		for i < len(b.runes) {
			r := b.runes[i].r
			if r == '\n' || r == ' ' || r == '\t' || r == '\r' {
				break
			}
			i++
		}
		b.appendWord(start, i)
	}
	if len(b.prefix) > 0 || b.hasText {
		b.appendPrefix()
		b.m.appendMarkdownLine(b.line)
		b.y += b.height
	}
	return b.y
}

func (m *MarkdownView) appendMarkdownLine(line markdownLine) {
	if line.runs == nil {
		line.runs = []markdownLineRun{}
	}
	var usedWidth float32
	for i := range line.runs {
		run := &line.runs[i]
		if len(run.bytes) > 0 {
			run.text = string(run.bytes)
			run.bytes = nil
		}
		usedWidth = max(usedWidth, run.x+run.width)
		if run.style.link == "" {
			continue
		}
		m.linkBoxes = append(m.linkBoxes, markdownLinkBox{
			rect: Rect{
				Left:   run.x,
				Top:    line.top,
				Right:  run.x + run.width,
				Bottom: line.top + line.height,
			},
			text: run.text,
			url:  run.style.link,
		})
	}
	m.layoutMin = max(m.layoutMin, usedWidth)
	m.lines = append(m.lines, line)
}

func appendMarkdownRun(line *markdownLine, sample markdownRune, x, width float32) {
	if len(line.runs) > 0 {
		last := &line.runs[len(line.runs)-1]
		if last.style == sample.style && nearf(last.x+last.width, x) {
			if sample.r >= 0 && sample.r < 128 {
				last.bytes = append(last.bytes, byte(sample.r))
			} else {
				last.bytes = utf8.AppendRune(last.bytes, sample.r)
			}
			last.width += width
			return
		}
	}
	line.runs = append(line.runs, markdownLineRun{
		bytes: appendMarkdownRune(nil, sample.r),
		style: sample.style,
		x:     x,
		width: width,
	})
}

func appendMarkdownRune(dst []byte, r rune) []byte {
	if r >= 0 && r < 128 {
		return append(dst, byte(r))
	}
	return utf8.AppendRune(dst, r)
}

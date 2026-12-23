package view

import (
	"encoding/binary"
	"math"
	"reflect"
)

// TextLayoutCacheStats describes paragraph reuse for the most recent layout.
type TextLayoutCacheStats struct {
	Paragraphs int
	Reused     int
}

type textPaintKey struct {
	textSize      float32
	bold          bool
	fontWeight    int
	fontFamily    string
	fontFamilies  *FontFamilySet
	italic        bool
	monospace     bool
	letterSpacing float32
	align         Align
}

type textParagraphKey struct {
	canvas     reflect.Type
	scale      float32
	text       string
	wrap       TextWrapMode
	transform  TextTransformMode
	whitespace TextWhitespaceMode
	limit      float32
	paint      textPaintKey
}

type textLineHeightKey struct {
	canvas         reflect.Type
	scale          float32
	paint          textPaintKey
	fixedHeight    float32
	heightMultiple float32
}

type richParagraphKey struct {
	canvas    reflect.Type
	scale     float32
	wrap      TextWrapMode
	limit     float32
	signature string
}

func textPaintCacheKey(paint Paint) textPaintKey {
	return textPaintKey{
		textSize:      paint.TextSize,
		bold:          paint.Bold,
		fontWeight:    paint.FontWeight,
		fontFamily:    paint.FontFamily,
		fontFamilies:  paint.FontFamilies,
		italic:        paint.Italic,
		monospace:     paint.Monospace,
		letterSpacing: paint.LetterSpacing,
		align:         paint.Align,
	}
}

func layoutCanvasIdentity(canvas Canvas) reflect.Type {
	if canvas == nil {
		return nil
	}
	return reflect.TypeOf(canvas)
}

func cloneTextLayoutLines(lines []textLayoutLine) []textLayoutLine {
	cloned := make([]textLayoutLine, len(lines))
	for index, line := range lines {
		cloned[index] = line
		cloned[index].sources = append([]int(nil), line.sources...)
	}
	return cloned
}

func newRichParagraphKey(
	canvas reflect.Type,
	scale float32,
	base Paint,
	runes []richTextRune,
	wrap TextWrapMode,
	limit float32,
) richParagraphKey {
	buffer := make([]byte, 0, 64+len(runes)*32)
	buffer = appendTextPaintKeyValue(buffer, textPaintCacheKey(base))
	buffer = appendUint32(buffer, uint32(len(runes)))
	for _, rune := range runes {
		buffer = appendUint32(buffer, uint32(rune.text))
		buffer = appendTextPaintKeyValue(buffer, textPaintCacheKey(rune.paint))
		buffer = appendColor(buffer, rune.background)
		buffer = appendBool(buffer, rune.underline)
		buffer = appendBool(buffer, rune.strikeThrough)
		buffer = appendUint32(buffer, math.Float32bits(rune.baselineOffset))
	}
	return richParagraphKey{
		canvas: canvas, scale: scale, wrap: wrap, limit: limit,
		signature: string(buffer),
	}
}

func appendTextPaintKeyValue(buffer []byte, key textPaintKey) []byte {
	buffer = appendUint32(buffer, math.Float32bits(key.textSize))
	buffer = appendBool(buffer, key.bold)
	buffer = appendUint32(buffer, uint32(key.fontWeight))
	buffer = appendString(buffer, key.fontFamily)
	if key.fontFamilies == nil {
		buffer = appendUint32(buffer, 0)
	} else {
		buffer = appendUint32(buffer, uint32(key.fontFamilies.Len()))
		for index := 0; index < key.fontFamilies.Len(); index++ {
			buffer = appendString(buffer, key.fontFamilies.At(index))
		}
	}
	buffer = appendBool(buffer, key.italic)
	buffer = appendBool(buffer, key.monospace)
	buffer = appendUint32(buffer, math.Float32bits(key.letterSpacing))
	buffer = appendUint32(buffer, uint32(key.align))
	return buffer
}

func appendColor(buffer []byte, color Color) []byte {
	return append(buffer, color.R, color.G, color.B, color.A)
}

func appendBool(buffer []byte, value bool) []byte {
	if value {
		return append(buffer, 1)
	}
	return append(buffer, 0)
}

func appendUint32(buffer []byte, value uint32) []byte {
	var encoded [4]byte
	binary.LittleEndian.PutUint32(encoded[:], value)
	return append(buffer, encoded[:]...)
}

func appendString(buffer []byte, value string) []byte {
	buffer = appendUint32(buffer, uint32(len(value)))
	return append(buffer, value...)
}

func cloneRichTextLines(lines []richTextLine) []richTextLine {
	cloned := make([]richTextLine, len(lines))
	for lineIndex, line := range lines {
		cloned[lineIndex] = line
		cloned[lineIndex].runs = make([]richTextRun, len(line.runs))
		for runIndex, run := range line.runs {
			cloned[lineIndex].runs[runIndex] = run
			cloned[lineIndex].runs[runIndex].sources = append([]int(nil), run.sources...)
		}
	}
	return cloned
}

func (t *TextView) layoutCacheSnapshot() (
	map[textParagraphKey][]textLayoutLine,
	map[textLineHeightKey]float32,
) {
	if t == nil {
		return nil, nil
	}
	t.layoutMu.Lock()
	defer t.layoutMu.Unlock()
	return t.paragraphCache, t.lineHeightCache
}

func (t *TextView) commitLayoutCache(
	cache map[textParagraphKey][]textLayoutLine,
	lineHeights map[textLineHeightKey]float32,
	stats TextLayoutCacheStats,
) {
	if t == nil {
		return
	}
	t.layoutMu.Lock()
	t.paragraphCache = cache
	t.lineHeightCache = lineHeights
	t.textCacheStats = stats
	t.layoutMu.Unlock()
}

func (t *TextView) richLayoutCacheSnapshot() map[richParagraphKey][]richTextLine {
	if t == nil {
		return nil
	}
	t.layoutMu.Lock()
	defer t.layoutMu.Unlock()
	return t.richCache
}

func (t *TextView) commitRichLayoutCache(
	cache map[richParagraphKey][]richTextLine,
	stats TextLayoutCacheStats,
) {
	if t == nil {
		return
	}
	t.layoutMu.Lock()
	t.richCache = cache
	t.textCacheStats = stats
	t.layoutMu.Unlock()
}

func (t *TextView) cachedTextLineHeight(
	old map[textLineHeightKey]float32,
	key textLineHeightKey,
) (float32, bool) {
	if key.canvas == nil {
		return 0, false
	}
	height, ok := old[key]
	return height, ok
}

// TextLayoutCacheStats returns paragraph reuse counters for the most recent
// plain-text layout.
func (t *TextView) TextLayoutCacheStats() TextLayoutCacheStats {
	if t == nil {
		return TextLayoutCacheStats{}
	}
	t.layoutMu.Lock()
	defer t.layoutMu.Unlock()
	return t.textCacheStats
}

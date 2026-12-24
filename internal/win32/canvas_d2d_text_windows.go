//go:build windows && (amd64 || arm64)

package win32

import (
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func (c *d2dCanvas) drawGlyphText(text string, x, y float32, font *d2dFont, brush uintptr) bool {
	if unsafe.Sizeof(uintptr(0)) != 8 || len(text) == 0 || len(text) > 64 {
		return false
	}
	var indices [64]uint16
	var advances [64]float32
	var width float32
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b < 0x20 || b > 0x7e {
			return false
		}
		glyph := font.glyphs[b-0x20]
		indices[i] = glyph.index
		advances[i] = glyph.advance
		width += glyph.advance
	}
	baselineX := x
	baselineY := y - font.gdiAscent + font.ascent
	bounds := view.Rect{
		Left:   baselineX,
		Top:    baselineY - font.ascent,
		Right:  baselineX + width,
		Bottom: baselineY + font.descent,
	}
	if font.italic {
		bounds.Left--
		bounds.Right++
	}
	if !c.ensureClip(bounds) {
		return true
	}
	point := d2dPointF{x: baselineX, y: baselineY}
	run := d2dGlyphRun{
		fontFace:      font.face,
		fontEmSize:    font.emSize,
		glyphCount:    uint32(len(text)),
		glyphIndices:  &indices[0],
		glyphAdvances: &advances[0],
	}
	callCOM(
		c.target,
		29,
		*(*uintptr)(unsafe.Pointer(&point)),
		uintptr(unsafe.Pointer(&run)),
		brush,
		0, // DWRITE_MEASURING_MODE_NATURAL
	)
	runtime.KeepAlive(indices)
	runtime.KeepAlive(advances)
	runtime.KeepAlive(run)
	return true
}

func (c *d2dCanvas) font(paint view.Paint) *d2dFont {
	if c == nil || c.target == 0 {
		return nil
	}
	key := d2dFontKey{
		size:      paint.TextSize,
		bold:      paint.Bold,
		weight:    effectiveFontWeight(paint),
		family:    paint.FontFamily,
		families:  paint.FontFamilies,
		italic:    paint.Italic,
		monospace: paint.Monospace,
	}
	if font, ok := c.fonts[key]; ok {
		return font
	}
	size := paint.TextSize
	if size <= 0 {
		size = 14
	}
	weight := uint32(effectiveFontWeight(paint))
	style := uint32(0)
	if paint.Italic {
		style = 1
	}
	face := uintptr(0)
	selectedFamily := ""
	for index := 0; index < paint.FontFamilyCount(); index++ {
		familyName := paint.FontFamilyAt(index)
		if familyName == "" {
			continue
		}
		if face = createDWriteFontFace(familyName, weight, style); face != 0 {
			selectedFamily = familyName
			break
		}
	}
	if face == 0 {
		defaultFamily := "Segoe UI"
		if paint.Monospace {
			defaultFamily = "Consolas"
		}
		face = createDWriteFontFace(defaultFamily, weight, style)
		selectedFamily = defaultFamily
	}
	if face == 0 {
		c.fonts[key] = nil
		return nil
	}
	var metrics d2dFontMetrics
	callCOM(face, 8, uintptr(unsafe.Pointer(&metrics))) // GetMetrics returns void
	if metrics.designUnitsPerEm == 0 {
		releaseCOM(face)
		c.fonts[key] = nil
		return nil
	}
	em := size / float32(metrics.designUnitsPerEm)
	font := &d2dFont{
		face:      face,
		family:    selectedFamily,
		emSize:    size,
		ascent:    float32(metrics.ascent) * em,
		descent:   float32(metrics.descent) * em,
		gdiAscent: c.measure.textAscent(paint),
		italic:    paint.Italic,
	}
	var codepoints [95]uint32
	var indices [95]uint16
	for i := range codepoints {
		codepoints[i] = uint32(0x20 + i)
	}
	if _, err := comCall(face, 11, uintptr(unsafe.Pointer(&codepoints[0])), uintptr(len(codepoints)), uintptr(unsafe.Pointer(&indices[0]))); err == nil {
		var glyphMetrics [95]d2dGlyphMetrics
		if _, err := comCall(face, 10, uintptr(unsafe.Pointer(&indices[0])), uintptr(len(indices)), uintptr(unsafe.Pointer(&glyphMetrics[0])), 0); err == nil {
			for i := range font.glyphs {
				font.glyphs[i] = d2dGlyph{
					index:   indices[i],
					advance: float32(glyphMetrics[i].advanceWidth) * em,
				}
			}
			font.haveGlyphs = true
		}
	}
	c.fonts[key] = font
	for len(c.fonts) > 64 {
		for oldKey, old := range c.fonts {
			if oldKey == key {
				continue
			}
			if old != nil {
				releaseCOM(old.face)
			}
			delete(c.fonts, oldKey)
			break
		}
	}
	return font
}

func systemFontCollection() uintptr {
	if dwriteFactory == 0 {
		return 0
	}
	dwriteCollectionOnce.Do(func() {
		var collection uintptr
		if _, err := comCall(dwriteFactory, 3, uintptr(unsafe.Pointer(&collection)), 0); err == nil {
			dwriteCollection = collection
		}
	})
	return dwriteCollection
}

func createDWriteFontFace(family string, weight, style uint32) uintptr {
	collection := systemFontCollection()
	if collection == 0 {
		return 0
	}
	name, err := syscall.UTF16FromString(family)
	if err != nil {
		return 0
	}
	var index uint32
	var exists int32
	if _, err := comCall(
		collection,
		5,
		uintptr(unsafe.Pointer(&name[0])),
		uintptr(unsafe.Pointer(&index)),
		uintptr(unsafe.Pointer(&exists)),
	); err != nil || exists == 0 {
		return 0
	}
	var familyObject uintptr
	if _, err := comCall(collection, 4, uintptr(index), uintptr(unsafe.Pointer(&familyObject))); err != nil || familyObject == 0 {
		return 0
	}
	var fontObject uintptr
	_, err = comCall(
		familyObject,
		7,
		uintptr(weight),
		5, // DWRITE_FONT_STRETCH_NORMAL
		uintptr(style),
		uintptr(unsafe.Pointer(&fontObject)),
	)
	runtime.KeepAlive(name)
	releaseCOM(familyObject)
	if err != nil || fontObject == 0 {
		return 0
	}
	var face uintptr
	if _, err := comCall(fontObject, 13, uintptr(unsafe.Pointer(&face))); err != nil {
		releaseCOM(fontObject)
		return 0
	}
	releaseCOM(fontObject)
	return face
}

func d2dFontFamilyCandidates(paint view.Paint) []string {
	candidates := make([]string, 0, paint.FontFamilyCount()+1)
	for index := 0; index < paint.FontFamilyCount(); index++ {
		name := strings.TrimSpace(paint.FontFamilyAt(index))
		if name == "" || slices.Contains(candidates, name) {
			continue
		}
		candidates = append(candidates, name)
	}
	if len(candidates) == 0 {
		defaultFamily := "Segoe UI"
		if paint.Monospace {
			defaultFamily = "Consolas"
		}
		candidates = append(candidates, defaultFamily)
	}
	return candidates
}

func (c *d2dCanvas) textFormat(paint view.Paint) uintptr {
	key := d2dFontKey{
		size:      paint.TextSize,
		bold:      paint.Bold,
		weight:    effectiveFontWeight(paint),
		family:    paint.FontFamily,
		families:  paint.FontFamilies,
		italic:    paint.Italic,
		monospace: paint.Monospace,
	}
	if format := c.textFormats[key]; format != 0 {
		return format
	}
	locale, _ := syscall.UTF16PtrFromString("zh-CN")
	size := paint.TextSize
	if size <= 0 {
		size = 14
	}
	weight := uint32(effectiveFontWeight(paint))
	style := uint32(0)
	if paint.Italic {
		style = 1
	}
	var format uintptr
	// DrawTextLayout cannot use the ASCII glyph-run cache, so this text format is
	// what decides the font for Chinese and other complex-script text. Try the
	// configured family chain just like font() does for ASCII glyph runs.
	for _, familyName := range d2dFontFamilyCandidates(paint) {
		family, _ := syscall.UTF16PtrFromString(familyName)
		result := d2dCreateTextFormatFunc(
			dwriteFactory,
			uintptr(unsafe.Pointer(family)),
			0,
			weight,
			style,
			5,
			size,
			uintptr(unsafe.Pointer(locale)),
			uintptr(unsafe.Pointer(&format)),
		)
		runtime.KeepAlive(family)
		if hresultError(result) == nil && format != 0 {
			break
		}
		if format != 0 {
			releaseCOM(format)
			format = 0
		}
	}
	if format == 0 {
		return 0
	}
	callCOM(format, 3, 0) // leading
	callCOM(format, 4, 0) // near
	callCOM(format, 5, 1) // no wrap
	c.textFormats[key] = format
	for len(c.textFormats) > 64 {
		for oldKey, old := range c.textFormats {
			if oldKey == key {
				continue
			}
			releaseCOM(old)
			delete(c.textFormats, oldKey)
			break
		}
	}
	return format
}

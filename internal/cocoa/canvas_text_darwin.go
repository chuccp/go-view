//go:build darwin

package cocoa

import (
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func createColor(r, g, b, a uint8) uintptr {
	space := cgColorSpaceCreateDeviceRGB()
	if space == 0 {
		return 0
	}
	defer cgColorRelease(space)
	components := [4]float64{
		float64(r) / 255,
		float64(g) / 255,
		float64(b) / 255,
		float64(a) / 255,
	}
	return cgColorCreate(space, unsafe.Pointer(&components[0]))
}

func textStyleObjectsFor(
	paint view.Paint,
	r, g, b, a uint8,
) (uintptr, uintptr) {
	key := textStyleCacheKey{
		size:      paint.TextSize,
		bold:      paint.Bold,
		weight:    paint.FontWeight,
		family:    paint.FontFamily,
		families:  paint.FontFamilies,
		italic:    paint.Italic,
		monospace: paint.Monospace,
		red:       r,
		green:     g,
		blue:      b,
		alpha:     a,
	}
	textStyleCacheMu.Lock()
	defer textStyleCacheMu.Unlock()
	if cached, ok := textStyleCache[key]; ok {
		return cached.font, cached.attributes
	}
	font := textStyleFont(paint)
	if font == 0 {
		return 0, 0
	}
	color := createColor(r, g, b, a)
	if color == 0 {
		cfRelease(font)
		return 0, 0
	}
	attributes := textStyleAttributes(font, color)
	if attributes == 0 {
		return 0, 0
	}
	textStyleCache[key] = textStyleObjects{font: font, attributes: attributes}
	return font, attributes
}

func textStyleFont(
	paint view.Paint,
) uintptr {
	size := paint.TextSize
	if size <= 0 {
		size = 12
	}
	bold, italic := paint.Bold, paint.Italic
	fontSize := float64(size)
	var font uintptr
	bold = bold || paint.FontWeight >= 600
	for index := 0; index < paint.FontFamilyCount(); index++ {
		family := paint.FontFamilyAt(index)
		if family == "" {
			continue
		}
		nameRef := createCFStringDirect(family)
		if nameRef != 0 {
			font = ctFontCreateWithName(nameRef, fontSize, nil)
			cfRelease(nameRef)
		}
		if font != 0 && (bold || italic) {
			var traits uint32
			if bold {
				traits |= 1 << 1
			}
			if italic {
				traits |= 1 << 0
			}
			styled := ctFontCreateCopyWithSymbolicTraits(font, fontSize, nil, traits, traits)
			if styled != 0 {
				cfRelease(font)
				font = styled
			}
		}
		if font != 0 {
			return font
		}
	}
	if paint.Monospace {
		name := "Menlo-Regular"
		switch {
		case bold && italic:
			name = "Menlo-BoldItalic"
		case bold:
			name = "Menlo-Bold"
		case italic:
			name = "Menlo-Italic"
		}
		nameBytes := append([]byte(name), 0)
		nameRef := cfStringCreateWithCString(0, unsafe.Pointer(&nameBytes[0]), cfStringEncodingUTF8)
		if nameRef != 0 {
			font = ctFontCreateWithName(nameRef, fontSize, nil)
			cfRelease(nameRef)
		}
		return font
	}
	fontType := ctFontUIFontSystem
	if bold {
		fontType = ctFontUIFontEmphasizedSystem
	}
	font = ctFontCreateUIFontForLanguage(fontType, fontSize, 0)
	if italic && font != 0 {
		const italicTrait uint32 = 1 << 0
		italicFont := ctFontCreateCopyWithSymbolicTraits(font, fontSize, nil, italicTrait, italicTrait)
		if italicFont != 0 {
			cfRelease(font)
			font = italicFont
		}
	}
	return font
}

func textStyleAttributes(font, color uintptr) uintptr {
	fontKeyBytes := append([]byte("NSFont"), 0)
	colorKeyBytes := append([]byte("NSColor"), 0)
	fontKey := cfStringCreateWithCString(0, unsafe.Pointer(&fontKeyBytes[0]), cfStringEncodingUTF8)
	colorKey := cfStringCreateWithCString(0, unsafe.Pointer(&colorKeyBytes[0]), cfStringEncodingUTF8)
	if fontKey == 0 || colorKey == 0 {
		if fontKey != 0 {
			cfRelease(fontKey)
		}
		if colorKey != 0 {
			cfRelease(colorKey)
		}
		cgColorRelease(color)
		cfRelease(font)
		return 0
	}
	keys := [2]uintptr{fontKey, colorKey}
	values := [2]uintptr{font, color}
	attributes := cfDictionaryCreate(
		0,
		unsafe.Pointer(&keys[0]),
		unsafe.Pointer(&values[0]),
		2,
		typeDictionaryKeyCallbacks,
		typeDictionaryValueCallbacks,
	)
	cfRelease(fontKey)
	cfRelease(colorKey)
	cgColorRelease(color)
	if attributes == 0 {
		cfRelease(font)
		return 0
	}
	return attributes
}

func createTextLine(text string, size float32, bold, italic, monospace bool, r, g, b, a uint8) uintptr {
	return createStyledTextLine(text, view.Paint{
		TextSize:  size,
		Bold:      bold,
		Italic:    italic,
		Monospace: monospace,
	}, r, g, b, a)
}

func createStyledTextLine(text string, p view.Paint, r, g, b, a uint8) uintptr {
	if text == "" {
		return 0
	}
	stringRef := createCFStringDirect(text)
	if stringRef == 0 {
		return 0
	}
	defer releaseCFDirect(stringRef)
	_, attributes := textStyleObjectsFor(
		p,
		r, g, b, a,
	)
	if attributes == 0 {
		return 0
	}
	attributed := createAttributedStringDirect(stringRef, attributes)
	if attributed == 0 {
		return 0
	}
	defer releaseCFDirect(attributed)
	return createTextLineDirect(attributed)
}

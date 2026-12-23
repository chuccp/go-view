//go:build darwin

package cocoa

import (
	"fmt"
	"math"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego"
)

type cfRange struct {
	_        structs.HostLayout
	Location int64
	Length   int64
}

type shapedGlyph struct {
	id       uint16
	font     uintptr
	fontName string
	x        float32
	y        float32
}

type glyphScratch struct {
	ids       []uint16
	positions []cgPoint
	shaped    []shapedGlyph
	fontNames map[uintptr]string
}

var (
	glyphRuntimeOnce     sync.Once
	glyphRuntimeErr      error
	cfReleaseAddr        uintptr
	cfStringAddr         uintptr
	cfAttributedAddr     uintptr
	cfDictionaryAddr     uintptr
	cfStringCStringAddr  uintptr
	cfArrayCountAddr     uintptr
	cfArrayValueAddr     uintptr
	ctLineAddr           uintptr
	ctLineRunsAddr       uintptr
	ctRunCountAddr       uintptr
	ctRunAttrsAddr       uintptr
	ctRunGlyphsAddr      uintptr
	ctRunPositionsAddr   uintptr
	ctFontPostScriptAddr uintptr
	ctFontDrawAddr       uintptr
	fontAttributeKey     uintptr

	cfArrayGetCount                func(uintptr) int64
	cfArrayGetValueAtIndex         func(uintptr, int64) uintptr
	cfDictionaryGetValue           func(uintptr, uintptr) uintptr
	cfStringGetCString             func(uintptr, unsafe.Pointer, int64, uint32) bool
	ctFontCopyPostScriptName       func(uintptr) uintptr
	ctLineGetGlyphRuns             func(uintptr) uintptr
	ctRunGetGlyphCount             func(uintptr) int64
	ctRunGetAttributes             func(uintptr) uintptr
	ctRunGetGlyphs                 func(uintptr, cfRange, unsafe.Pointer)
	ctRunGetPositions              func(uintptr, cfRange, unsafe.Pointer)
	ctRunGetStringIndices          func(uintptr, cfRange, unsafe.Pointer)
	ctFontGetBoundingRectsForGlyph func(uintptr, uint32, unsafe.Pointer, unsafe.Pointer, int64)
	ctFontDrawGlyphs               func(uintptr, unsafe.Pointer, unsafe.Pointer, int64, uintptr)
)

func loadGlyphRuntime() error {
	glyphRuntimeOnce.Do(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				glyphRuntimeErr = fmt.Errorf("cocoa: load CoreText glyph API: %v", recovered)
			}
		}()
		purego.RegisterLibFunc(&cfArrayGetCount, coreFoundationLib, "CFArrayGetCount")
		purego.RegisterLibFunc(&cfArrayGetValueAtIndex, coreFoundationLib, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&cfDictionaryGetValue, coreFoundationLib, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&cfStringGetCString, coreFoundationLib, "CFStringGetCString")
		purego.RegisterLibFunc(&ctFontCopyPostScriptName, coreTextLib, "CTFontCopyPostScriptName")
		purego.RegisterLibFunc(&ctLineGetGlyphRuns, coreTextLib, "CTLineGetGlyphRuns")
		purego.RegisterLibFunc(&ctRunGetGlyphCount, coreTextLib, "CTRunGetGlyphCount")
		purego.RegisterLibFunc(&ctRunGetAttributes, coreTextLib, "CTRunGetAttributes")
		purego.RegisterLibFunc(&ctRunGetGlyphs, coreTextLib, "CTRunGetGlyphs")
		purego.RegisterLibFunc(&ctRunGetPositions, coreTextLib, "CTRunGetPositions")
		purego.RegisterLibFunc(&ctRunGetStringIndices, coreTextLib, "CTRunGetStringIndices")
		purego.RegisterLibFunc(&ctFontGetBoundingRectsForGlyph, coreTextLib, "CTFontGetBoundingRectsForGlyphs")
		purego.RegisterLibFunc(&ctFontDrawGlyphs, coreTextLib, "CTFontDrawGlyphs")
		symbol := func(lib uintptr, name string) uintptr {
			value, err := purego.Dlsym(lib, name)
			if err == nil {
				return value
			}
			return 0
		}
		cfReleaseAddr = symbol(coreFoundationLib, "CFRelease")
		cfStringAddr = symbol(coreFoundationLib, "CFStringCreateWithCString")
		cfAttributedAddr = symbol(coreFoundationLib, "CFAttributedStringCreate")
		cfDictionaryAddr = symbol(coreFoundationLib, "CFDictionaryGetValue")
		cfStringCStringAddr = symbol(coreFoundationLib, "CFStringGetCString")
		cfArrayCountAddr = symbol(coreFoundationLib, "CFArrayGetCount")
		cfArrayValueAddr = symbol(coreFoundationLib, "CFArrayGetValueAtIndex")
		ctLineAddr = symbol(coreTextLib, "CTLineCreateWithAttributedString")
		ctLineRunsAddr = symbol(coreTextLib, "CTLineGetGlyphRuns")
		ctRunCountAddr = symbol(coreTextLib, "CTRunGetGlyphCount")
		ctRunAttrsAddr = symbol(coreTextLib, "CTRunGetAttributes")
		ctRunGlyphsAddr = symbol(coreTextLib, "CTRunGetGlyphs")
		ctRunPositionsAddr = symbol(coreTextLib, "CTRunGetPositions")
		ctFontPostScriptAddr = symbol(coreTextLib, "CTFontCopyPostScriptName")
		ctFontDrawAddr = symbol(coreTextLib, "CTFontDrawGlyphs")
		fontAttributeKey = createCFStringDirect("NSFont")
	})
	return glyphRuntimeErr
}

func releaseCFDirect(value uintptr) {
	if value == 0 {
		return
	}
	if cfReleaseAddr != 0 {
		purego.SyscallN(cfReleaseAddr, value)
		return
	}
	cfRelease(value)
}

func createCFStringDirect(value string) uintptr {
	bytes := append([]byte(value), 0)
	pointer := uintptr(unsafe.Pointer(&bytes[0]))
	if cfStringAddr != 0 {
		result, _, _ := purego.SyscallN(cfStringAddr, 0, pointer, uintptr(cfStringEncodingUTF8))
		runtime.KeepAlive(bytes)
		return result
	}
	result := cfStringCreateWithCString(0, unsafe.Pointer(&bytes[0]), cfStringEncodingUTF8)
	runtime.KeepAlive(bytes)
	return result
}

func createAttributedStringDirect(stringRef, attributes uintptr) uintptr {
	if cfAttributedAddr != 0 {
		result, _, _ := purego.SyscallN(cfAttributedAddr, 0, stringRef, attributes)
		return result
	}
	return cfAttributedStringCreate(0, stringRef, attributes)
}

func createTextLineDirect(attributed uintptr) uintptr {
	if ctLineAddr != 0 {
		result, _, _ := purego.SyscallN(ctLineAddr, attributed)
		return result
	}
	return ctLineCreateWithAttributedString(attributed)
}

func glyphRunsDirect(line uintptr) uintptr {
	if ctLineRunsAddr != 0 {
		result, _, _ := purego.SyscallN(ctLineRunsAddr, line)
		return result
	}
	return ctLineGetGlyphRuns(line)
}

func arrayCountDirect(array uintptr) int64 {
	if cfArrayCountAddr != 0 {
		result, _, _ := purego.SyscallN(cfArrayCountAddr, array)
		return int64(result)
	}
	return cfArrayGetCount(array)
}

func arrayValueDirect(array uintptr, index int64) uintptr {
	if cfArrayValueAddr != 0 {
		result, _, _ := purego.SyscallN(cfArrayValueAddr, array, uintptr(index))
		return result
	}
	return cfArrayGetValueAtIndex(array, index)
}

func runCountDirect(run uintptr) int64 {
	if ctRunCountAddr != 0 {
		result, _, _ := purego.SyscallN(ctRunCountAddr, run)
		return int64(result)
	}
	return ctRunGetGlyphCount(run)
}

func runAttributesDirect(run uintptr) uintptr {
	if ctRunAttrsAddr != 0 {
		result, _, _ := purego.SyscallN(ctRunAttrsAddr, run)
		return result
	}
	return ctRunGetAttributes(run)
}

func dictionaryValueDirect(dictionary, key uintptr) uintptr {
	if cfDictionaryAddr != 0 {
		result, _, _ := purego.SyscallN(cfDictionaryAddr, dictionary, key)
		return result
	}
	return cfDictionaryGetValue(dictionary, key)
}

func runGlyphsDirect(run uintptr, rng cfRange, glyphs unsafe.Pointer) {
	if ctRunGlyphsAddr != 0 {
		purego.SyscallN(ctRunGlyphsAddr, run, uintptr(rng.Location), uintptr(rng.Length), uintptr(glyphs))
		return
	}
	ctRunGetGlyphs(run, rng, glyphs)
}

func runPositionsDirect(run uintptr, rng cfRange, positions unsafe.Pointer) {
	if ctRunPositionsAddr != 0 {
		purego.SyscallN(ctRunPositionsAddr, run, uintptr(rng.Location), uintptr(rng.Length), uintptr(positions))
		return
	}
	ctRunGetPositions(run, rng, positions)
}

func fontPostScriptDirect(font uintptr) uintptr {
	if ctFontPostScriptAddr != 0 {
		result, _, _ := purego.SyscallN(ctFontPostScriptAddr, font)
		return result
	}
	return ctFontCopyPostScriptName(font)
}

func fontDrawGlyphsDirect(font uintptr, glyphs, positions unsafe.Pointer, count int64, ctx uintptr) {
	if ctFontDrawAddr != 0 {
		purego.SyscallN(
			ctFontDrawAddr,
			font,
			uintptr(glyphs),
			uintptr(positions),
			uintptr(count),
			ctx,
		)
		return
	}
	ctFontDrawGlyphs(font, glyphs, positions, count, ctx)
}

func shapeTextGlyphs(text string, paint view.Paint, visit func([]shapedGlyph, view.Size) bool) bool {
	return shapeTextGlyphsWithScratch(text, paint, &glyphScratch{}, visit)
}

func shapeTextGlyphsWithScratch(
	text string,
	paint view.Paint,
	scratch *glyphScratch,
	visit func([]shapedGlyph, view.Size) bool,
) bool {
	if text == "" || ensureGraphicsRuntime() != nil || loadGlyphRuntime() != nil {
		return false
	}
	if scratch == nil {
		scratch = &glyphScratch{}
	}
	if scratch.fontNames == nil {
		scratch.fontNames = make(map[uintptr]string)
	}
	line := createStyledTextLine(text, paint, 0, 0, 0, 255)
	if line == 0 {
		return false
	}
	defer releaseCFDirect(line)
	var ascent, descent, leading float64
	width := ctLineGetTypographicBounds(line, &ascent, &descent, &leading)
	runs := glyphRunsDirect(line)
	if runs == 0 {
		return false
	}
	if fontAttributeKey == 0 {
		return false
	}
	result := scratch.shaped[:0]
	for i := int64(0); i < arrayCountDirect(runs); i++ {
		run := arrayValueDirect(runs, i)
		if run == 0 {
			continue
		}
		count := runCountDirect(run)
		if count <= 0 {
			continue
		}
		attributes := runAttributesDirect(run)
		font := dictionaryValueDirect(attributes, fontAttributeKey)
		if font == 0 {
			return false
		}
		fontName, ok := scratch.fontNames[font]
		if !ok {
			fontName = postScriptName(font)
			if fontName == "" {
				return false
			}
			scratch.fontNames[font] = fontName
		}
		if cap(scratch.ids) < int(count) {
			scratch.ids = make([]uint16, count)
		}
		glyphs := scratch.ids[:count]
		if cap(scratch.positions) < int(count) {
			scratch.positions = make([]cgPoint, count)
		}
		positions := scratch.positions[:count]
		rng := cfRange{Length: count}
		runGlyphsDirect(run, rng, unsafe.Pointer(&glyphs[0]))
		runPositionsDirect(run, rng, unsafe.Pointer(&positions[0]))
		scratch.ids = glyphs
		scratch.positions = positions
		for j, glyphID := range glyphs {
			if glyphID == 0 {
				continue
			}
			result = append(result, shapedGlyph{
				id:       glyphID,
				font:     font,
				fontName: fontName,
				x:        float32(positions[j].X),
				y:        float32(positions[j].Y),
			})
		}
	}
	if len(result) == 0 {
		scratch.shaped = result
		return false
	}
	scratch.shaped = result
	return visit(result, view.Size{
		Width:  float32(width),
		Height: float32(ascent + descent + leading),
	})
}

func postScriptName(font uintptr) string {
	name := fontPostScriptDirect(font)
	if name == 0 {
		return ""
	}
	defer releaseCFDirect(name)
	var buffer [256]byte
	ok := false
	if cfStringCStringAddr != 0 {
		result, _, _ := purego.SyscallN(
			cfStringCStringAddr,
			name,
			uintptr(unsafe.Pointer(&buffer[0])),
			uintptr(len(buffer)),
			uintptr(cfStringEncodingUTF8),
		)
		ok = result != 0
	} else {
		ok = cfStringGetCString(name, unsafe.Pointer(&buffer[0]), int64(len(buffer)), cfStringEncodingUTF8)
	}
	if !ok {
		return ""
	}
	n := 0
	for n < len(buffer) && buffer[n] != 0 {
		n++
	}
	return string(buffer[:n])
}

type glyphMask struct {
	pixels      []byte
	pixelWidth  int
	pixelHeight int
	left        float32
	top         float32
	dipWidth    float32
	dipHeight   float32
	empty       bool
}

func rasterizeGlyph(font uintptr, glyph uint16, scale float32, subpixel int) (mask glyphMask, ok bool) {
	if font == 0 || glyph == 0 || loadGlyphRuntime() != nil {
		return glyphMask{}, false
	}
	if scale <= 0 {
		scale = 1
	}
	var bounds cgRect
	ctFontGetBoundingRectsForGlyph(font, 0, unsafe.Pointer(&glyph), unsafe.Pointer(&bounds), 1)
	if bounds.Size.Width <= 0 || bounds.Size.Height <= 0 {
		return glyphMask{empty: true}, true
	}
	const padding = 2
	pixelWidth := int(math.Ceil(bounds.Size.Width*float64(scale))) + padding*2
	pixelHeight := int(math.Ceil(bounds.Size.Height*float64(scale))) + padding*2
	if pixelWidth <= 0 || pixelHeight <= 0 {
		return glyphMask{}, false
	}
	bitmap := newBitmapCanvas(pixelWidth, pixelHeight, 1)
	if bitmap == nil {
		return glyphMask{}, false
	}
	defer bitmap.dispose()
	ctx := bitmap.context
	cgContextSaveGState(ctx)
	cgContextScaleCTM(ctx, float64(scale), float64(scale))
	baseline := (float64(padding) + bounds.Origin.Y*float64(scale) + bounds.Size.Height*float64(scale)) / float64(scale)
	originX := (float64(padding)-bounds.Origin.X*float64(scale))/float64(scale) +
		float64(subpixel)/(4*float64(scale))
	cgContextTranslateCTM(ctx, originX, baseline)
	cgContextScaleCTM(ctx, 1, -1)
	cgContextSetTextMatrix(ctx, affineTransform{A: 1, D: 1})
	color := createColor(255, 255, 255, 255)
	if color != 0 {
		cgContextSetFillColorWithColor(ctx, color)
		cgColorRelease(color)
	}
	position := cgPoint{}
	fontDrawGlyphsDirect(font, unsafe.Pointer(&glyph), unsafe.Pointer(&position), 1, ctx)
	cgContextRestoreGState(ctx)
	rgba := unsafe.Slice((*byte)(bitmap.data), bitmap.stride*bitmap.height)
	pixels := packAlphaMask(rgba, bitmap.width, bitmap.height, bitmap.stride)
	if len(pixels) == 0 {
		return glyphMask{}, false
	}
	return glyphMask{
		pixels:      pixels,
		pixelWidth:  pixelWidth,
		pixelHeight: pixelHeight,
		left:        float32(bounds.Origin.X),
		top:         float32(-bounds.Origin.Y - bounds.Size.Height),
		dipWidth:    float32(pixelWidth) / scale,
		dipHeight:   float32(pixelHeight) / scale,
	}, true
}

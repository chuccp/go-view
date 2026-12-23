//go:build windows && (amd64 || arm64)

package win32

import (
	"math"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func (c *gdiCanvas) MeasureText(s string, p view.Paint) view.Size {
	if c == nil {
		return view.Size{Height: p.TextSize * 1.4}
	}
	font := c.fontFor(p)
	if font == 0 {
		n := float32(utf8.RuneCountInString(s))
		return view.Size{Width: n * p.TextSize * 0.6, Height: p.TextSize * 1.4}
	}
	old, _, _ := procSelectObject.Call(c.hdc, font)
	defer procSelectObject.Call(c.hdc, old)
	info := c.fontInfo(font)
	height := info.height
	if s == "" {
		return view.Size{Height: height}
	}
	if width, ok := c.asciiWidth(s, info); ok {
		return view.Size{Width: width + paintLetterSpacingWidth(s, p), Height: height}
	}
	line, err := syscall.UTF16FromString(s)
	if err != nil || len(line) == 0 {
		return view.Size{Height: height}
	}
	var sz sizeT
	ret, _, _ := procGetTextExtentPoint32W.Call(
		c.hdc,
		uintptr(unsafe.Pointer(&line[0])),
		uintptr(len(line)-1),
		uintptr(unsafe.Pointer(&sz)),
	)
	if ret == 0 {
		return view.Size{Height: height}
	}
	return view.Size{
		Width:  float32(sz.cx)/c.scale + paintLetterSpacingWidth(s, p),
		Height: height,
	}
}

// MeasureTextMetrics reports the GDI font's asymmetric ascent/descent metrics.
func (c *gdiCanvas) MeasureTextMetrics(
	text string,
	p view.Paint,
) view.TextMeasurement {
	if c == nil {
		size := p.TextSize
		if size <= 0 {
			size = 12
		}
		return view.TextMeasurement{
			Height:  size * 1.4,
			Ascent:  size * 1.12,
			Descent: size * 0.28,
		}
	}
	size := c.MeasureText(text, p)
	font := c.fontFor(p)
	if font == 0 {
		ascent := size.Height * 0.8
		return view.TextMeasurement{
			Width: size.Width, Height: size.Height,
			Ascent: ascent, Descent: size.Height - ascent,
		}
	}
	old, _, _ := procSelectObject.Call(c.hdc, font)
	defer procSelectObject.Call(c.hdc, old)
	info := c.fontInfo(font)
	ascent := info.ascent
	if ascent <= 0 || ascent > info.height {
		ascent = info.height * 0.8
	}
	return view.TextMeasurement{
		Width: size.Width, Height: info.height,
		Ascent: ascent, Descent: max(info.height-ascent, 0),
	}
}

// InspectTextFontRuns reports the concrete GDI face selected by fontFor.
// Printable ASCII is guaranteed to use this face directly. GDI may perform
// implicit font linking for other scripts, so those runs remain unresolved.
func (c *gdiCanvas) InspectTextFontRuns(
	text string,
	p view.Paint,
) []view.TextFontRun {
	if c == nil || text == "" {
		return nil
	}
	font := c.fontFor(p)
	family := c.gdiFontFamily(font)
	if family == "" {
		return []view.TextFontRun{{
			Text: text, Family: "Segoe UI", Resolved: false,
		}}
	}
	return []view.TextFontRun{{
		Text: text, Family: family, Resolved: printableASCII(text),
	}}
}

func (c *gdiCanvas) gdiFontFamily(font uintptr) string {
	if c == nil || c.hdc == 0 || font == 0 {
		return ""
	}
	old, _, _ := procSelectObject.Call(c.hdc, font)
	defer procSelectObject.Call(c.hdc, old)
	var name [128]uint16
	length, _, _ := procGetTextFaceW.Call(
		c.hdc,
		uintptr(len(name)),
		uintptr(unsafe.Pointer(&name[0])),
	)
	if length <= 1 || length > uintptr(len(name)) {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(name[:length-1]))
}

func printableASCII(text string) bool {
	for _, r := range text {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}
	return true
}

// fontInfo caches line metrics and printable-ASCII advances for a font that is
// currently selected into c.hdc.
func (c *gdiCanvas) fontInfo(font uintptr) *gdiFontInfo {
	if info := c.infos[font]; info != nil {
		return info
	}
	var tm textMetricW
	procGetTextMetricsW.Call(c.hdc, uintptr(unsafe.Pointer(&tm)))
	info := &gdiFontInfo{
		height: float32(tm.tmHeight) / c.scale,
		ascent: float32(tm.tmAscent) / c.scale,
	}
	c.infos[font] = info
	return info
}

// asciiWidth sums cached GDI character advances for printable ASCII. Text with
// kerning-dependent scripts or non-ASCII runes takes the full string path.
func (c *gdiCanvas) asciiWidth(s string, info *gdiFontInfo) (float32, bool) {
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			return 0, false
		}
	}
	if !info.asciiReady {
		var widths [95]int32
		ret, _, _ := procGetCharWidth32W.Call(
			c.hdc,
			0x20,
			0x7e,
			uintptr(unsafe.Pointer(&widths[0])),
		)
		if ret == 0 {
			return 0, false
		}
		for i, width := range widths {
			info.asciiWidths[i] = float32(width) / c.scale
		}
		info.asciiReady = true
	}
	var width float32
	for _, r := range s {
		width += info.asciiWidths[r-0x20]
	}
	return width, true
}

func (c *gdiCanvas) textAscent(p view.Paint) float32 {
	if c == nil {
		return p.TextSize * 0.8
	}
	font := c.fontFor(p)
	if font == 0 {
		return p.TextSize * 0.8
	}
	old, _, _ := procSelectObject.Call(c.hdc, font)
	defer procSelectObject.Call(c.hdc, old)
	ascent := c.fontInfo(font).ascent
	if ascent <= 0 {
		return p.TextSize * 0.8
	}
	return ascent
}

func (c *gdiCanvas) DrawText(s string, x, y float32, p view.Paint) {
	if c == nil || s == "" {
		return
	}
	c.ensureState()
	x = view.AlignedTextX(x, c.MeasureText(s, p).Width, p.Align)
	matrix := c.state.matrix
	hasTransform := !matrix.IsIdentity()
	if !matrix.IsIdentity() {
		scaleX := float32(math.Hypot(float64(matrix.A), float64(matrix.B)))
		scaleY := float32(math.Hypot(float64(matrix.C), float64(matrix.D)))
		if scaleX > 0 && scaleY > 0 {
			p.TextSize *= (scaleX + scaleY) / 2
		}
	}
	font := c.fontFor(p)
	if font == 0 {
		return
	}
	line, err := syscall.UTF16FromString(s)
	if err != nil || len(line) <= 1 {
		return
	}
	procGdiFlush.Call()
	clipL, clipT, clipR, clipB := c.clipPixels()
	if clipL >= clipR || clipT >= clipB {
		return
	}
	procSaveDC.Call(c.hdc)
	defer procRestoreDC.Call(c.hdc, ^uintptr(0)) // -1
	procIntersectClipRect.Call(c.hdc, uintptr(clipL), uintptr(clipT), uintptr(clipR), uintptr(clipB))
	if hasTransform {
		procSetGraphicsMode.Call(c.hdc, 2) // GM_ADVANCED
		matrix = matrix.Multiply(view.ScaleMatrix(c.scale, c.scale))
		value := xform{
			eM11: matrix.A, eM12: matrix.B,
			eM21: matrix.C, eM22: matrix.D,
			eDx: matrix.E, eDy: matrix.F,
		}
		procSetWorldTransform.Call(c.hdc, uintptr(unsafe.Pointer(&value)))
	}

	old, _, _ := procSelectObject.Call(c.hdc, font)
	defer procSelectObject.Call(c.hdc, old)
	if p.LetterSpacing != 0 {
		extra := int32(math.Round(float64(p.LetterSpacing) * float64(c.scale)))
		procSetTextCharacterExtra.Call(c.hdc, uintptr(extra))
	}
	px := x
	py := y - c.fontInfo(font).ascent
	if !hasTransform {
		px *= c.scale
		py *= c.scale
	}
	color := uint32(p.Color.R) | uint32(p.Color.G)<<8 | uint32(p.Color.B)<<16
	procSetTextColor.Call(c.hdc, uintptr(color))
	procTextOutW.Call(
		c.hdc,
		uintptr(int32(math.Round(float64(px)))),
		uintptr(int32(math.Round(float64(py)))),
		uintptr(unsafe.Pointer(&line[0])),
		uintptr(len(line)-1),
	)
}

func (c *gdiCanvas) fontFor(p view.Paint) uintptr {
	height := int32(math.Round(float64(p.TextSize) * float64(c.scale)))
	if height <= 0 {
		height = 12
	}
	key := fontKey{
		height:    height,
		bold:      p.Bold,
		weight:    effectiveFontWeight(p),
		family:    p.FontFamily,
		families:  p.FontFamilies,
		italic:    p.Italic,
		monospace: p.Monospace,
	}
	if font := c.fonts[key]; font != 0 {
		return font
	}
	defaultFace := "Segoe UI"
	if p.Monospace {
		defaultFace = "Consolas"
	}
	weight := uintptr(effectiveFontWeight(p))
	italic := uintptr(0)
	if p.Italic {
		italic = 1
	}
	create := func(faceName string) uintptr {
		face, _ := syscall.UTF16PtrFromString(faceName)
		font, _, _ := procCreateFontW.Call(
			uintptr(int32(-height)), 0, 0, 0,
			weight,
			italic, 0, 0,
			defaultCharSet,
			0, 0,
			cleartypeQ,
			0,
			uintptr(unsafe.Pointer(face)),
		)
		return font
	}
	for index := 0; index < p.FontFamilyCount(); index++ {
		faceName := strings.TrimSpace(p.FontFamilyAt(index))
		if faceName == "" {
			continue
		}
		font := create(faceName)
		if font != 0 && gdiFontMatches(c.hdc, font, faceName) {
			c.fonts[key] = font
			return font
		}
		if font != 0 {
			procDeleteObject.Call(font)
		}
	}
	font := create(defaultFace)
	c.fonts[key] = font
	return font
}

func gdiFontMatches(hdc, font uintptr, requested string) bool {
	if hdc == 0 || font == 0 {
		return false
	}
	previous, _, _ := procSelectObject.Call(hdc, font)
	var name [128]uint16
	length, _, _ := procGetTextFaceW.Call(
		hdc,
		uintptr(len(name)),
		uintptr(unsafe.Pointer(&name[0])),
	)
	if previous != 0 {
		procSelectObject.Call(hdc, previous)
	}
	if length == 0 || length > uintptr(len(name)) {
		return false
	}
	actual := syscall.UTF16ToString(name[:length-1])
	return strings.EqualFold(strings.TrimSpace(actual), strings.TrimSpace(requested))
}

func effectiveFontWeight(p view.Paint) int {
	if p.FontWeight > 0 {
		return p.FontWeight
	}
	if p.Bold {
		return fwBold
	}
	return fwNormal
}

func paintLetterSpacingWidth(text string, p view.Paint) float32 {
	clusters := len([]rune(text))
	if clusters <= 1 || p.LetterSpacing == 0 {
		return 0
	}
	return float32(clusters-1) * p.LetterSpacing
}

func rectDistance(x, y, left, top, right, bottom float64) float64 {
	cx := (left + right) / 2
	cy := (top + bottom) / 2
	hx := (right - left) / 2
	hy := (bottom - top) / 2
	qx := math.Abs(x-cx) - hx
	qy := math.Abs(y-cy) - hy
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside
}

func roundRectDistance(x, y, left, top, right, bottom, radius float64) float64 {
	cx := (left + right) / 2
	cy := (top + bottom) / 2
	hx := (right-left)/2 - radius
	hy := (bottom-top)/2 - radius
	if hx < 0 {
		hx = 0
	}
	if hy < 0 {
		hy = 0
	}
	qx := math.Abs(x-cx) - hx
	qy := math.Abs(y-cy) - hy
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - radius
}

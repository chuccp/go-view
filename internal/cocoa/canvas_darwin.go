//go:build darwin

package cocoa

import (
	"math"
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego"
)

type cgPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type cgSize struct {
	_             structs.HostLayout
	Width, Height float64
}

type cgRect struct {
	_      structs.HostLayout
	Origin cgPoint
	Size   cgSize
}

type affineTransform struct {
	_                  structs.HostLayout
	A, B, C, D, TX, TY float64
}

type textStyleCacheKey struct {
	size        float32
	bold        bool
	weight      int
	family      string
	families    *view.FontFamilySet
	italic      bool
	monospace   bool
	red, green  uint8
	blue, alpha uint8
}

type textStyleObjects struct {
	font       uintptr
	attributes uintptr
}

const (
	cfStringEncodingUTF8          uint32 = 0x08000100
	ctFontUIFontSystem            uint32 = 2
	ctFontUIFontEmphasizedSystem  uint32 = 3
	cgBitmapByteOrder32Big        uint32 = 4 << 12
	cgImageAlphaLast              uint32 = 3
	cgImageAlphaPremultipliedLast uint32 = 1
	cgInterpolationHigh           uint32 = 3
	cgRenderingIntentDefault      uint32 = 0
	cgBlendModeCopy               uint32 = 19
)

var (
	cgContextSaveGState                 func(uintptr)
	cgContextRestoreGState              func(uintptr)
	cgContextTranslateCTM               func(uintptr, float64, float64)
	cgContextScaleCTM                   func(uintptr, float64, float64)
	cgContextConcatCTM                  func(uintptr, affineTransform)
	cgContextClearRect                  func(uintptr, cgRect)
	cgContextClipToRect                 func(uintptr, cgRect)
	cgContextSetFillColorWithColor      func(uintptr, uintptr)
	cgContextSetGrayFillColor           func(uintptr, float64, float64)
	cgContextSetStrokeColorWithColor    func(uintptr, uintptr)
	cgContextSetLineWidth               func(uintptr, float64)
	cgContextSetLineCap                 func(uintptr, uint32)
	cgContextSetLineJoin                func(uintptr, uint32)
	cgContextSetMiterLimit              func(uintptr, float64)
	cgContextAddPath                    func(uintptr, uintptr)
	cgContextFillPath                   func(uintptr)
	cgContextStrokePath                 func(uintptr)
	cgContextReplacePathWithStrokedPath func(uintptr)
	cgContextClip                       func(uintptr)
	cgContextDrawLinearGradient         func(uintptr, uintptr, cgPoint, cgPoint, uint32)
	cgGradientCreateWithColorComponents func(uintptr, *float64, *float64, uintptr) uintptr
	cgGradientRelease                   func(uintptr)
	cgContextSetTextMatrix              func(uintptr, affineTransform)
	cgContextSetAlpha                   func(uintptr, float64)
	cgContextSetBlendMode               func(uintptr, uint32)
	cgContextSetInterpolationQuality    func(uintptr, uint32)
	cgContextDrawImage                  func(uintptr, cgRect, uintptr)
	cgColorSpaceCreateDeviceRGB         func() uintptr
	cgColorSpaceCreateDeviceGray        func() uintptr
	cgColorSpaceRelease                 func(uintptr)
	cgColorCreate                       func(uintptr, unsafe.Pointer) uintptr
	cgColorRelease                      func(uintptr)
	cgPathCreateWithRect                func(cgRect, uintptr) uintptr
	cgPathCreateWithRoundedRect         func(cgRect, float64, float64, uintptr) uintptr
	cgPathCreateMutable                 func() uintptr
	cgPathMoveToPoint                   func(uintptr, unsafe.Pointer, float64, float64)
	cgPathAddLineToPoint                func(uintptr, unsafe.Pointer, float64, float64)
	cgPathAddQuadCurveToPoint           func(uintptr, unsafe.Pointer, float64, float64, float64, float64)
	cgPathAddCurveToPoint               func(uintptr, unsafe.Pointer, float64, float64, float64, float64, float64, float64)
	cgPathCloseSubpath                  func(uintptr)
	cgPathRelease                       func(uintptr)
	cgImageCreate                       func(int, int, uintptr, uintptr, uintptr, uintptr, uint32, uintptr, unsafe.Pointer, bool, uint32) uintptr
	cgImageRelease                      func(uintptr)
	cgDataProviderCreateWithCFData      func(uintptr) uintptr
	cgDataProviderRelease               func(uintptr)
	cgBitmapContextCreate               func(unsafe.Pointer, uintptr, uintptr, uintptr, uintptr, uintptr, uint32) uintptr
	cgContextRelease                    func(uintptr)
	cfRelease                           func(uintptr)
	cfStringCreateWithCString           func(uintptr, unsafe.Pointer, uint32) uintptr
	cfDataCreate                        func(uintptr, unsafe.Pointer, int64) uintptr
	cfDictionaryCreate                  func(uintptr, unsafe.Pointer, unsafe.Pointer, int64, uintptr, uintptr) uintptr
	cfAttributedStringCreate            func(uintptr, uintptr, uintptr) uintptr
	ctFontCreateUIFontForLanguage       func(uint32, float64, uintptr) uintptr
	ctFontCreateWithName                func(uintptr, float64, unsafe.Pointer) uintptr
	ctFontCreateCopyWithSymbolicTraits  func(uintptr, float64, unsafe.Pointer, uint32, uint32) uintptr
	ctLineCreateWithAttributedString    func(uintptr) uintptr
	ctLineGetTypographicBounds          func(uintptr, *float64, *float64, *float64) float64
	ctLineDraw                          func(uintptr, uintptr)
	calloc                              func(uintptr, uintptr) unsafe.Pointer
	free                                func(unsafe.Pointer)
	typeDictionaryKeyCallbacks          uintptr
	typeDictionaryValueCallbacks        uintptr
	textStyleCacheMu                    sync.Mutex
	textStyleCache                      = make(map[textStyleCacheKey]textStyleObjects)
)

func loadGraphicsRuntime(systemLib uintptr) error {
	registerCoreGraphicsFunctions()
	registerCoreTextFunctions()

	var err error
	purego.RegisterLibFunc(&calloc, systemLib, "calloc")
	purego.RegisterLibFunc(&free, systemLib, "free")

	keyCallbacks, err := purego.Dlsym(coreFoundationLib, "kCFTypeDictionaryKeyCallBacks")
	if err != nil {
		return err
	}
	valueCallbacks, err := purego.Dlsym(coreFoundationLib, "kCFTypeDictionaryValueCallBacks")
	if err != nil {
		return err
	}
	typeDictionaryKeyCallbacks = keyCallbacks
	typeDictionaryValueCallbacks = valueCallbacks
	return nil
}

func registerCoreGraphicsFunctions() {
	purego.RegisterLibFunc(&cgContextSaveGState, coreGraphicsLib, "CGContextSaveGState")
	purego.RegisterLibFunc(&cgContextRestoreGState, coreGraphicsLib, "CGContextRestoreGState")
	purego.RegisterLibFunc(&cgContextTranslateCTM, coreGraphicsLib, "CGContextTranslateCTM")
	purego.RegisterLibFunc(&cgContextScaleCTM, coreGraphicsLib, "CGContextScaleCTM")
	purego.RegisterLibFunc(&cgContextConcatCTM, coreGraphicsLib, "CGContextConcatCTM")
	purego.RegisterLibFunc(&cgContextClearRect, coreGraphicsLib, "CGContextClearRect")
	purego.RegisterLibFunc(&cgContextClipToRect, coreGraphicsLib, "CGContextClipToRect")
	purego.RegisterLibFunc(&cgContextSetFillColorWithColor, coreGraphicsLib, "CGContextSetFillColorWithColor")
	purego.RegisterLibFunc(&cgContextSetGrayFillColor, coreGraphicsLib, "CGContextSetGrayFillColor")
	purego.RegisterLibFunc(&cgContextSetStrokeColorWithColor, coreGraphicsLib, "CGContextSetStrokeColorWithColor")
	purego.RegisterLibFunc(&cgContextSetLineWidth, coreGraphicsLib, "CGContextSetLineWidth")
	purego.RegisterLibFunc(&cgContextSetLineCap, coreGraphicsLib, "CGContextSetLineCap")
	purego.RegisterLibFunc(&cgContextSetLineJoin, coreGraphicsLib, "CGContextSetLineJoin")
	purego.RegisterLibFunc(&cgContextSetMiterLimit, coreGraphicsLib, "CGContextSetMiterLimit")
	purego.RegisterLibFunc(&cgContextAddPath, coreGraphicsLib, "CGContextAddPath")
	purego.RegisterLibFunc(&cgContextFillPath, coreGraphicsLib, "CGContextFillPath")
	purego.RegisterLibFunc(&cgContextStrokePath, coreGraphicsLib, "CGContextStrokePath")
	purego.RegisterLibFunc(&cgContextReplacePathWithStrokedPath, coreGraphicsLib, "CGContextReplacePathWithStrokedPath")
	purego.RegisterLibFunc(&cgContextClip, coreGraphicsLib, "CGContextClip")
	purego.RegisterLibFunc(&cgContextDrawLinearGradient, coreGraphicsLib, "CGContextDrawLinearGradient")
	purego.RegisterLibFunc(&cgGradientCreateWithColorComponents, coreGraphicsLib, "CGGradientCreateWithColorComponents")
	purego.RegisterLibFunc(&cgGradientRelease, coreGraphicsLib, "CGGradientRelease")
	purego.RegisterLibFunc(&cgContextSetTextMatrix, coreGraphicsLib, "CGContextSetTextMatrix")
	purego.RegisterLibFunc(&cgContextSetAlpha, coreGraphicsLib, "CGContextSetAlpha")
	purego.RegisterLibFunc(&cgContextSetBlendMode, coreGraphicsLib, "CGContextSetBlendMode")
	purego.RegisterLibFunc(&cgContextSetInterpolationQuality, coreGraphicsLib, "CGContextSetInterpolationQuality")
	purego.RegisterLibFunc(&cgContextDrawImage, coreGraphicsLib, "CGContextDrawImage")
	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, coreGraphicsLib, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceGray, coreGraphicsLib, "CGColorSpaceCreateDeviceGray")
	purego.RegisterLibFunc(&cgColorSpaceRelease, coreGraphicsLib, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&cgColorCreate, coreGraphicsLib, "CGColorCreate")
	purego.RegisterLibFunc(&cgColorRelease, coreGraphicsLib, "CGColorRelease")
	purego.RegisterLibFunc(&cgPathCreateWithRect, coreGraphicsLib, "CGPathCreateWithRect")
	purego.RegisterLibFunc(&cgPathCreateWithRoundedRect, coreGraphicsLib, "CGPathCreateWithRoundedRect")
	purego.RegisterLibFunc(&cgPathCreateMutable, coreGraphicsLib, "CGPathCreateMutable")
	purego.RegisterLibFunc(&cgPathMoveToPoint, coreGraphicsLib, "CGPathMoveToPoint")
	purego.RegisterLibFunc(&cgPathAddLineToPoint, coreGraphicsLib, "CGPathAddLineToPoint")
	purego.RegisterLibFunc(&cgPathAddQuadCurveToPoint, coreGraphicsLib, "CGPathAddQuadCurveToPoint")
	purego.RegisterLibFunc(&cgPathAddCurveToPoint, coreGraphicsLib, "CGPathAddCurveToPoint")
	purego.RegisterLibFunc(&cgPathCloseSubpath, coreGraphicsLib, "CGPathCloseSubpath")
	purego.RegisterLibFunc(&cgPathRelease, coreGraphicsLib, "CGPathRelease")
	purego.RegisterLibFunc(&cgImageCreate, coreGraphicsLib, "CGImageCreate")
	purego.RegisterLibFunc(&cgImageRelease, coreGraphicsLib, "CGImageRelease")
	purego.RegisterLibFunc(&cgDataProviderCreateWithCFData, coreGraphicsLib, "CGDataProviderCreateWithCFData")
	purego.RegisterLibFunc(&cgDataProviderRelease, coreGraphicsLib, "CGDataProviderRelease")
	purego.RegisterLibFunc(&cgBitmapContextCreate, coreGraphicsLib, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cgContextRelease, coreGraphicsLib, "CGContextRelease")

	purego.RegisterLibFunc(&cfRelease, coreFoundationLib, "CFRelease")
	purego.RegisterLibFunc(&cfStringCreateWithCString, coreFoundationLib, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&cfDataCreate, coreFoundationLib, "CFDataCreate")
	purego.RegisterLibFunc(&cfDictionaryCreate, coreFoundationLib, "CFDictionaryCreate")
	purego.RegisterLibFunc(&cfAttributedStringCreate, coreFoundationLib, "CFAttributedStringCreate")
}

func registerCoreTextFunctions() {
	purego.RegisterLibFunc(&ctFontCreateUIFontForLanguage, coreTextLib, "CTFontCreateUIFontForLanguage")
	purego.RegisterLibFunc(&ctFontCreateWithName, coreTextLib, "CTFontCreateWithName")
	purego.RegisterLibFunc(&ctFontCreateCopyWithSymbolicTraits, coreTextLib, "CTFontCreateCopyWithSymbolicTraits")
	purego.RegisterLibFunc(&ctLineCreateWithAttributedString, coreTextLib, "CTLineCreateWithAttributedString")
	purego.RegisterLibFunc(&ctLineGetTypographicBounds, coreTextLib, "CTLineGetTypographicBounds")
	purego.RegisterLibFunc(&ctLineDraw, coreTextLib, "CTLineDraw")
}

type canvas struct {
	context     uintptr
	transparent bool
}

var _ view.Canvas = canvas{}
var _ view.PathCanvas = canvas{}
var _ view.GradientCanvas = canvas{}

// SupportsPartialPaint reports that NSView's retained window surface preserves
// pixels outside the current clip. Transparent windows always paint the full
// surface so removed content cannot leave stale alpha pixels behind.
func (c canvas) SupportsPartialPaint() bool { return !c.transparent }

func (c canvas) Save() {
	if c.context != 0 {
		cgContextSaveGState(c.context)
	}
}

func (c canvas) Restore() {
	if c.context != 0 {
		cgContextRestoreGState(c.context)
	}
}

func (c canvas) Translate(dx, dy float32) {
	if c.context != 0 {
		cgContextTranslateCTM(c.context, float64(dx), float64(dy))
	}
}

func (c canvas) Transform(matrix view.Matrix) {
	if c.context != 0 {
		cgContextConcatCTM(c.context, affineTransform{
			A: float64(matrix.A), B: float64(matrix.B),
			C: float64(matrix.C), D: float64(matrix.D),
			TX: float64(matrix.E), TY: float64(matrix.F),
		})
	}
}

func (c canvas) Alpha(alpha float32) {
	if c.context != 0 {
		cgContextSetAlpha(c.context, float64(clampAlpha(alpha)))
	}
}

func (c canvas) ClipRect(r view.Rect) {
	if c.context == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	cgContextClipToRect(c.context, cgRect{
		Origin: cgPoint{X: float64(r.Left), Y: float64(r.Top)},
		Size:   cgSize{Width: float64(r.Right - r.Left), Height: float64(r.Bottom - r.Top)},
	})
}

func (c canvas) ClipRoundRect(r view.Rect, radius float32) {
	if c.context == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	rect := cgRect{
		Origin: cgPoint{X: float64(r.Left), Y: float64(r.Top)},
		Size:   cgSize{Width: float64(r.Right - r.Left), Height: float64(r.Bottom - r.Top)},
	}
	var path uintptr
	if radius > 0 {
		maxRadius := math.Min(rect.Size.Width, rect.Size.Height) / 2
		clamped := math.Min(float64(radius), maxRadius)
		path = cgPathCreateWithRoundedRect(rect, clamped, clamped, 0)
	} else {
		path = cgPathCreateWithRect(rect, 0)
	}
	if path == 0 {
		return
	}
	cgContextAddPath(c.context, path)
	cgContextClip(c.context)
	cgPathRelease(path)
}

func clampAlpha(value float32) float32 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func (c canvas) DrawRect(r view.Rect, p view.Paint) {
	c.drawRect(r, 0, p)
}

func (c canvas) DrawRoundRect(r view.Rect, radius float32, p view.Paint) {
	c.drawRect(r, float64(radius), p)
}

func (c canvas) drawRect(r view.Rect, radius float64, p view.Paint) {
	if c.context == 0 || p.Color.A == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	rect := cgRect{
		Origin: cgPoint{X: float64(r.Left), Y: float64(r.Top)},
		Size:   cgSize{Width: float64(r.Right - r.Left), Height: float64(r.Bottom - r.Top)},
	}
	color := createColor(p.Color.R, p.Color.G, p.Color.B, p.Color.A)
	if color == 0 {
		return
	}
	if p.StrokeWidth > 0 {
		cgContextSetStrokeColorWithColor(c.context, color)
	} else {
		cgContextSetFillColorWithColor(c.context, color)
	}
	cgColorRelease(color)

	var path uintptr
	if radius > 0 {
		maxRadius := math.Min(rect.Size.Width, rect.Size.Height) / 2
		clamped := math.Min(radius, maxRadius)
		path = cgPathCreateWithRoundedRect(rect, clamped, clamped, 0)
	} else {
		path = cgPathCreateWithRect(rect, 0)
	}
	if path == 0 {
		return
	}
	cgContextAddPath(c.context, path)
	if p.StrokeWidth > 0 {
		cgContextSetLineWidth(c.context, float64(p.StrokeWidth))
		cgContextStrokePath(c.context)
	} else {
		cgContextFillPath(c.context)
	}
	cgPathRelease(path)
}

func (c canvas) MeasureText(text string, p view.Paint) view.Size {
	measured := c.MeasureTextMetrics(text, p)
	return view.Size{Width: measured.Width, Height: measured.Height}
}

// MeasureTextMetrics reports Core Text's shaped width and its concrete
// ascent/descent distribution for the attributed string.
func (c canvas) MeasureTextMetrics(
	text string,
	p view.Paint,
) view.TextMeasurement {
	if text == "" {
		return view.TextMeasurement{}
	}
	if p.LetterSpacing != 0 {
		plain := p
		plain.LetterSpacing = 0
		clusters := view.TextClusters(text)
		var width, height, ascent, descent float32
		for index, cluster := range clusters {
			measured := c.MeasureTextMetrics(cluster, plain)
			width += measured.Width
			height = max(height, measured.Height)
			ascent = max(ascent, measured.Ascent)
			descent = max(descent, measured.Descent)
			if index > 0 {
				width += p.LetterSpacing
			}
		}
		return view.TextMeasurement{
			Width: max(width, 0), Height: height,
			Ascent: ascent, Descent: descent,
		}
	}
	line := createStyledTextLine(text, p, 0, 0, 0, 255)
	if line == 0 {
		size := p.TextSize
		if size <= 0 {
			size = 12
		}
		return view.TextMeasurement{
			Height: size * 1.2,
			Ascent: size, Descent: size * 0.2,
		}
	}
	defer cfRelease(line)
	var ascent, descent, leading float64
	width := ctLineGetTypographicBounds(line, &ascent, &descent, &leading)
	ascender := float32(ascent + leading)
	descender := float32(descent)
	return view.TextMeasurement{
		Width:   float32(width),
		Height:  ascender + descender,
		Ascent:  ascender,
		Descent: descender,
	}
}

func (c canvas) DrawText(text string, x, y float32, p view.Paint) {
	if c.context == 0 || text == "" || p.Color.A == 0 {
		return
	}
	if p.LetterSpacing != 0 {
		c.drawSpacedText(text, x, y, p)
		return
	}
	line := createStyledTextLine(text, p, p.Color.R, p.Color.G, p.Color.B, p.Color.A)
	if line == 0 {
		return
	}
	defer cfRelease(line)
	var ascent, descent, leading float64
	width := ctLineGetTypographicBounds(line, &ascent, &descent, &leading)
	x = view.AlignedTextX(x, float32(width), p.Align)
	cgContextSaveGState(c.context)
	cgContextSetTextMatrix(c.context, affineTransform{A: 1, D: 1})
	cgContextTranslateCTM(c.context, float64(x), float64(y))
	cgContextScaleCTM(c.context, 1, -1)
	ctLineDraw(line, c.context)
	cgContextRestoreGState(c.context)
}

func (c canvas) drawSpacedText(text string, x, y float32, p view.Paint) {
	clusters := view.TextClusters(text)
	plain := p
	plain.LetterSpacing = 0
	widths := make([]float32, len(clusters))
	total := float32(0)
	for index, cluster := range clusters {
		widths[index] = c.MeasureText(cluster, plain).Width
		total += widths[index]
		if index > 0 {
			total += p.LetterSpacing
		}
	}
	cursor := view.AlignedTextX(x, total, p.Align)
	plain.Align = view.Start
	for index, cluster := range clusters {
		if index > 0 {
			cursor += p.LetterSpacing
		}
		c.DrawText(cluster, cursor, y, plain)
		cursor += widths[index]
	}
}

func (c canvas) DrawImage(image *view.Image, r view.Rect, p view.Paint) {
	if c.context == 0 || image == nil || image.Width <= 0 || image.Height <= 0 ||
		len(image.Pix) < image.Width*image.Height*4 || r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	opacity := float64(1)
	if p.Color.A != 0 {
		opacity = float64(p.Color.A) / 255
	}
	if opacity <= 0 {
		return
	}
	data := cfDataCreate(0, unsafe.Pointer(&image.Pix[0]), int64(len(image.Pix)))
	if data == 0 {
		return
	}
	defer cfRelease(data)
	provider := cgDataProviderCreateWithCFData(data)
	if provider == 0 {
		return
	}
	defer cgDataProviderRelease(provider)
	space := cgColorSpaceCreateDeviceRGB()
	if space == 0 {
		return
	}
	defer cgColorSpaceRelease(space)
	bitmapInfo := cgBitmapByteOrder32Big | cgImageAlphaLast
	cgImage := cgImageCreate(
		image.Width,
		image.Height,
		8,
		32,
		uintptr(image.Width*4),
		space,
		bitmapInfo,
		provider,
		nil,
		false,
		cgRenderingIntentDefault,
	)
	runtime.KeepAlive(image)
	if cgImage == 0 {
		return
	}
	defer cgImageRelease(cgImage)
	cgContextSaveGState(c.context)
	cgContextSetAlpha(c.context, opacity)
	cgContextSetInterpolationQuality(c.context, cgInterpolationHigh)
	cgContextTranslateCTM(c.context, 0, float64(r.Top+r.Bottom))
	cgContextScaleCTM(c.context, 1, -1)
	cgContextDrawImage(c.context, cgRect{
		Origin: cgPoint{X: float64(r.Left), Y: float64(r.Top)},
		Size:   cgSize{Width: float64(r.Right - r.Left), Height: float64(r.Bottom - r.Top)},
	}, cgImage)
	cgContextRestoreGState(c.context)
}

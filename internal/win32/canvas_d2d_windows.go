//go:build windows

package win32

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego"
)

const (
	d2dFactoryMultiThreaded = 1
	d2dAlphaModeIgnore      = 3
	d2dAlphaModePremult     = 1
	d2dBitmapInterpolation  = 1
	d2dDrawTextColorFont    = 1
	d2dDrawTextClip         = 2
	dxgiFormatBGRA          = 87
	d2dERRRecreateTarget    = 0x8899000C
)

type d2dGUID struct {
	data1 uint32
	data2 uint16
	data3 uint16
	data4 [8]byte
}

type d2dPixelFormat struct {
	format    uint32
	alphaMode uint32
}

type d2dRenderTargetProperties struct {
	renderTargetType uint32
	pixelFormat      d2dPixelFormat
	dpiX             float32
	dpiY             float32
	usage            uint32
	minLevel         uint32
}

type d2dSizeU struct {
	width  uint32
	height uint32
}

type d2dColorF struct {
	r float32
	g float32
	b float32
	a float32
}

type d2dRectF struct {
	left   float32
	top    float32
	right  float32
	bottom float32
}

type d2dRoundedRect struct {
	rect    d2dRectF
	radiusX float32
	radiusY float32
}

type d2dBitmapProperties struct {
	pixelFormat d2dPixelFormat
	dpiX        float32
	dpiY        float32
}

type d2dState struct {
	offsetX    float32
	offsetY    float32
	matrix     view.Matrix
	alpha      float32
	clip       view.Rect // logical clip requested by the view tree
	activeClip view.Rect // clip currently pushed into Direct2D
	clipDepth  int
}

type d2dFontKey struct {
	size      float32
	bold      bool
	weight    int
	family    string
	families  *view.FontFamilySet
	italic    bool
	monospace bool
}

type d2dPointF struct {
	x float32
	y float32
}

type d2dFontMetrics struct {
	designUnitsPerEm       uint16
	ascent                 uint16
	descent                uint16
	lineGap                uint16
	capHeight              uint16
	xHeight                uint16
	underlinePosition      uint16
	underlineThickness     uint16
	strikethroughPosition  uint16
	strikethroughThickness uint16
}

// d2dGlyphMetrics mirrors DWRITE_GLYPH_METRICS (28 bytes). Only advanceWidth
// is used, but the full size must be kept so array indexing matches DirectWrite.
type d2dGlyphMetrics struct {
	leftSideBearing   int32
	advanceWidth      uint32
	rightSideBearing  int32
	topSideBearing    int32
	advanceHeight     uint32
	bottomSideBearing int32
	verticalOriginY   int32
}

type d2dGlyph struct {
	index   uint16
	advance float32
}

// d2dGlyphRun mirrors DWRITE_GLYPH_RUN.
type d2dGlyphRun struct {
	fontFace      uintptr
	fontEmSize    float32
	glyphCount    uint32
	glyphIndices  *uint16
	glyphAdvances *float32
	glyphOffsets  uintptr
	isSideways    int32
	bidiLevel     uint32
}

// d2dFont caches one DirectWrite font face and the metrics and glyph indices
// for printable ASCII. Text runs made only of those bytes are drawn with
// DrawGlyphRun, which skips the layout and shaping that DrawText performs for
// every call.
type d2dFont struct {
	face       uintptr
	family     string
	emSize     float32
	ascent     float32
	descent    float32
	gdiAscent  float32
	italic     bool
	haveGlyphs bool
	glyphs     [95]d2dGlyph
}

type d2dCanvas struct {
	target       uintptr
	measure      *gdiCanvas
	widthDip     float32
	heightDip    float32
	scale        float32
	state        d2dState
	stack        []d2dState
	drawing      bool
	brushes      map[uint32]uintptr
	bitmaps      map[d2dImageKey]*d2dImageEntry
	bitmapBytes  int64
	textFormats  map[d2dFontKey]uintptr
	fonts        map[d2dFontKey]*d2dFont
	strokeStyles map[d2dStrokeKey]uintptr
	paths        map[d2dPathKey]*d2dPathEntry
	gradients    map[uint64]uintptr
}

type d2dSharedCache struct {
	textFormats  map[d2dFontKey]uintptr
	fonts        map[d2dFontKey]*d2dFont
	strokeStyles map[d2dStrokeKey]uintptr
	paths        map[d2dPathKey]*d2dPathEntry
	measure      *gdiCanvas
}

var (
	d2d1DLL   = syscall.NewLazyDLL("d2d1.dll")
	dwriteDLL = syscall.NewLazyDLL("dwrite.dll")

	procD2D1CreateFactory   = d2d1DLL.NewProc("D2D1CreateFactory")
	procDWriteCreateFactory = dwriteDLL.NewProc("DWriteCreateFactory")

	iidD2D1Factory   = d2dGUID{data1: 0x06152247, data2: 0x6f50, data3: 0x465a, data4: [8]byte{0x92, 0x45, 0x11, 0x8b, 0xfd, 0x3b, 0x60, 0x07}}
	iidDWriteFactory = d2dGUID{data1: 0xb859ee5a, data2: 0xd838, data3: 0x4b5b, data4: [8]byte{0xa2, 0xe8, 0x1a, 0xdc, 0x7d, 0x93, 0xdb, 0x48}}

	d2dRuntimeOnce sync.Once
	d2dFactory     uintptr
	dwriteFactory  uintptr
	d2dRuntimeErr  error

	dwriteCollectionOnce sync.Once
	dwriteCollection     uintptr

	d2dTargetOnce           sync.Once
	d2dCreateTextFormatFunc func(uintptr, uintptr, uintptr, uint32, uint32, uint32, float32, uintptr, uintptr) uintptr
	d2dDrawRectangleFunc    func(uintptr, uintptr, uintptr, float32, uintptr)
	d2dDrawRoundedRectFunc  func(uintptr, uintptr, uintptr, float32, uintptr) uintptr
	d2dDrawBitmapFunc       func(uintptr, uintptr, uintptr, float32, uint32, uintptr) uintptr
	d2dDrawGeometryFunc     func(uintptr, uintptr, uintptr, float32, uintptr)
)

var _ windowCanvas = (*d2dCanvas)(nil)
var _ view.PathCanvas = (*d2dCanvas)(nil)
var _ view.GradientCanvas = (*d2dCanvas)(nil)

func newWindowCanvas(hwnd uintptr, width, height, density float32) (windowCanvas, error) {
	mode, err := configuredRendererMode(os.Getenv("GOUI_RENDERER"))
	if err != nil {
		return nil, err
	}
	if mode == "auto" || mode == "gpu" {
		canvas, err := newD3D11Canvas(hwnd, width, height, density, mode == "auto")
		if err == nil {
			return canvas, nil
		}
		if mode == "gpu" {
			return nil, fmt.Errorf("goview: Direct2D GPU renderer unavailable: %w", err)
		}
	}
	return newGDICanvas(width, height, density)
}

func configuredRendererMode(value string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(value))
	switch mode {
	case "", "auto":
		return "auto", nil
	case "gpu":
		return "gpu", nil
	case "gdi", "cpu":
		return "gdi", nil
	default:
		return "", fmt.Errorf(
			"goview: unknown GOUI_RENDERER %q (expected auto, gpu or gdi)",
			value,
		)
	}
}

// newD2DCanvasForTarget wraps an existing ID2D1RenderTarget. Hwnd and DC
// render targets share the base interface, so every drawing call works with
// either target type.
func newD2DCanvasForTarget(target uintptr, widthDip, heightDip, density float32) (*d2dCanvas, error) {
	registerD2DTargetFunctions(target)
	_, _ = comCall(target, 32, 0) // per-primitive antialiasing
	_, _ = comCall(target, 34, 2) // grayscale text antialiasing
	measure, err := newGDICanvas(1, 1, density)
	if err != nil {
		releaseCOM(target)
		return nil, err
	}
	return &d2dCanvas{
		target:    target,
		measure:   measure,
		widthDip:  widthDip,
		heightDip: heightDip,
		scale:     density,
		state: d2dState{
			matrix:     view.IdentityMatrix(),
			alpha:      1,
			clip:       view.Rect{Right: widthDip, Bottom: heightDip},
			activeClip: view.Rect{Right: widthDip, Bottom: heightDip},
		},
		brushes:      make(map[uint32]uintptr),
		bitmaps:      make(map[d2dImageKey]*d2dImageEntry),
		textFormats:  make(map[d2dFontKey]uintptr),
		fonts:        make(map[d2dFontKey]*d2dFont),
		strokeStyles: make(map[d2dStrokeKey]uintptr),
		paths:        make(map[d2dPathKey]*d2dPathEntry),
		gradients:    make(map[uint64]uintptr),
	}, nil
}

func (c *d2dCanvas) takeSharedCache() d2dSharedCache {
	if c == nil {
		return d2dSharedCache{}
	}
	shared := d2dSharedCache{
		textFormats:  c.textFormats,
		fonts:        c.fonts,
		strokeStyles: c.strokeStyles,
		paths:        c.paths,
		measure:      c.measure,
	}
	c.textFormats = nil
	c.fonts = nil
	c.strokeStyles = nil
	c.paths = nil
	c.measure = nil
	return shared
}

func (c *d2dCanvas) adoptSharedCache(shared d2dSharedCache) {
	if c == nil {
		return
	}
	if shared.textFormats != nil {
		c.textFormats = shared.textFormats
	}
	if shared.fonts != nil {
		c.fonts = shared.fonts
	}
	if shared.strokeStyles != nil {
		c.strokeStyles = shared.strokeStyles
	}
	if shared.paths != nil {
		c.paths = shared.paths
	}
	if shared.measure != nil {
		if c.measure != nil {
			c.measure.dispose()
		}
		c.measure = shared.measure
	}
}

func loadD2DRuntime() error {
	d2dRuntimeOnce.Do(func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				d2dRuntimeErr = fmt.Errorf("goview: load Direct2D: %v", recovered)
			}
		}()
		if err := procD2D1CreateFactory.Find(); err != nil {
			d2dRuntimeErr = err
			return
		}
		if err := procDWriteCreateFactory.Find(); err != nil {
			d2dRuntimeErr = err
			return
		}
		hr, _, _ := procD2D1CreateFactory.Call(
			d2dFactoryMultiThreaded,
			uintptr(unsafe.Pointer(&iidD2D1Factory)),
			0,
			uintptr(unsafe.Pointer(&d2dFactory)),
		)
		if err := hresultError(hr); err != nil {
			d2dRuntimeErr = err
			return
		}
		hr, _, _ = procDWriteCreateFactory.Call(
			0,
			uintptr(unsafe.Pointer(&iidDWriteFactory)),
			uintptr(unsafe.Pointer(&dwriteFactory)),
		)
		if err := hresultError(hr); err != nil {
			d2dRuntimeErr = err
			return
		}
	})
	return d2dRuntimeErr
}

func registerD2DTargetFunctions(target uintptr) {
	d2dTargetOnce.Do(func() {
		purego.RegisterFunc(&d2dCreateTextFormatFunc, comMethod(dwriteFactory, 15))
		purego.RegisterFunc(&d2dDrawRectangleFunc, comMethod(target, 16))
		purego.RegisterFunc(&d2dDrawRoundedRectFunc, comMethod(target, 18))
		purego.RegisterFunc(&d2dDrawBitmapFunc, comMethod(target, 26))
		purego.RegisterFunc(&d2dDrawGeometryFunc, comMethod(target, 22))
	})
}

func comMethod(object uintptr, index int) uintptr {
	if object == 0 {
		return 0
	}
	vtbl := *(*uintptr)(pointerFromAddress(object))
	return *(*uintptr)(pointerFromAddress(vtbl + uintptr(index)*unsafe.Sizeof(uintptr(0))))
}

func callCOM(object uintptr, index int, args ...uintptr) uintptr {
	method := comMethod(object, index)
	if method == 0 {
		return 0
	}
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, object)
	all = append(all, args...)
	result, _, _ := syscall.SyscallN(method, all...)
	return result
}

func comCall(object uintptr, index int, args ...uintptr) (uintptr, error) {
	result := callCOM(object, index, args...)
	return result, hresultError(result)
}

func hresultError(result uintptr) error {
	code := int32(uint32(result))
	if code >= 0 {
		return nil
	}
	return fmt.Errorf("HRESULT 0x%08x", uint32(result))
}

func releaseCOM(object uintptr) {
	if object != 0 {
		callCOM(object, 2)
	}
}

// SupportsPartialPaint is false because BeginDraw clears the HWND render
// target's back buffer. Drawing only dirty rectangles would leave the rest of
// the frame black or stale.
func (c *d2dCanvas) SupportsPartialPaint() bool { return false }

func (c *d2dCanvas) ClipBounds() view.Rect {
	if c == nil {
		return view.Rect{}
	}
	return c.state.clip
}

func (c *d2dCanvas) metrics() canvasMetrics {
	return canvasMetrics{width: c.widthDip, height: c.heightDip, density: c.scale}
}

func (c *d2dCanvas) renderer() canvasRenderer {
	return canvasRenderer{backend: "Win32 Direct2D", accelerated: true}
}

func (c *d2dCanvas) beginFrame() {
	if c == nil || c.target == 0 || c.drawing {
		return
	}
	callCOM(c.target, 48)
	c.drawing = true
}

func (c *d2dCanvas) presentFrame(_ uintptr) bool {
	if c == nil || c.target == 0 {
		return false
	}
	if !c.drawing {
		return true
	}
	c.drawing = false
	result := callCOM(c.target, 49, 0, 0)
	if result == d2dERRRecreateTarget {
		return false
	}
	return hresultError(result) == nil
}

func (c *d2dCanvas) dispose() {
	if c == nil {
		return
	}
	if c.drawing {
		_ = c.presentFrame(0)
	}
	for _, brush := range c.brushes {
		releaseCOM(brush)
	}
	for _, bitmap := range c.bitmaps {
		if bitmap != nil {
			releaseCOM(bitmap.bitmap)
		}
	}
	for _, format := range c.textFormats {
		releaseCOM(format)
	}
	for _, font := range c.fonts {
		if font != nil {
			releaseCOM(font.face)
		}
	}
	for _, style := range c.strokeStyles {
		releaseCOM(style)
	}
	for _, entry := range c.paths {
		if entry != nil {
			releaseCOM(entry.geometry)
		}
	}
	for _, gradient := range c.gradients {
		releaseCOM(gradient)
	}
	if c.measure != nil {
		c.measure.dispose()
		c.measure = nil
	}
	releaseCOM(c.target)
	c.target = 0
	c.brushes = nil
	c.bitmaps = nil
	c.bitmapBytes = 0
	c.textFormats = nil
	c.fonts = nil
	c.strokeStyles = nil
	c.paths = nil
	c.gradients = nil
}

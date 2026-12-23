//go:build windows

package win32

import (
	"errors"
	"math"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

var (
	procCreateCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection      = gdi32.NewProc("CreateDIBSection")
	procSelectObject          = gdi32.NewProc("SelectObject")
	procDeleteObject          = gdi32.NewProc("DeleteObject")
	procDeleteDC              = gdi32.NewProc("DeleteDC")
	procSetBkMode             = gdi32.NewProc("SetBkMode")
	procSetTextColor          = gdi32.NewProc("SetTextColor")
	procSetTextAlign          = gdi32.NewProc("SetTextAlign")
	procSetTextCharacterExtra = gdi32.NewProc("SetTextCharacterExtra")
	procTextOutW              = gdi32.NewProc("TextOutW")
	procSetGraphicsMode       = gdi32.NewProc("SetGraphicsMode")
	procSetWorldTransform     = gdi32.NewProc("SetWorldTransform")
	procCreateFontW           = gdi32.NewProc("CreateFontW")
	procGetTextFaceW          = gdi32.NewProc("GetTextFaceW")
	procGetTextExtentPoint32W = gdi32.NewProc("GetTextExtentPoint32W")
	procGetTextMetricsW       = gdi32.NewProc("GetTextMetricsW")
	procGetCharWidth32W       = gdi32.NewProc("GetCharWidth32W")
	procSaveDC                = gdi32.NewProc("SaveDC")
	procRestoreDC             = gdi32.NewProc("RestoreDC")
	procIntersectClipRect     = gdi32.NewProc("IntersectClipRect")
	procBitBlt                = gdi32.NewProc("BitBlt")
	procGdiFlush              = gdi32.NewProc("GdiFlush")
)

const (
	transparentBk  = 1
	srcCopy        = 0x00CC0020
	fwNormal       = 400
	fwBold         = 700
	cleartypeQ     = 5
	defaultCharSet = 1
)

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type bitmapInfo struct {
	header bitmapInfoHeader
	colors [1]uint32
}

type sizeT struct {
	cx, cy int32
}

type xform struct {
	eM11 float32
	eM12 float32
	eM21 float32
	eM22 float32
	eDx  float32
	eDy  float32
}

type textMetricW struct {
	tmHeight           int32
	tmAscent           int32
	tmDescent          int32
	tmInternalLeading  int32
	tmExternalLeading  int32
	tmAveCharWidth     int32
	tmMaxCharWidth     int32
	tmWeight           int32
	tmOverhang         int32
	tmDigitizedAspectX int32
	tmDigitizedAspectY int32
	tmFirstChar        uint16
	tmLastChar         uint16
	tmDefaultChar      uint16
	tmBreakChar        uint16
	tmItalic           byte
	tmUnderlined       byte
	tmStruckOut        byte
	tmPitchAndFamily   byte
	tmCharSet          byte
}

type canvasState struct {
	offsetX, offsetY float32
	matrix           view.Matrix
	alpha            float32
	clip             view.Rect
}

type fontKey struct {
	height    int32
	bold      bool
	weight    int
	family    string
	families  *view.FontFamilySet
	italic    bool
	monospace bool
}

type gdiFontInfo struct {
	height      float32
	ascent      float32
	asciiWidths [95]float32 // printable ASCII 0x20..0x7e, in DIPs
	asciiReady  bool
}

type gdiCanvas struct {
	hdc       uintptr
	hbitmap   uintptr
	oldBitmap uintptr
	bits      unsafe.Pointer
	widthPx   int32
	heightPx  int32
	widthDip  float32
	heightDip float32
	scale     float32

	state canvasState
	stack []canvasState
	fonts map[fontKey]uintptr
	infos map[uintptr]*gdiFontInfo
}

var _ windowCanvas = (*gdiCanvas)(nil)

type canvasMetrics struct {
	width   float32
	height  float32
	density float32
}

type canvasRenderer struct {
	backend     string
	accelerated bool
}

type windowCanvas interface {
	view.PartialCanvas
	metrics() canvasMetrics
	renderer() canvasRenderer
	beginFrame()
	presentFrame(hdc uintptr) bool
	dispose()
}

// SupportsPartialPaint reports that the retained DIB preserves pixels outside
// the current clip between paint passes.
func (c *gdiCanvas) SupportsPartialPaint() bool { return true }

func (c *gdiCanvas) ClipBounds() view.Rect {
	if c == nil {
		return view.Rect{}
	}
	return c.state.clip
}

func (c *gdiCanvas) metrics() canvasMetrics {
	return canvasMetrics{width: c.widthDip, height: c.heightDip, density: c.scale}
}

func (c *gdiCanvas) renderer() canvasRenderer {
	return canvasRenderer{backend: "Win32 GDI"}
}

func (c *gdiCanvas) needsWindowDC() bool { return true }

func (c *gdiCanvas) beginFrame() {}

func (c *gdiCanvas) presentFrame(hdc uintptr) bool {
	c.blitTo(hdc)
	return true
}

// newGDICanvas creates a DIP-backed drawing surface. density is the DPI
// scale (1.0 at 96 DPI), matching system.Window.Metrics.
func newGDICanvas(widthDip, heightDip, density float32) (*gdiCanvas, error) {
	if widthDip <= 0 || heightDip <= 0 {
		return nil, errors.New("goview: empty canvas")
	}
	scale := density
	if scale <= 0 {
		scale = 1
	}
	widthPx := int32(math.Ceil(float64(widthDip * scale)))
	heightPx := int32(math.Ceil(float64(heightDip * scale)))
	if widthPx < 1 {
		widthPx = 1
	}
	if heightPx < 1 {
		heightPx = 1
	}
	hdc, _, _ := procCreateCompatibleDC.Call(0)
	if hdc == 0 {
		return nil, errors.New("goview: CreateCompatibleDC failed")
	}
	bmi := bitmapInfo{header: bitmapInfoHeader{
		biWidth:       widthPx,
		biHeight:      -heightPx,
		biPlanes:      1,
		biBitCount:    32,
		biCompression: biRGB,
	}}
	bmi.header.biSize = uint32(unsafe.Sizeof(bmi.header))
	var bits unsafe.Pointer
	hbitmap, _, _ := procCreateDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&bmi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if hbitmap == 0 || bits == nil {
		procDeleteDC.Call(hdc)
		return nil, errors.New("goview: CreateDIBSection failed")
	}
	old, _, _ := procSelectObject.Call(hdc, hbitmap)
	procSetBkMode.Call(hdc, transparentBk)
	procSetTextAlign.Call(hdc, 0)
	c := &gdiCanvas{
		hdc:       hdc,
		hbitmap:   hbitmap,
		oldBitmap: old,
		bits:      bits,
		widthPx:   widthPx,
		heightPx:  heightPx,
		widthDip:  widthDip,
		heightDip: heightDip,
		scale:     scale,
		state: canvasState{
			matrix: view.IdentityMatrix(),
			alpha:  1,
			clip:   view.Rect{Right: widthDip, Bottom: heightDip},
		},
		fonts: make(map[fontKey]uintptr),
		infos: make(map[uintptr]*gdiFontInfo),
	}
	return c, nil
}

func (c *gdiCanvas) dispose() {
	if c == nil {
		return
	}
	for _, font := range c.fonts {
		if font != 0 {
			procDeleteObject.Call(font)
		}
	}
	c.fonts = nil
	if c.hdc != 0 {
		if c.oldBitmap != 0 {
			procSelectObject.Call(c.hdc, c.oldBitmap)
		}
		if c.hbitmap != 0 {
			procDeleteObject.Call(c.hbitmap)
		}
		procDeleteDC.Call(c.hdc)
		c.hdc = 0
	}
}

func (c *gdiCanvas) blitTo(dst uintptr) {
	if c == nil || c.hdc == 0 {
		return
	}
	procGdiFlush.Call()
	procBitBlt.Call(
		dst, 0, 0, uintptr(c.widthPx), uintptr(c.heightPx),
		c.hdc, 0, 0, srcCopy,
	)
}

func (c *gdiCanvas) Save() {
	if c == nil {
		return
	}
	c.ensureState()
	c.stack = append(c.stack, c.state)
}

func (c *gdiCanvas) ensureState() {
	if c.state.matrix == (view.Matrix{}) {
		c.state.matrix = view.IdentityMatrix()
	}
	if c.state.alpha == 0 {
		c.state.alpha = 1
	}
}

func (c *gdiCanvas) Restore() {
	if c == nil || len(c.stack) == 0 {
		return
	}
	c.state = c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
}

func (c *gdiCanvas) Translate(dx, dy float32) {
	if c == nil {
		return
	}
	c.ensureState()
	c.state.offsetX += dx
	c.state.offsetY += dy
	c.state.matrix = c.state.matrix.Multiply(view.TranslationMatrix(dx, dy))
}

func (c *gdiCanvas) Transform(matrix view.Matrix) {
	if c != nil {
		c.ensureState()
		c.state.matrix = c.state.matrix.Multiply(matrix)
	}
}

func (c *gdiCanvas) Alpha(alpha float32) {
	if c != nil {
		c.ensureState()
		c.state.alpha *= clampUnit(alpha)
	}
}

func (c *gdiCanvas) ClipRect(r view.Rect) {
	if c == nil {
		return
	}
	c.ensureState()
	r = c.state.matrix.TransformRect(r)
	c.state.clip = intersectRect(c.state.clip, r)
}

func (c *gdiCanvas) ClipRoundRect(r view.Rect, _ float32) {
	c.ClipRect(r)
}

func clampUnit(value float32) float32 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func intersectRect(a, b view.Rect) view.Rect {
	if b.Left > a.Left {
		a.Left = b.Left
	}
	if b.Top > a.Top {
		a.Top = b.Top
	}
	if b.Right < a.Right {
		a.Right = b.Right
	}
	if b.Bottom < a.Bottom {
		a.Bottom = b.Bottom
	}
	if a.Right < a.Left {
		a.Right = a.Left
	}
	if a.Bottom < a.Top {
		a.Bottom = a.Top
	}
	return a
}

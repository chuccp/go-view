//go:build windows

package win32

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"github.com/chuccp/go-view/internal/util"
)

const (
	acSrcOver  = 0
	acSrcAlpha = 1
	ulwAlpha   = 0x00000002
)

var (
	procUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	procGetDC               = user32.NewProc("GetDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
)

type blendFunction struct {
	blendOp             byte
	blendFlags          byte
	sourceConstantAlpha byte
	alphaFormat         byte
}

// layeredCanvas presents a Direct2D frame through a 32-bit premultiplied DIB
// and UpdateLayeredWindow. The window's hit region follows the alpha channel,
// so fully transparent pixels let pointer input reach the window below.
type layeredCanvas struct {
	*d2dCanvas
	surface *gdiCanvas
	hwnd    uintptr
	opacity float32
}

var _ windowCanvas = (*layeredCanvas)(nil)

// newLayeredCanvas creates a per-pixel-alpha drawing surface. hwnd may be zero
// in tests; presentation is skipped until a window is attached.
func newLayeredCanvas(hwnd uintptr, widthDip, heightDip, density float32) (*layeredCanvas, error) {
	if widthDip <= 0 || heightDip <= 0 {
		return nil, errors.New("goview: empty layered canvas")
	}
	if density <= 0 {
		density = 1
	}
	surface, err := newGDICanvas(widthDip, heightDip, density)
	if err != nil {
		return nil, err
	}
	if err := loadD2DRuntime(); err != nil {
		surface.dispose()
		return nil, err
	}
	props := d2dRenderTargetProperties{
		renderTargetType: 0, // default: the DC render target is software
		pixelFormat:      d2dPixelFormat{format: dxgiFormatBGRA, alphaMode: d2dAlphaModePremult},
		dpiX:             96 * density,
		dpiY:             96 * density,
	}
	var target uintptr
	if _, err := comCall(
		d2dFactory,
		16, // ID2D1Factory::CreateDCRenderTarget
		uintptr(unsafe.Pointer(&props)),
		uintptr(unsafe.Pointer(&target)),
	); err != nil {
		surface.dispose()
		return nil, fmt.Errorf("goview: CreateDCRenderTarget: %w", err)
	}
	if target == 0 {
		surface.dispose()
		return nil, errors.New("goview: Direct2D returned a nil DC render target")
	}
	bind := rect{right: surface.widthPx, bottom: surface.heightPx}
	if _, err := comCall(
		target,
		57, // ID2D1DCRenderTarget::BindDC
		surface.hdc,
		uintptr(unsafe.Pointer(&bind)),
	); err != nil {
		releaseCOM(target)
		surface.dispose()
		return nil, fmt.Errorf("goview: BindDC: %w", err)
	}
	canvas, err := newD2DCanvasForTarget(target, widthDip, heightDip, density)
	if err != nil {
		surface.dispose()
		return nil, err
	}
	return &layeredCanvas{
		d2dCanvas: canvas,
		surface:   surface,
		hwnd:      hwnd,
		opacity:   1,
	}, nil
}

// SupportsPartialPaint is false because each frame starts from a cleared
// surface; stale pixels must never survive between paints.
func (c *layeredCanvas) SupportsPartialPaint() bool { return false }

func (c *layeredCanvas) renderer() canvasRenderer {
	return canvasRenderer{backend: "Win32 Direct2D layered"}
}

func (c *layeredCanvas) needsWindowDC() bool { return false }

func (c *layeredCanvas) beginFrame() {
	if c == nil || c.d2dCanvas == nil {
		return
	}
	if c.surface != nil && c.surface.bits != nil {
		size := int(c.surface.widthPx) * int(c.surface.heightPx) * 4
		clear(unsafe.Slice((*byte)(c.surface.bits), size))
	}
	c.d2dCanvas.beginFrame()
}

func (c *layeredCanvas) presentFrame(_ uintptr) bool {
	if c == nil || c.d2dCanvas == nil {
		return false
	}
	if !c.d2dCanvas.presentFrame(0) {
		return false
	}
	procGdiFlush.Call()
	// A failed UpdateLayeredWindow is usually persistent (invalid window or
	// DC). Dropping the canvas would invalidate and repaint in a tight loop,
	// so keep it and let the next paint retry.
	c.present()
	return true
}

// present pushes the current DIB to the layered window without redrawing.
func (c *layeredCanvas) present() bool {
	if c == nil || c.surface == nil {
		return false
	}
	if c.d2dCanvas != nil && c.d2dCanvas.drawing {
		return false
	}
	if c.hwnd == 0 {
		return true
	}
	if iconic, _, _ := procIsIconic.Call(c.hwnd); iconic != 0 {
		return true
	}
	screen, _, _ := procGetDC.Call(0)
	if screen == 0 {
		return false
	}
	defer procReleaseDC.Call(0, screen)
	// Submit the client size rather than the DIB size. A 1px DIB rounding
	// difference would otherwise make UpdateLayeredWindow resize the window
	// and trigger a WM_SIZE/paint loop.
	size := sizeT{cx: c.surface.widthPx, cy: c.surface.heightPx}
	var client rect
	if ret, _, _ := procGetClientRect.Call(c.hwnd, uintptr(unsafe.Pointer(&client))); ret != 0 {
		if client.right > 0 && client.bottom > 0 {
			size = sizeT{cx: client.right, cy: client.bottom}
		}
	}
	source := point{}
	alpha := uint8(math.Round(float64(util.Clamp01(c.opacity)) * 255))
	blend := blendFunction{
		blendOp:             acSrcOver,
		sourceConstantAlpha: alpha,
		alphaFormat:         acSrcAlpha,
	}
	ret, _, _ := procUpdateLayeredWindow.Call(
		c.hwnd,
		screen,
		0, // keep the current window position
		uintptr(unsafe.Pointer(&size)),
		c.surface.hdc,
		uintptr(unsafe.Pointer(&source)),
		0,
		uintptr(unsafe.Pointer(&blend)),
		ulwAlpha,
	)
	return ret != 0
}

func (c *layeredCanvas) dispose() {
	if c == nil {
		return
	}
	if c.d2dCanvas != nil {
		c.d2dCanvas.dispose()
		c.d2dCanvas = nil
	}
	if c.surface != nil {
		c.surface.dispose()
		c.surface = nil
	}
}

// refreshLayered re-presents the last frame after an opacity or hit-test
// change. It is a no-op for opaque windows.
func (w *win32Window) refreshLayered() {
	if w == nil || !w.transparent || w.transparentGPU {
		return
	}
	if w.sceneRenderer != nil {
		w.sceneRenderer.repaint()
		return
	}
	canvas, ok := w.canvas.(*layeredCanvas)
	if !ok {
		return
	}
	canvas.opacity = util.Clamp01(w.opacity)
	canvas.present()
}

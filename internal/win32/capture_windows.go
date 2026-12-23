//go:build windows

package win32

import (
	"errors"
	"image"
	"math"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

const (
	captureBlt = 0x40000000
)

var (
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
)

// CaptureWindowRect copies a client-area rectangle from the desktop
// composition result. This includes native video and WebView child windows.
func (w *win32Window) CaptureWindowRect(bounds view.Rect, density float32) (*image.RGBA, error) {
	if w == nil || w.hwnd == 0 || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return nil, errors.New("goview: invalid capture bounds")
	}
	if density <= 0 {
		density = 1
	}
	origin := point{}
	if ok, _, _ := procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		return nil, errors.New("goview: ClientToScreen failed")
	}
	x := int32(math.Round(float64(origin.x) + float64(bounds.Left)*float64(density)))
	y := int32(math.Round(float64(origin.y) + float64(bounds.Top)*float64(density)))
	width := int(math.Round(float64(bounds.Width()) * float64(density)))
	height := int(math.Round(float64(bounds.Height()) * float64(density)))
	if width <= 0 || height <= 0 {
		return nil, errors.New("goview: invalid capture size")
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, errors.New("goview: GetDC failed")
	}
	defer procReleaseDC.Call(0, screenDC)
	memoryDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	if memoryDC == 0 {
		return nil, errors.New("goview: CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memoryDC)
	bitmap, _, _ := procCreateCompatibleBitmap.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, errors.New("goview: CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bitmap)
	old, _, _ := procSelectObject.Call(memoryDC, bitmap)
	if old == 0 {
		return nil, errors.New("goview: SelectObject failed")
	}
	defer procSelectObject.Call(memoryDC, old)
	if ok, _, _ := procBitBlt.Call(
		memoryDC,
		0,
		0,
		uintptr(width),
		uintptr(height),
		screenDC,
		uintptr(x),
		uintptr(y),
		srcCopy|captureBlt,
	); ok == 0 {
		return nil, errors.New("goview: BitBlt failed")
	}

	pixels := make([]byte, width*height*4)
	info := bitmapInfo{}
	info.header.biSize = uint32(unsafe.Sizeof(info.header))
	info.header.biWidth = int32(width)
	info.header.biHeight = -int32(height)
	info.header.biPlanes = 1
	info.header.biBitCount = 32
	info.header.biCompression = 0
	rows, _, _ := procGetDIBits.Call(
		memoryDC,
		bitmap,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&info)),
		dibRGBColors,
	)
	if rows == 0 {
		return nil, errors.New("goview: GetDIBits failed")
	}

	frame := image.NewRGBA(image.Rect(0, 0, width, height))
	for i := 0; i < len(pixels); i += 4 {
		frame.Pix[i] = pixels[i+2]
		frame.Pix[i+1] = pixels[i+1]
		frame.Pix[i+2] = pixels[i]
		frame.Pix[i+3] = 0xff
	}
	return frame, nil
}

// CaptureMedia captures the current media surface rectangle.
func (w *win32Window) CaptureMedia(id uint64) (*image.RGBA, error) {
	videoSurfacesMu.Lock()
	surface := videoSurfaces[id]
	videoSurfacesMu.Unlock()
	if surface == nil || surface.hwnd == 0 {
		return nil, errors.New("goview: media surface is unavailable")
	}
	return w.CaptureWindowRect(surface.rect, float32(surface.owner.dpi())/96)
}

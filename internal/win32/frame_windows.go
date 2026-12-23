//go:build windows

package win32

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

var (
	_ system.WindowDragger        = (*win32Window)(nil)
	_ system.WindowTitleBarInsets = (*win32Window)(nil)
)

// captionlessHitTest keeps resize borders on a window whose client area covers
// the whole frame. Dragging is started explicitly with BeginDrag.
func (w *win32Window) captionlessHitTest(lParam uintptr) uintptr {
	if w == nil || w.hwnd == 0 {
		return htClient
	}
	if !w.resizable {
		return htClient
	}
	if zoomed, _, _ := procIsZoomed.Call(w.hwnd); zoomed != 0 {
		return htClient
	}
	var windowRect rect
	if ret, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&windowRect))); ret == 0 {
		return htClient
	}
	dpi := w.dpi()
	if dpi <= 0 {
		dpi = 96
	}
	border := int32(math.Round(6 * float64(dpi) / 96))
	x := int32(int16(uint16(lParam)))
	y := int32(int16(uint16(lParam >> 16)))
	left := x >= windowRect.left && x < windowRect.left+border
	right := x < windowRect.right && x >= windowRect.right-border
	top := y >= windowRect.top && y < windowRect.top+border
	bottom := y < windowRect.bottom && y >= windowRect.bottom-border
	switch {
	case top && left:
		return htTopLeft
	case top && right:
		return htTopRight
	case bottom && left:
		return htBottomLeft
	case bottom && right:
		return htBottomRight
	case left:
		return htLeft
	case right:
		return htRight
	case top:
		return htTop
	case bottom:
		return htBottom
	default:
		return htClient
	}
}

// BeginDrag starts a native window move loop.
func (w *win32Window) BeginDrag() {
	if w == nil || w.hwnd == 0 {
		return
	}
	var cursor point
	if ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor))); ret == 0 {
		cursor = point{}
	}
	procReleaseCapture.Call()
	procSendMessageW.Call(
		w.hwnd,
		wmNCLButtonDown,
		htCaption,
		uintptr(uint16(cursor.x))|uintptr(uint16(cursor.y))<<16,
	)
}

// TitleBarInsets is zero because a Windows hidden title bar expects the app to
// draw its own window buttons.
func (w *win32Window) TitleBarInsets() view.Insets { return view.Insets{} }

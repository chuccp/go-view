//go:build windows

package win32

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	wmGetMinMaxInfo = 0x0024

	swRestore                       = 9
	swMaximize                      = 3
	swMinimize                      = 6
	gwlStyle                uintptr = ^uintptr(15)
	gwlExStyle              uintptr = ^uintptr(19)
	wsExTransparent                 = 0x00000020
	wsExToolWindow                  = 0x00000080
	wsExLayered                     = 0x00080000
	wsExNoRedirectionBitmap         = 0x00200000
	lwaAlpha                        = 0x00000002
	swpFrameChanged                 = 0x0020
	monitorDefaultToNearest         = 2
	flashwAll                       = 0x00000003
	flashwTimerNoForeground         = 0x0000000C
)

type windowPlacement struct {
	length   uint32
	flags    uint32
	showCmd  uint32
	ptMin    point
	ptMax    point
	rcNormal rect
}

type minMaxInfo struct {
	reserved     point
	maxSize      point
	maxPosition  point
	minTrackSize point
	maxTrackSize point
}

type monitorInfo struct {
	size    uint32
	monitor rect
	work    rect
	flags   uint32
}

type flashInfo struct {
	size    uint32
	hwnd    uintptr
	flags   uint32
	count   uint32
	timeout uint32
}

const (
	hwindowTopmost    = ^uintptr(0)
	hwindowNotTopmost = ^uintptr(1)
)

var (
	procGetWindowPlacement         = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement         = user32.NewProc("SetWindowPlacement")
	procGetWindowLongPtrW          = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW          = user32.NewProc("SetWindowLongPtrW")
	procIsZoomed                   = user32.NewProc("IsZoomed")
	procMonitorFromWindow          = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW            = user32.NewProc("GetMonitorInfoW")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procFlashWindowEx              = user32.NewProc("FlashWindowEx")
	procEnableWindow               = user32.NewProc("EnableWindow")
)

var _ system.WindowControllerBackend = (*win32Window)(nil)
var _ system.WindowBoundsProvider = (*win32Window)(nil)
var _ system.WindowStateObserverBackend = (*win32Window)(nil)

// WindowState reports the current Win32 presentation state.
func (w *win32Window) WindowState() system.WindowState {
	if w == nil || w.hwnd == 0 {
		return system.WindowStateNormal
	}
	if w.fullscreen {
		return system.WindowStateFullscreen
	}
	if iconic, _, _ := procIsIconic.Call(w.hwnd); iconic != 0 {
		return system.WindowStateMinimized
	}
	if zoomed, _, _ := procIsZoomed.Call(w.hwnd); zoomed != 0 {
		return system.WindowStateMaximized
	}
	return system.WindowStateNormal
}

// Maximize maximizes the window.
func (w *win32Window) Maximize() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if w.fullscreen {
		w.SetFullscreen(false)
	}
	procShowWindow.Call(w.hwnd, swMaximize)
	w.notifyWindowState()
}

// Unmaximize restores a maximized window.
func (w *win32Window) Unmaximize() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if w.fullscreen {
		w.SetFullscreen(false)
		return
	}
	if zoomed, _, _ := procIsZoomed.Call(w.hwnd); zoomed != 0 {
		procShowWindow.Call(w.hwnd, swRestore)
	}
	w.notifyWindowState()
}

// Minimize minimizes the window.
func (w *win32Window) Minimize() {
	if w != nil && w.hwnd != 0 {
		procShowWindow.Call(w.hwnd, swMinimize)
		w.notifyWindowState()
	}
}

// Restore returns a minimized or maximized window to normal presentation.
func (w *win32Window) Restore() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if w.fullscreen {
		w.SetFullscreen(false)
	}
	procShowWindow.Call(w.hwnd, swRestore)
	w.notifyWindowState()
}

// SetFullscreen switches between the normal frame and a monitor-sized popup.
func (w *win32Window) SetFullscreen(enabled bool) {
	if w == nil || w.hwnd == 0 || w.fullscreen == enabled {
		return
	}
	if enabled {
		w.savedPlacement.length = uint32(unsafe.Sizeof(w.savedPlacement))
		if ret, _, _ := procGetWindowPlacement.Call(
			w.hwnd,
			uintptr(unsafe.Pointer(&w.savedPlacement)),
		); ret == 0 {
			return
		}
		style, _, _ := procGetWindowLongPtrW.Call(w.hwnd, gwlStyle)
		exStyle, _, _ := procGetWindowLongPtrW.Call(w.hwnd, gwlExStyle)
		w.savedStyle = style
		w.savedExStyle = exStyle
		popupStyle := (uint32(style) &^ uint32(wsOverlappedWindow)) | uint32(0x80000000)
		procSetWindowLongPtrW.Call(w.hwnd, gwlStyle, uintptr(popupStyle))

		monitor, _, _ := procMonitorFromWindow.Call(w.hwnd, monitorDefaultToNearest)
		if monitor == 0 {
			procSetWindowLongPtrW.Call(w.hwnd, gwlStyle, style)
			procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, exStyle)
			return
		}
		info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
		success, _, _ := procGetMonitorInfoW.Call(
			monitor,
			uintptr(unsafe.Pointer(&info)),
		)
		if success == 0 {
			procSetWindowLongPtrW.Call(w.hwnd, gwlStyle, style)
			procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, exStyle)
			return
		}
		w.fullscreen = true
		procSetWindowPos.Call(
			w.hwnd,
			hwindowTopmost,
			uintptr(int32ToUintptr(info.monitor.left)),
			uintptr(int32ToUintptr(info.monitor.top)),
			uintptr(int32ToUintptr(info.monitor.right-info.monitor.left)),
			uintptr(int32ToUintptr(info.monitor.bottom-info.monitor.top)),
			swpFrameChanged|swpNoActivate,
		)
		procShowWindow.Call(w.hwnd, swMaximize)
		w.notifyWindowState()
		return
	}

	w.fullscreen = false
	procSetWindowLongPtrW.Call(w.hwnd, gwlStyle, w.savedStyle)
	procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, w.savedExStyle)
	if w.savedPlacement.length != 0 {
		procSetWindowPlacement.Call(
			w.hwnd,
			uintptr(unsafe.Pointer(&w.savedPlacement)),
		)
	}
	procSetWindowPos.Call(
		w.hwnd, 0, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged,
	)
	w.notifyWindowState()
}

// SetMinimumSize stores DIP limits consumed by WM_GETMINMAXINFO.
func (w *win32Window) SetMinimumSize(width, height int) {
	if w != nil {
		w.minWidth, w.minHeight = max(width, 0), max(height, 0)
	}
}

// SetMaximumSize stores DIP limits consumed by WM_GETMINMAXINFO.
func (w *win32Window) SetMaximumSize(width, height int) {
	if w != nil {
		w.maxWidth, w.maxHeight = max(width, 0), max(height, 0)
	}
}

func (w *win32Window) applyMinMaxInfo(pointer uintptr) {
	if w == nil || pointer == 0 {
		return
	}
	info := (*minMaxInfo)(pointerFromAddress(pointer))
	dpi := float64(w.dpi()) / 96
	if dpi <= 0 {
		dpi = 1
	}
	style, _, _ := procGetWindowLongPtrW.Call(w.hwnd, gwlStyle)
	exStyle, _, _ := procGetWindowLongPtrW.Call(w.hwnd, gwlExStyle)
	if w.minWidth > 0 {
		width := int32(math.Round(float64(w.minWidth) * dpi))
		info.minTrackSize.x, _ = adjustedWindowSize(
			width,
			1,
			uint32(style),
			uint32(exStyle),
			uint32(w.dpi()),
		)
	}
	if w.minHeight > 0 {
		height := int32(math.Round(float64(w.minHeight) * dpi))
		_, info.minTrackSize.y = adjustedWindowSize(
			1,
			height,
			uint32(style),
			uint32(exStyle),
			uint32(w.dpi()),
		)
	}
	if w.maxWidth > 0 {
		width := int32(math.Round(float64(w.maxWidth) * dpi))
		info.maxTrackSize.x, _ = adjustedWindowSize(
			width,
			1,
			uint32(style),
			uint32(exStyle),
			uint32(w.dpi()),
		)
	}
	if w.maxHeight > 0 {
		height := int32(math.Round(float64(w.maxHeight) * dpi))
		_, info.maxTrackSize.y = adjustedWindowSize(
			1,
			height,
			uint32(style),
			uint32(exStyle),
			uint32(w.dpi()),
		)
	}
}

// SetAlwaysOnTop toggles HWND_TOPMOST.
func (w *win32Window) SetAlwaysOnTop(enabled bool) {
	if w == nil || w.hwnd == 0 {
		return
	}
	target := hwindowNotTopmost
	if enabled {
		target = hwindowTopmost
	}
	procSetWindowPos.Call(
		w.hwnd,
		target,
		0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate,
	)
}

// SetOpacity applies layered-window alpha. Transparent windows fold the
// value into UpdateLayeredWindow's SourceConstantAlpha instead of using
// SetLayeredWindowAttributes, which cannot be combined with per-pixel alpha.
func (w *win32Window) SetOpacity(opacity float32) {
	if w == nil || w.hwnd == 0 {
		return
	}
	w.opacity = opacity
	w.opacityBits.Store(math.Float32bits(opacity))
	if w.transparentGPU {
		return
	}
	if w.transparent {
		w.refreshLayered()
		return
	}
	w.syncLayeredStyles()
	alpha := uintptr(math.Round(float64(opacity) * 255))
	procSetLayeredWindowAttributes.Call(w.hwnd, 0, alpha, lwaAlpha)
}

func (w *win32Window) currentOpacity() float32 {
	if w == nil {
		return 1
	}
	return math.Float32frombits(w.opacityBits.Load())
}

// SetIgnoreMouseEvents toggles WS_EX_TRANSPARENT.
func (w *win32Window) SetIgnoreMouseEvents(enabled bool) {
	if w == nil || w.hwnd == 0 {
		return
	}
	w.ignoreMouse = enabled
	w.syncLayeredStyles()
	w.refreshLayered()
}

func (w *win32Window) syncLayeredStyles() {
	style, _, _ := procGetWindowLongPtrW.Call(w.hwnd, gwlExStyle)
	exStyle := uint32(style)
	if w.transparentGPU {
		if w.ignoreMouse {
			exStyle |= wsExTransparent
		} else {
			exStyle &^= wsExTransparent
		}
		procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, uintptr(exStyle))
		return
	}
	needLayered := (w.transparent && !w.transparentGPU) || w.opacity < 1 || w.ignoreMouse
	if needLayered {
		exStyle |= wsExLayered
	} else if w.layered {
		exStyle &^= wsExLayered
	}
	if w.ignoreMouse {
		exStyle |= wsExTransparent
	} else {
		exStyle &^= wsExTransparent
	}
	procSetWindowLongPtrW.Call(w.hwnd, gwlExStyle, uintptr(exStyle))
	w.layered = needLayered
	procSetWindowPos.Call(
		w.hwnd, 0, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged,
	)
}

// RequestAttention flashes the caption until the window reaches foreground.
func (w *win32Window) RequestAttention() {
	if w == nil || w.hwnd == 0 {
		return
	}
	info := flashInfo{
		size:  uint32(unsafe.Sizeof(flashInfo{})),
		hwnd:  w.hwnd,
		flags: flashwAll | flashwTimerNoForeground,
	}
	procFlashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
}

func int32ToUintptr(value int32) uintptr {
	return uintptr(uint32(value))
}

// WindowBounds returns top-left screen DIPs plus the current client size.
func (w *win32Window) WindowBounds() (x, y, width, height int) {
	if w == nil || w.hwnd == 0 {
		return 0, 0, 0, 0
	}
	var bounds rect
	if ret, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&bounds))); ret == 0 {
		return 0, 0, 0, 0
	}
	scale := float64(w.dpi()) / 96
	if scale <= 0 {
		scale = 1
	}
	contentWidth, contentHeight, _ := w.Metrics()
	return int(math.Round(float64(bounds.left) / scale)),
		int(math.Round(float64(bounds.top) / scale)),
		int(math.Round(float64(contentWidth))),
		int(math.Round(float64(contentHeight)))
}

// ClientOrigin reports the screen-DIP position of the client-area origin.
func (w *win32Window) ClientOrigin() (x, y int) {
	if w == nil || w.hwnd == 0 {
		return 0, 0
	}
	point := point{}
	if ret, _, _ := procClientToScreen.Call(
		w.hwnd,
		uintptr(unsafe.Pointer(&point)),
	); ret == 0 {
		return 0, 0
	}
	scale := float64(w.dpi()) / 96
	if scale <= 0 {
		scale = 1
	}
	return int(math.Round(float64(point.x) / scale)),
		int(math.Round(float64(point.y) / scale))
}

// SetWindowModal enables or disables interaction with the owner window.
func (w *win32Window) SetWindowModal(parent system.Window, modal bool) bool {
	if w == nil || w.hwnd == 0 {
		return false
	}
	parentWindow, ok := parent.(*win32Window)
	if !ok || parentWindow == nil || parentWindow.hwnd == 0 {
		return false
	}
	procEnableWindow.Call(parentWindow.hwnd, boolUintptr(!modal))
	if modal {
		procSetForegroundWindow.Call(w.hwnd)
		procSetFocus.Call(w.hwnd)
	} else {
		procSetForegroundWindow.Call(parentWindow.hwnd)
		procSetFocus.Call(parentWindow.hwnd)
	}
	return true
}

func boolUintptr(value bool) uintptr {
	if value {
		return 1
	}
	return 0
}

// SetWindowStateHandler installs the native state change callback.
func (w *win32Window) SetWindowStateHandler(handler func(system.WindowState)) bool {
	if w == nil {
		return false
	}
	w.windowStateHandler = handler
	return true
}

func (w *win32Window) notifyWindowState() {
	if w == nil || w.windowStateHandler == nil {
		return
	}
	state := w.WindowState()
	if w.windowStateKnown && state == w.lastWindowState {
		return
	}
	w.windowStateKnown = true
	w.lastWindowState = state
	w.windowStateHandler(state)
}

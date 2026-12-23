//go:build windows && (amd64 || arm64)

package win32

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func win32WndProc(hwnd, message, wParam, lParam uintptr) (ret uintptr) {
	w := lookupWin32Window(hwnd)
	if w == nil || w.host == nil {
		return defWindowProc(hwnd, message, wParam, lParam)
	}
	defer func() {
		if r := recover(); r != nil {
			if w.host != nil {
				w.host.ReportPanic(r)
			}
			ret = 0
		}
	}()
	return w.handleMessage(message, wParam, lParam)
}

func defWindowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	ret, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return ret
}

func (w *win32Window) handleMessage(message, wParam, lParam uintptr) uintptr {
	if handled, result := w.handleWindowMessage(message, wParam, lParam); handled {
		return result
	}
	if handled, result := w.handleInputMessage(message, wParam, lParam); handled {
		return result
	}
	if handled, result := w.handleIMEMessage(message, wParam, lParam); handled {
		return result
	}
	if handled, result := w.handleSystemMessage(message, wParam, lParam); handled {
		return result
	}
	return defWindowProc(w.hwnd, message, wParam, lParam)
}

func (w *win32Window) handleWindowMessage(message, wParam, lParam uintptr) (bool, uintptr) {
	if handled, result := w.handleAppMessage(message, wParam, lParam); handled {
		return true, result
	}
	return w.handleChromeMessage(message, wParam, lParam)
}

func (w *win32Window) handleAppMessage(message, wParam, lParam uintptr) (bool, uintptr) {
	switch message {
	case wmAppTray:
		if w.backend != nil {
			w.backend.handleTrayMessage(w.hwnd, uint32(lParam))
		}
		return true, 0
	case wmCommand:
		if w.backend != nil && w.backend.menuHandler != nil {
			id := int(wParam & 0xffff)
			if id > 0 {
				w.backend.menuHandler(id)
			}
		}
		return true, 0
	case wmAppWake:
		// Native invalidation consumes the latest state and refresh bit flags.
		w.Invalidate()
		return true, 0
	case wmAppRenderReset:
		if host, ok := w.host.(system.FullRedrawHost); ok {
			host.RequestFullRedraw()
		}
		w.Invalidate()
		return true, 0
	case wmAppFrame:
		w.framePending.Store(false)
		if w.hasPendingInput() {
			// Let input and window movement overtake an already queued frame.
			w.postFrame()
			return true, 0
		}
		if provider, ok := w.host.(system.FrameHost); ok {
			provider.DisplayFrame()
		}
		if state, ok := w.host.(system.PaintStateProvider); !ok || state.NeedsPaint() {
			painted := false
			if w.sceneRenderer != nil {
				w.paintToDC(0)
				painted = true
			} else {
				painted = w.paintDirect()
			}
			if !painted {
				procInvalidateRect.Call(w.hwnd, 0, 0)
				procUpdateWindow.Call(w.hwnd)
			}
		}
		return true, 0
	}
	return false, 0
}

func (w *win32Window) hasPendingInput() bool {
	if w == nil || w.hwnd == 0 {
		return false
	}
	ranges := [...][2]uintptr{
		{wmMouseFirst, wmMouseLast},
		{wmNCLButtonDown, wmNCLButtonDown},
		{wmNCLButtonDown + 1, wmNCLButtonDown + 1},
		{wmKeyDown, wmChar},
		{wmSize, wmSize},
	}
	for _, messageRange := range ranges {
		var message msgT
		found, _, _ := procPeekMessageW.Call(
			uintptr(unsafe.Pointer(&message)),
			w.hwnd,
			messageRange[0],
			messageRange[1],
			0,
		)
		if found != 0 {
			return true
		}
	}
	return false
}

func (w *win32Window) handleChromeMessage(message, wParam, lParam uintptr) (bool, uintptr) {
	switch message {
	case wmEnterSizeMove:
		return true, defWindowProc(w.hwnd, message, wParam, lParam)
	case wmExitSizeMove:
		result := defWindowProc(w.hwnd, message, wParam, lParam)
		// Windows keeps the last interactive-resize bitmap on screen until the
		// window invalidates again. The async renderer may already have
		// published the final scene inside the modal size loop, so force one
		// fresh frame after that loop ends instead of waiting for an unrelated
		// mouse move or paint message to wake the UI.
		w.finishInteractiveSizeMove()
		return true, result
	case wmNCCalcSize:
		if w.captionless && wParam != 0 {
			return true, 0
		}
		return true, defWindowProc(w.hwnd, message, wParam, lParam)
	case wmNCHitTest:
		if w.captionless {
			return true, w.captionlessHitTest(lParam)
		}
		return true, defWindowProc(w.hwnd, message, wParam, lParam)
	case wmSetCursor:
		if uint16(lParam&0xffff) == htClient {
			w.applyCursor()
			return true, 1
		}
		return true, defWindowProc(w.hwnd, message, wParam, lParam)
	case wmEraseBkgnd:
		return true, 1
	case wmPaint:
		w.paint()
		return true, 0
	case wmMove:
		if mover, ok := w.host.(system.WindowMoveHost); ok {
			x, y, _, _ := w.WindowBounds()
			mover.Moved(x, y)
		}
		return true, 0
	case wmSize:
		if wParam == sizeMinimized {
			w.host.Visible(false)
			w.notifyWindowState()
			return true, 0
		}
		if iconic, _, _ := procIsIconic.Call(w.hwnd); iconic == 0 {
			if visible, _, _ := procIsWindowVisible.Call(w.hwnd); visible != 0 {
				w.host.Visible(true)
			}
			width, height, dpi := w.Metrics()
			w.host.Resize(width, height, dpi)
		}
		w.notifyWindowState()
		return true, 0
	case wmGetMinMaxInfo:
		w.applyMinMaxInfo(lParam)
		return true, 0
	case wmShowWindow:
		w.host.Visible(wParam != 0)
		w.notifyWindowState()
		return true, 0
	case wmActivate:
		if uint32(wParam&0xffff) != waInactive {
			if w.backend != nil {
				w.backend.activeHwnd = w.hwnd
			}
		}
		w.host.Activate(uint32(wParam&0xffff) != waInactive)
		return true, 0
	case wmClose:
		w.host.CloseRequested()
		return true, 0
	case wmDestroy:
		win32RegistryMu.Lock()
		delete(win32Registry, w.hwnd)
		win32RegistryMu.Unlock()
		w.host.NativeDestroyed()
		return true, 0
	}
	return false, 0
}

func (w *win32Window) handleInputMessage(message, wParam, lParam uintptr) (bool, uintptr) {
	switch message {
	case wmMouseMove:
		w.trackMouse()
		x, y := w.clientPoint(lParam)
		w.host.MouseMove(x, y)
		return true, 0
	case wmMouseLeave:
		w.tracking = false
		w.host.MouseLeave()
		return true, 0
	case wmLButtonDn, wmRButtonDn, wmMButtonDn:
		button := mouseButtonForMessage(message)
		procSetCapture.Call(w.hwnd)
		w.mouseCapture = true
		x, y := w.clientPoint(lParam)
		w.host.MouseDown(x, y, button)
		return true, 0
	case wmLButtonUp, wmRButtonUp, wmMButtonUp:
		button := mouseButtonForMessage(message)
		x, y := w.clientPoint(lParam)
		w.host.MouseUp(x, y, button)
		if w.mouseCapture {
			w.mouseCapture = false
			procReleaseCapture.Call()
		}
		return true, 0
	case wmMouseWheel:
		x, y := w.screenPoint(lParam)
		delta := int16(uint16(wParam >> 16))
		// DOM: positive deltaY scrolls down; Windows positive is wheel up.
		w.host.MouseWheel(x, y, 0, -float32(delta)/120)
		return true, 0
	case wmKeyDown, wmKeyUp:
		code := view.KeyCode(wParam)
		r := rune(0)
		if message == wmKeyDown {
			r = keyRune(wParam)
		}
		shift := keyPressed(vkShift)
		ctrl := keyPressed(vkControl)
		alt := keyPressed(vkMenu)
		if message == wmKeyDown {
			w.host.KeyDown(code, r, shift, ctrl, alt)
		} else {
			w.host.KeyUp(code, r, shift, ctrl, alt)
		}
		return true, 0
	case wmChar:
		r := rune(wParam)
		if r >= 0x20 && r != 0x7f {
			w.host.TextInput(r)
		}
		return true, 0
	}
	return false, 0
}

func (w *win32Window) handleIMEMessage(message, wParam, lParam uintptr) (bool, uintptr) {
	switch message {
	case wmImeSetContext:
		// The framework draws the composition inline in the focused editor;
		// keep the IME candidate window while hiding its composition window.
		return true, defWindowProc(w.hwnd, message, wParam, lParam&^uintptr(iscShowUICompositionWindow))
	case wmImeStartComposition:
		w.positionIME()
		return true, 0
	case wmImeComposition:
		if w.handleIMEComposition(wParam, lParam) {
			return true, 0
		}
		return true, defWindowProc(w.hwnd, message, wParam, lParam)
	case wmImeEndComposition:
		if w.host != nil {
			w.host.Composition("", 0)
		}
		return true, 0
	}
	return false, 0
}

func (w *win32Window) handleSystemMessage(message, wParam, lParam uintptr) (bool, uintptr) {
	switch message {
	case wmHotKey:
		if w.backend != nil {
			w.backend.dispatchGlobalShortcut(uint32(wParam))
		}
		return true, 0
	case wmDropFiles:
		w.handleDroppedFiles(wParam)
		return true, 0
	case wmSettingChg, wmThemeChg:
		w.host.SystemThemeChanged(systemDarkMode())
		return true, 0
	case wmPowerBroadcast:
		if w.backend != nil {
			w.backend.dispatchPowerMessage(wParam)
		}
		return true, 1
	case wmWTSessionChange:
		if w.backend != nil {
			w.backend.dispatchSessionChange(wParam)
		}
		return true, 0
	case wmDpiChanged:
		w.handleDPIChanged(wParam)
		return true, 0
	}
	return false, 0
}

func (w *win32Window) handleDPIChanged(wParam uintptr) {
	newDPI := float32(uint32(wParam>>16) & 0xffff)
	if newDPI <= 0 {
		newDPI = w.dpi()
	}
	oldDPI := w.lastDPI
	if oldDPI <= 0 {
		oldDPI = systemDPI()
	}
	var r rect
	if ret, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r))); ret != 0 {
		factor := newDPI / oldDPI
		ow := int32(math.Round(float64(r.right-r.left) * float64(factor)))
		oh := int32(math.Round(float64(r.bottom-r.top) * float64(factor)))
		if ow > 0 && oh > 0 {
			procSetWindowPos.Call(
				w.hwnd, 0,
				uintptr(r.left), uintptr(r.top),
				uintptr(ow), uintptr(oh),
				swpNoZOrder|swpNoActivate,
			)
		}
	}
	w.lastDPI = newDPI
	width, height, density := w.Metrics()
	w.host.Resize(width, height, density)
}

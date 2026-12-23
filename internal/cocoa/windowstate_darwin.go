//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

const nsWindowStyleFullScreen uint64 = 1 << 14

var _ system.WindowControllerBackend = (*cocoaWindow)(nil)
var _ system.WindowBoundsProvider = (*cocoaWindow)(nil)
var _ system.WindowStateObserverBackend = (*cocoaWindow)(nil)

// WindowState reports the current AppKit window presentation state.
func (w *cocoaWindow) WindowState() system.WindowState {
	if w == nil || w.window == 0 {
		return system.WindowStateNormal
	}
	if w.window.Send(selector("isMiniaturized")) != 0 {
		return system.WindowStateMinimized
	}
	style := objc.Send[uint64](w.window, selector("styleMask"))
	if style&nsWindowStyleFullScreen != 0 {
		return system.WindowStateFullscreen
	}
	if w.window.Send(selector("isZoomed")) != 0 {
		return system.WindowStateMaximized
	}
	return system.WindowStateNormal
}

// Maximize zooms the window if it is not already maximized.
func (w *cocoaWindow) Maximize() {
	if w == nil || w.window == 0 || w.window.Send(selector("isZoomed")) != 0 {
		return
	}
	w.window.Send(selector("zoom:"), objc.ID(0))
}

// Unmaximize restores a zoomed window.
func (w *cocoaWindow) Unmaximize() {
	if w == nil || w.window == 0 || w.window.Send(selector("isZoomed")) == 0 {
		return
	}
	w.window.Send(selector("zoom:"), objc.ID(0))
}

// Minimize miniaturizes the window.
func (w *cocoaWindow) Minimize() {
	if w != nil && w.window != 0 {
		w.window.Send(selector("miniaturize:"), objc.ID(0))
	}
}

// Restore returns the window to normal, windowed presentation.
func (w *cocoaWindow) Restore() {
	if w == nil || w.window == 0 {
		return
	}
	if w.WindowState() == system.WindowStateFullscreen {
		w.window.Send(selector("toggleFullScreen:"), objc.ID(0))
		return
	}
	if w.window.Send(selector("isMiniaturized")) != 0 {
		w.window.Send(selector("deminiaturize:"), objc.ID(0))
	}
	if w.window.Send(selector("isZoomed")) != 0 {
		w.window.Send(selector("zoom:"), objc.ID(0))
	}
}

// SetFullscreen enters or leaves native fullscreen.
func (w *cocoaWindow) SetFullscreen(enabled bool) {
	if w == nil || w.window == 0 {
		return
	}
	style := objc.Send[uint64](w.window, selector("styleMask"))
	fullscreen := style&nsWindowStyleFullScreen != 0
	if fullscreen != enabled {
		w.window.Send(selector("toggleFullScreen:"), objc.ID(0))
	}
}

// SetMinimumSize applies the minimum content size in DIPs.
func (w *cocoaWindow) SetMinimumSize(width, height int) {
	if w == nil || w.window == 0 {
		return
	}
	w.window.Send(
		selector("setContentMinSize:"),
		nsSize{Width: float64(max(width, 0)), Height: float64(max(height, 0))},
	)
}

// SetMaximumSize applies the maximum content size in DIPs. Zero disables a
// limit on that axis.
func (w *cocoaWindow) SetMaximumSize(width, height int) {
	if w == nil || w.window == 0 {
		return
	}
	maxWidth, maxHeight := width, height
	if maxWidth <= 0 {
		maxWidth = 1 << 30
	}
	if maxHeight <= 0 {
		maxHeight = 1 << 30
	}
	w.window.Send(
		selector("setContentMaxSize:"),
		nsSize{Width: float64(maxWidth), Height: float64(maxHeight)},
	)
}

// SetAlwaysOnTop toggles the AppKit floating window level.
func (w *cocoaWindow) SetAlwaysOnTop(enabled bool) {
	if w == nil || w.window == 0 {
		return
	}
	level := int64(0)
	if enabled {
		level = 3 // NSFloatingWindowLevel
	}
	w.window.Send(selector("setLevel:"), level)
}

// SetOpacity sets NSWindow alpha.
func (w *cocoaWindow) SetOpacity(opacity float32) {
	if w != nil && w.window != 0 {
		w.window.Send(selector("setAlphaValue:"), float64(opacity))
	}
}

// SetIgnoreMouseEvents makes AppKit pass pointer events through the window.
func (w *cocoaWindow) SetIgnoreMouseEvents(enabled bool) {
	if w == nil || w.window == 0 {
		return
	}
	w.ignoreMouse = enabled
	if !w.transparent {
		w.setMouseIgnored(enabled)
		return
	}
	if enabled {
		w.setMouseIgnored(true)
		return
	}
	w.updateTransparentHitTest()
}

// RequestAttention asks the Dock icon to bounce once.
func (w *cocoaWindow) RequestAttention() {
	if w != nil && w.window != 0 {
		application().Send(selector("requestUserAttention:"), int64(10))
	}
}

// WindowBounds returns top-left screen DIPs plus the current content size.
func (w *cocoaWindow) WindowBounds() (x, y, width, height int) {
	if w == nil || w.window == 0 || w.view == 0 {
		return 0, 0, 0, 0
	}
	frame := objc.Send[nsRect](w.window, selector("frame"))
	screens := objc.ID(objc.GetClass("NSScreen")).Send(selector("screens"))
	primary := screens.Send(selector("firstObject"))
	if primary == 0 {
		return 0, 0, 0, 0
	}
	screen := objc.Send[nsRect](primary, selector("frame"))
	content := objc.Send[nsRect](w.view, selector("bounds"))
	x = int(frame.Origin.X + 0.5)
	y = int(screen.Origin.Y + screen.Size.Height - frame.Origin.Y - frame.Size.Height + 0.5)
	width = int(content.Size.Width + 0.5)
	height = int(content.Size.Height + 0.5)
	return x, y, width, height
}

// SetWindowStateHandler installs the native state change callback.
func (w *cocoaWindow) SetWindowStateHandler(handler func(system.WindowState)) bool {
	if w == nil {
		return false
	}
	w.windowStateHandler = handler
	return true
}

func (w *cocoaWindow) notifyWindowState() {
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

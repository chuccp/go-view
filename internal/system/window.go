package system

import (
	"github.com/chuccp/go-view/view"
)

// Options describes a native window to create. Sizes are DIPs.
type Options struct {
	Title     string
	Width     int
	Height    int
	Resizable bool
	MinWidth  int
	MinHeight int
	MaxWidth  int
	MaxHeight int

	// Parent, when non-nil, is used as the placement reference: with Cascade
	// the backend opens the new window 24 DIP down/right of parent, while
	// CenterParent centers it over the parent. It is not an OS owner unless
	// Modal or Utility is set; window-tree semantics are owned by the Window
	// layer.
	Parent       Window
	Cascade      bool
	CenterParent bool
	// Modal marks the child as owned and interaction-blocking for Parent.
	Modal bool
	// Utility creates a small owned tool window that is omitted from the
	// taskbar where the backend supports it.
	Utility bool
	// NoMenu prevents an application menu bar from being attached to this
	// window. Backends with process-global menus may ignore it.
	NoMenu bool
	// NoIcon clears the native title-bar and task-switcher icon for this
	// window where supported.
	NoIcon bool

	// StateKey identifies persisted window bounds. Backends ignore it; the
	// Window layer applies the stored size before creating the native window.
	StateKey string

	// HideTitleBar makes the client area cover the title bar. On Windows the
	// app draws its own controls; on macOS the traffic lights stay visible.
	HideTitleBar bool
	// Frameless removes the native title bar and controls entirely.
	Frameless bool
	// Popup creates a WS_POPUP-style transient window on platforms that
	// distinguish it from a normal top-level window.
	Popup bool
	// Shadow requests the platform's native drop shadow for a popup.
	Shadow bool
	// ImmediatePaint renders directly on the Window thread instead of using an
	// asynchronous scene renderer. Small transient popups use this path.
	ImmediatePaint bool
	// Transparent enables per-pixel alpha presentation. Backends that do not
	// implement TransparentWindowBackend reject it instead of silently
	// drawing an opaque window.
	Transparent bool
}

// Window is one native top-level window.
type Window interface {
	Show()
	Hide()
	Focus()
	SetTitle(title string)
	SetSize(width, height int)
	SetPosition(x, y int)
	Invalidate()
	// Metrics returns the client size in DIPs and the current DPI scale.
	Metrics() (width, height, density float32)
	// Wake is safe to call from any goroutine.
	Wake()
	Destroy()
}

// RectInvalidator lets a Window repaint only a DIP rectangle.
type RectInvalidator interface {
	InvalidateRect(rect view.Rect)
}

// WindowIconSetter is optionally implemented by a Window backend that can
// replace the window and taskbar icon.
type WindowIconSetter interface {
	SetIcon(icon *view.Image) error
}

// WindowInactiveShower is optionally implemented by a Window backend that can
// show a window without activating it or moving keyboard focus.
type WindowInactiveShower interface {
	ShowInactive()
}

// WindowDragger is optionally implemented by a Window backend that can start
// a native window move from a custom title bar.
type WindowDragger interface {
	BeginDrag()
}

// TransparentWindowBackend reports whether windows can present per-pixel
// alpha. The Window layer rejects system.Options.Transparent when the backend
// does not support it.
type TransparentWindowBackend interface {
	SupportsTransparentWindows() bool
}

// WindowTitleBarInsets is optionally implemented by a Window backend that
// keeps native window controls over a hidden title bar.
type WindowTitleBarInsets interface {
	TitleBarInsets() view.Insets
}

// WindowBorderProvider optionally hides the platform-drawn Window frame.
type WindowBorderProvider interface {
	SetBorderVisible(visible bool)
}

// NativeWindowMenuProvider is optionally implemented by a backend that already
// installs a native Window menu, such as AppKit.
type NativeWindowMenuProvider interface {
	HasNativeWindowMenu() bool
}

// WindowState is the native presentation state of a window.
type WindowState uint8

const (
	WindowStateNormal WindowState = iota
	WindowStateMaximized
	WindowStateMinimized
	WindowStateFullscreen
)

// CursorShape identifies a standard native mouse cursor.
type CursorShape int

const (
	CursorDefault CursorShape = iota
	CursorPointer
	CursorText
	CursorCrosshair
	CursorMove
	CursorNotAllowed
	CursorResizeNS
	CursorResizeEW
	CursorResizeNWSE
	CursorResizeNESW
	CursorWait
	CursorHelp
)

// CursorSetter is optionally implemented by a Window that can change the
// mouse cursor shown over its client area.
type CursorSetter interface {
	SetCursor(shape CursorShape)
}

// CaretProvider is optionally implemented by a Host that can report the
// focused text caret in window DIPs. The Win32 backend uses it to place IME
// composition and candidate windows.
type CaretProvider interface {
	CaretRect() (x, y, width, height float32, ok bool)
}

// WindowControllerBackend exposes optional native window presentation
// operations. A backend that implements it must keep all calls on the UI
// thread.
type WindowControllerBackend interface {
	WindowState() WindowState
	Maximize()
	Unmaximize()
	Minimize()
	Restore()
	SetFullscreen(enabled bool)
	SetMinimumSize(width, height int)
	SetMaximumSize(width, height int)
	SetAlwaysOnTop(enabled bool)
	SetOpacity(opacity float32)
	SetIgnoreMouseEvents(enabled bool)
	RequestAttention()
}

// WindowBoundsProvider reports the current outer position and client size in
// screen DIPs. x,y use the top-left of the primary display as origin.
type WindowBoundsProvider interface {
	WindowBounds() (x, y, width, height int)
}

// WindowClientOriginProvider reports the screen-DIP origin of the window's
// client area, excluding native title bars and borders.
type WindowClientOriginProvider interface {
	ClientOrigin() (x, y int)
}

// WindowCornerRadiusProvider applies a rounded native window region.
type WindowCornerRadiusProvider interface {
	SetCornerRadius(radius int)
}

// ModalWindowBackend applies or removes native parent interaction blocking.
type ModalWindowBackend interface {
	SetWindowModal(parent Window, modal bool) bool
}

// WindowStateObserverBackend reports native presentation state changes on the
// UI thread.
type WindowStateObserverBackend interface {
	SetWindowStateHandler(handler func(WindowState)) bool
}

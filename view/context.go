package view

import "context"

// Context is the small view-side contract a widget needs from its owner.
// goview.Context (the Window context) implements it. Context is also canceled
// when the owning Window closes, so widgets can pass it directly to background
// work.
type Context interface {
	context.Context
	// Theme returns the window's current theme.
	Theme() *Theme
	// Density returns the DPI scale, 1 at 96 DPI.
	Density() float32
	// Resources returns the loaded resources, or nil when XML/resources are
	// not in use.
	Resources() *Resources
	// IsUIThread reports whether the caller is on the UI thread.
	IsUIThread() bool
}

// PanicReporter optionally receives panics from user event listeners.
type PanicReporter interface {
	ReportPanic(recovered any)
}

// FrameRequester asks the window to produce display frames while visual state
// is changing. It carries no callback and is safe to call from any goroutine.
type FrameRequester interface {
	RequestFrame() bool
}

// OverlayHost is the low-level Window capability used by Overlay. Application
// code should create an Overlay instead of calling this interface directly.
type OverlayHost interface {
	ShowOverlay(v ViewRef) bool
	DismissOverlay()
	SetOverlayDismissHandler(fn func())
	SetOverlayCancelable(cancelable bool)
	SetOverlayDismissOnDeactivate(dismiss bool)
	HasOverlay() bool
}

// OverlayHostProvider exposes the low-level overlay host to the view package.
// The Window Context implements this without exposing overlay operations as
// Context methods.
type OverlayHostProvider interface {
	OverlayHost() OverlayHost
}

// OverlayStackHost is the optional extension of OverlayHost implemented by
// window contexts that keep a stack of overlays. Dialog, ComboBox and Spinner
// use it to dismiss their own layer without closing a popup opened above them.
type OverlayStackHost interface {
	DismissOverlayView(v ViewRef) bool
}

// dismissOverlayView closes the layer belonging to v. Hosts without a stack
// fall back to dismissing the only overlay.
func dismissOverlayView(host OverlayHost, v ViewRef) {
	if host == nil {
		return
	}
	if stack, ok := host.(OverlayStackHost); ok {
		stack.DismissOverlayView(v)
		return
	}
	host.DismissOverlay()
}

func overlayHostOf(ctx Context) OverlayHost {
	if ctx == nil {
		return nil
	}
	provider, ok := ctx.(OverlayHostProvider)
	if !ok {
		return nil
	}
	return provider.OverlayHost()
}

// WindowDragger is implemented by WindowHost to start a native window move.
// SetWindowDrag uses it for custom title bars.
type WindowDragger interface {
	BeginDrag()
}

// WindowHost groups native window presentation capabilities used internally
// by views. Applications should use the WindowController returned by
// Context.GetWindow instead of calling this host directly.
type WindowHost interface {
	CursorHost
	WindowDragger
	WindowControlsHost
}

// WindowHostProvider is optionally implemented by a View Context.
type WindowHostProvider interface {
	WindowHost() WindowHost
}

func windowHostOf(ctx Context) WindowHost {
	if ctx == nil {
		return nil
	}
	if provider, ok := ctx.(WindowHostProvider); ok {
		if host := provider.WindowHost(); host != nil {
			return host
		}
	}
	host, _ := ctx.(WindowHost)
	return host
}

func cursorHostOf(ctx Context) CursorHost {
	if host := windowHostOf(ctx); host != nil {
		return host
	}
	host, _ := ctx.(CursorHost)
	return host
}

func windowDraggerOf(ctx Context) WindowDragger {
	if host := windowHostOf(ctx); host != nil {
		return host
	}
	host, _ := ctx.(WindowDragger)
	return host
}

func windowControlsHostOf(ctx Context) WindowControlsHost {
	if host := windowHostOf(ctx); host != nil {
		return host
	}
	host, _ := ctx.(WindowControlsHost)
	return host
}

// ClipboardItem is one MIME representation of clipboard data.
type ClipboardItem struct {
	MIME string
	Data []byte
}

// ClipboardData contains MIME representations and files.
type ClipboardData struct {
	Items []ClipboardItem
	Files []string
}

// Clipboard is the multi-format clipboard used by EditText and RichTextEditor.
type Clipboard interface {
	Supported() bool
	Read(formats ...string) (ClipboardData, error)
	Write(data ClipboardData) error
	ReadText() (string, error)
	WriteText(text string) error
	ReadFiles() ([]string, error)
	WriteFiles(paths ...string) error
	Clear() error
}

// ClipboardHost is implemented by window contexts that expose the system
// clipboard. Widgets use it automatically; applications normally load the
// adapter with Context.GetAdapter only when they need direct access.
type ClipboardHost interface {
	Clipboard() Clipboard
}

var fallbackTheme = LightTheme()

func themeOf(ctx Context) *Theme {
	if ctx == nil {
		return fallbackTheme
	}
	if t := ctx.Theme(); t != nil {
		return t
	}
	return fallbackTheme
}

func densityOf(ctx Context) float32 {
	if ctx == nil {
		return 1
	}
	if d := ctx.Density(); d > 0 {
		return d
	}
	return 1
}

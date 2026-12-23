package system

import (
	"time"

	"github.com/chuccp/go-view/view"
)

// RendererInfo describes the active presentation renderer.
type RendererInfo struct {
	Backend     string
	Accelerated bool
}

// RendererProvider is optionally implemented by a Window backend that can
// report its active renderer.
type RendererProvider interface {
	RendererInfo() RendererInfo
}

// RenderTelemetry describes presentation-thread work for the latest frame.
type RenderTelemetry struct {
	SceneGeneration uint64
	FrameSlotWait   time.Duration
	Replay          time.Duration
	Copy            time.Duration
	Present         time.Duration
	Total           time.Duration
	Replayed        bool
	PresentReused   bool
}

// RenderTelemetryProvider exposes presentation-thread frame metrics.
type RenderTelemetryProvider interface {
	LastRenderTelemetry() RenderTelemetry
}

// PaintStateProvider is optionally implemented by a Window backend that can
// avoid walking an unchanged retained view tree.
type PaintStateProvider interface {
	NeedsPaint() bool
}

// PaintTiming describes the retained view pipeline's last paint.
type PaintTiming struct {
	Layout time.Duration
	Draw   time.Duration
	Total  time.Duration
}

// PaintTimingProvider is optionally implemented by a Window backend that
// exposes retained view timing to a renderer.
type PaintTimingProvider interface {
	LastPaintTiming() PaintTiming
}

// FrameTelemetryProvider exposes retained pipeline phase metrics.
type FrameTelemetryProvider interface {
	LastFrameTelemetry() view.FrameTelemetry
}

// SceneHost optionally produces an immutable frame for an asynchronous
// renderer without iterating the View tree on the render thread.
type SceneHost interface {
	BuildFrame(canvas view.Canvas) *view.FrameScene
}

// FullRedrawHost invalidates the complete retained tree after a renderer reset.
type FullRedrawHost interface {
	RequestFullRedraw()
}

// FrameHost runs callbacks queued for one display refresh.
type FrameHost interface {
	DisplayFrame() bool
}

// AnimationDriver starts or stops a native display refresh driver.
type AnimationDriver interface {
	SetAnimationActive(active bool)
}

// Host receives OS events for one window. All methods except ReportPanic are
// called on the UI thread.
type Host interface {
	Resize(width, height, density float32)
	Visible(visible bool)
	Activate(active bool)
	SystemThemeChanged(dark bool)
	Paint(canvas view.Canvas)

	MouseMove(x, y float32)
	MouseLeave()
	MouseDown(x, y float32, button view.MouseButton)
	MouseUp(x, y float32, button view.MouseButton)
	MouseWheel(x, y, deltaX, deltaY float32)
	// TextInput inserts one committed character.
	TextInput(r rune)
	// TextInputString inserts committed text, typically an IME result string.
	TextInputString(text string)
	// Composition reports the current IME composition string. An empty text
	// ends the composition.
	Composition(text string, cursor int)
	KeyDown(code view.KeyCode, r rune, shift, ctrl, alt bool)
	KeyUp(code view.KeyCode, r rune, shift, ctrl, alt bool)

	CloseRequested() bool
	NativeDestroyed()
	ReportPanic(recovered any)
}

// WindowMoveHost optionally receives outer window position changes in screen
// DIPs. Backends may implement move reporting independently of Resize.
type WindowMoveHost interface {
	Moved(x, y int)
}

// SystemThemeProvider is optionally implemented by a Backend that can report
// the current system dark-mode preference.
type SystemThemeProvider interface {
	SystemDarkMode() bool
}

// Backend owns the native message loop and creates windows.
type Backend interface {
	CreateWindow(host Host, opts Options) (Window, error)
	Run() error
	Quit()
	Close()
	IsUIThread() bool
}

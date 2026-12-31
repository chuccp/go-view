package window

import (
	"time"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/util"
	"github.com/chuccp/go-view/view"
)

// WindowState is the current native presentation state.
type WindowState = system.WindowState

// RendererInfo describes the active window renderer.
type RendererInfo = system.RendererInfo

// RenderTelemetry describes presentation-thread work for the latest frame.
type RenderTelemetry = system.RenderTelemetry

const (
	// WindowNormal is the ordinary restored window state.
	WindowNormal = system.WindowStateNormal
	// WindowMaximized is the maximized, non-fullscreen state.
	WindowMaximized = system.WindowStateMaximized
	// WindowMinimized is the minimized/iconified state.
	WindowMinimized = system.WindowStateMinimized
	// WindowFullscreen is the exclusive or borderless fullscreen state.
	WindowFullscreen = system.WindowStateFullscreen
)

// WindowController controls the native presentation of one Window without
// adding every window operation to Context. Lifecycle, navigation, content
// and dependency access remain on Context.
type WindowController struct {
	core             *windowCore
	notifier         *windowNotifier
	onWindowState    func(WindowState)
	stateObserverSet bool
	events           windowEventDispatcher
	lastEventState   WindowState
	eventStateKnown  bool
}

// RendererInfo reports the active presentation renderer when the backend
// exposes renderer capabilities.
func (w *WindowController) RendererInfo() RendererInfo {
	if w == nil || w.core == nil || w.core.native == nil {
		return RendererInfo{}
	}
	provider, ok := w.core.native.(system.RendererProvider)
	if !ok {
		return RendererInfo{}
	}
	return provider.RendererInfo()
}

// RenderTelemetry returns presentation-thread timing for the latest frame.
func (w *WindowController) RenderTelemetry() RenderTelemetry {
	if w == nil || w.core == nil || w.core.native == nil {
		return RenderTelemetry{}
	}
	provider, ok := w.core.native.(system.RenderTelemetryProvider)
	if !ok {
		return RenderTelemetry{}
	}
	return provider.LastRenderTelemetry()
}

// FrameTelemetry returns the latest retained UI frame metrics.
func (w *WindowController) FrameTelemetry() view.FrameTelemetry {
	if w == nil || w.core == nil || w.core.host == nil {
		return view.FrameTelemetry{}
	}
	return w.core.host.LastFrameTelemetry()
}

// Messages returns the Window's dedicated non-blocking message loop.
func (w *WindowController) Messages() *MessageLoop {
	if w == nil || w.core == nil {
		return nil
	}
	return w.core.messages
}

// RequestLayout asks for a full layout pass.
func (w *WindowController) RequestLayout() *WindowController {
	if w != nil && w.core != nil && w.core.host != nil {
		w.core.host.RequestLayout()
	}
	return w
}

// Invalidate asks for a repaint.
func (w *WindowController) Invalidate() *WindowController {
	if w != nil && w.core != nil && w.core.host != nil {
		w.core.host.Invalidate()
	}
	return w
}

// AnimateWindow plays the Theme's window enter/exit animation on the content
// View tree. Window bounds and focus remain owned by the native window.
func (w *WindowController) AnimateWindow(enter bool, onEnd func()) bool {
	if w == nil || w.core == nil || w.core.host == nil {
		return false
	}
	return w.core.host.AnimateWindow(enter, onEnd)
}

// SetFrameDeadline sets the target duration used for FrameTelemetry.Jank.
func (w *WindowController) SetFrameDeadline(deadline time.Duration) *WindowController {
	if w != nil && w.core != nil && w.core.host != nil {
		w.core.host.SetFrameDeadline(deadline)
	}
	return w
}

// SceneCacheStats returns retained immutable scene fragment statistics.
func (w *WindowController) SceneCacheStats() view.SceneCacheStats {
	if w == nil || w.core == nil || w.core.host == nil {
		return view.SceneCacheStats{}
	}
	return w.core.host.SceneCacheStats()
}

// SetSceneCacheBudget limits retained immutable scene fragments.
func (w *WindowController) SetSceneCacheBudget(bytes int) *WindowController {
	if w != nil && w.core != nil && w.core.host != nil {
		w.core.host.SetSceneCacheBudget(bytes)
	}
	return w
}

// ClearSceneCaches drops reusable scene fragments without deleting the latest
// published FrameScene.
func (w *WindowController) ClearSceneCaches() *WindowController {
	if w != nil && w.core != nil && w.core.host != nil {
		w.core.host.ClearSceneCaches()
	}
	return w
}

// TextMeasureCacheStats reports retained text measurement activity.
func (w *WindowController) TextMeasureCacheStats() view.TextMeasureCacheStats {
	if w == nil || w.core == nil || w.core.host == nil {
		return view.TextMeasureCacheStats{}
	}
	return w.core.host.TextMeasureCacheStats()
}

// SetTextMeasureCacheSize changes the text measurement entry limit.
func (w *WindowController) SetTextMeasureCacheSize(maxEntries int) *WindowController {
	if w != nil && w.core != nil && w.core.host != nil {
		w.core.host.SetTextMeasureCacheSize(maxEntries)
	}
	return w
}

// SetTitle changes the native window title.
func (w *WindowController) SetTitle(title string) *WindowController {
	if w != nil && w.core != nil {
		w.core.setTitle(title)
	}
	return w
}

// Title returns the last title set on the window.
func (w *WindowController) Title() string {
	if w == nil || w.core == nil {
		return ""
	}
	return w.core.title
}

// SetTheme replaces this Window's theme, re-themes built-in widgets and
// reports an OnConfigurationChanged change. A nil theme restores LightTheme.
// Calling it opts this Window out of following the system dark mode.
func (w *WindowController) SetTheme(theme *view.Theme) *WindowController {
	if w != nil && w.core != nil {
		w.core.setTheme(theme, false)
	}
	return w
}

// Theme returns the current Window theme.
func (w *WindowController) Theme() *view.Theme {
	if w == nil || w.core == nil {
		return view.LightTheme()
	}
	return w.core.themeOrDefault()
}

// SetThemeMode switches between following the system appearance and a fixed
// light or dark theme. The light/dark pair comes from UI.Themes, or the
// built-in themes when none was supplied.
func (w *WindowController) SetThemeMode(mode ThemeMode) *WindowController {
	if w != nil && w.core != nil {
		w.core.setThemeMode(mode)
	}
	return w
}

// SetLocale canonicalizes a well-formed BCP 47 tag, updates
// Configuration.Locale and reports a configuration change. Invalid tags leave
// the current locale unchanged. Re-loading resources is the application's
// responsibility.
func (w *WindowController) SetLocale(locale string) *WindowController {
	if w != nil && w.core != nil {
		w.core.setLocale(locale)
	}
	return w
}

// Locale returns the current Window locale.
func (w *WindowController) Locale() string {
	if w == nil || w.core == nil {
		return ""
	}
	return w.core.locale
}

// SetSize changes the client size in DIPs.
func (w *WindowController) SetSize(width, height int) *WindowController {
	if w != nil && w.core != nil {
		w.core.setSize(width, height)
	}
	return w
}

// Size returns the client size in DIPs.
func (w *WindowController) Size() (width, height int) {
	if w == nil || w.core == nil {
		return 0, 0
	}
	return int(w.core.width + 0.5), int(w.core.height + 0.5)
}

// Position returns the last known outer window position in screen DIPs.
func (w *WindowController) Position() (x, y int) {
	if w == nil || w.core == nil {
		return 0, 0
	}
	return w.core.x, w.core.y
}

// ClientOrigin returns the screen-DIP origin of the client area. Backends
// without a dedicated client-origin query fall back to the outer position.
func (w *WindowController) ClientOrigin() (x, y int) {
	if w == nil || w.core == nil {
		return 0, 0
	}
	if w.core.native != nil {
		if provider, ok := w.core.native.(system.WindowClientOriginProvider); ok {
			return provider.ClientOrigin()
		}
	}
	return w.Position()
}

// SetCornerRadius clips the native window to a rounded rectangle in DIPs.
func (w *WindowController) SetCornerRadius(radius int) *WindowController {
	if w == nil || w.core == nil || w.core.native == nil || radius < 0 {
		return w
	}
	if provider, ok := w.core.native.(system.WindowCornerRadiusProvider); ok {
		provider.SetCornerRadius(radius)
	}
	return w
}

// SetBorderVisible controls the platform-drawn Window frame.
func (w *WindowController) SetBorderVisible(visible bool) *WindowController {
	if w == nil || w.core == nil || w.core.native == nil {
		return w
	}
	if provider, ok := w.core.native.(system.WindowBorderProvider); ok {
		provider.SetBorderVisible(visible)
	}
	return w
}

// SetPosition moves the window to x,y in screen DIPs.
func (w *WindowController) SetPosition(x, y int) *WindowController {
	if w != nil && w.core != nil {
		w.core.setPosition(x, y)
	}
	return w
}

// Show makes the window visible and gives it focus.
func (w *WindowController) Show() *WindowController {
	if w != nil && w.core != nil {
		w.core.requestPresentation(presentationShow)
	}
	return w
}

// Hide pauses and stops the window, then removes it from the screen. The
// Window remains alive and can be shown again.
func (w *WindowController) Hide() *WindowController {
	if w != nil && w.core != nil {
		w.core.requestPresentation(presentationHide)
	}
	return w
}

// SetVisible shows or hides the window.
func (w *WindowController) SetVisible(visible bool) *WindowController {
	if visible {
		return w.Show()
	}
	return w.Hide()
}

// Focus brings a visible window to the foreground. A hidden window is shown.
func (w *WindowController) Focus() *WindowController {
	if w != nil && w.core != nil {
		w.core.requestPresentation(presentationFocus)
	}
	return w
}

// IsVisible reports whether the native window is currently mapped.
func (w *WindowController) IsVisible() bool {
	return w != nil && w.core != nil && w.core.visible
}

// IsActive reports whether the native window currently owns application
// activation.
func (w *WindowController) IsActive() bool {
	return w != nil && w.core != nil && w.core.active
}

// SupportsWindowControls reports whether the backend implements native
// maximize/fullscreen/opacity and related controls.
func (w *WindowController) SupportsWindowControls() bool {
	return w.backend() != nil
}

// State returns the current native presentation state. Unsupported backends
// report WindowNormal.
func (w *WindowController) State() WindowState {
	backend := w.backend()
	if backend == nil {
		return WindowNormal
	}
	return backend.WindowState()
}

// OnStateChanged installs a callback for native presentation state changes.
// The callback runs on the UI thread. Passing nil removes the callback.
func (w *WindowController) OnStateChanged(fn func(WindowState)) *WindowController {
	if w == nil {
		return nil
	}
	w.onWindowState = fn
	w.installStateObserver()
	return w
}

func (w *WindowController) installStateObserver() {
	if w == nil || w.core == nil || w.stateObserverSet || w.core.native == nil {
		return
	}
	observer, ok := w.core.native.(system.WindowStateObserverBackend)
	if !ok {
		return
	}
	w.lastEventState = w.State()
	w.eventStateKnown = true
	w.stateObserverSet = observer.SetWindowStateHandler(func(state WindowState) {
		if w == nil || w.core == nil || w.core.destroyed {
			return
		}
		w.observeState(state)
	})
}

func (w *WindowController) observeState(state WindowState) {
	if w == nil {
		return
	}
	oldState := w.lastEventState
	if !w.eventStateKnown {
		w.lastEventState = state
		w.eventStateKnown = true
		return
	}
	if oldState == state {
		return
	}
	w.lastEventState = state
	if fn := w.onWindowState; fn != nil {
		fn(state)
	}
	w.dispatchStateChanged(oldState, state)
}

// Maximize maximizes the window.
func (w *WindowController) Maximize() *WindowController {
	if backend := w.backend(); backend != nil {
		backend.Maximize()
		w.observeState(w.State())
	}
	return w
}

// Unmaximize restores a maximized window without minimizing it.
func (w *WindowController) Unmaximize() *WindowController {
	if backend := w.backend(); backend != nil {
		backend.Unmaximize()
		w.observeState(w.State())
	}
	return w
}

// ToggleMaximize maximizes a normal window or restores a maximized or
// fullscreen window.
func (w *WindowController) ToggleMaximize() *WindowController {
	if w == nil {
		return nil
	}
	switch w.State() {
	case WindowMaximized, WindowFullscreen:
		return w.Restore()
	default:
		return w.Maximize()
	}
}

// Minimize minimizes the window.
func (w *WindowController) Minimize() *WindowController {
	if backend := w.backend(); backend != nil {
		backend.Minimize()
		w.observeState(w.State())
	}
	return w
}

// Restore returns a minimized or maximized window to its normal state.
func (w *WindowController) Restore() *WindowController {
	if backend := w.backend(); backend != nil {
		backend.Restore()
		w.observeState(w.State())
	}
	return w
}

// SetFullscreen enters or leaves fullscreen.
func (w *WindowController) SetFullscreen(enabled bool) *WindowController {
	if backend := w.backend(); backend != nil {
		backend.SetFullscreen(enabled)
		w.observeState(w.State())
	}
	return w
}

// SetMinimumSize sets the native minimum client size in DIPs. Zero disables
// the corresponding minimum.
func (w *WindowController) SetMinimumSize(width, height int) *WindowController {
	if backend := w.backend(); backend != nil {
		backend.SetMinimumSize(max(width, 0), max(height, 0))
	}
	return w
}

// SetMaximumSize sets the native maximum client size in DIPs. Zero disables
// the corresponding maximum.
func (w *WindowController) SetMaximumSize(width, height int) *WindowController {
	if backend := w.backend(); backend != nil {
		backend.SetMaximumSize(max(width, 0), max(height, 0))
	}
	return w
}

// SetAlwaysOnTop controls whether the window stays above normal windows.
func (w *WindowController) SetAlwaysOnTop(enabled bool) *WindowController {
	if backend := w.backend(); backend != nil {
		backend.SetAlwaysOnTop(enabled)
	}
	return w
}

// SetOpacity sets window opacity in the inclusive range 0..1.
func (w *WindowController) SetOpacity(opacity float32) *WindowController {
	if backend := w.backend(); backend != nil {
		backend.SetOpacity(util.Clamp01(opacity))
	}
	return w
}

// SetIgnoreMouseEvents makes pointer input pass through the window.
func (w *WindowController) SetIgnoreMouseEvents(enabled bool) *WindowController {
	if backend := w.backend(); backend != nil {
		backend.SetIgnoreMouseEvents(enabled)
	}
	return w
}

// RequestAttention asks the OS to draw attention to the window.
func (w *WindowController) RequestAttention() *WindowController {
	if backend := w.backend(); backend != nil {
		backend.RequestAttention()
	}
	return w
}

// SetIcon replaces the window and taskbar icon from an RGBA bitmap. Backends
// without icon support ignore it.
func (w *WindowController) SetIcon(icon *view.Image) *WindowController {
	if w == nil || w.core == nil || w.core.native == nil {
		return w
	}
	if setter, ok := w.core.native.(system.WindowIconSetter); ok {
		_ = setter.SetIcon(icon)
	}
	return w
}

// TitleBarInsets reports the area occupied by native window controls over a
// hidden title bar, in DIPs. It is zero for a native title bar and for
// frameless windows that draw their own controls.
func (w *WindowController) TitleBarInsets() view.Insets {
	if w == nil || w.core == nil || w.core.native == nil {
		return view.Insets{}
	}
	if provider, ok := w.core.native.(system.WindowTitleBarInsets); ok {
		return provider.TitleBarInsets()
	}
	return view.Insets{}
}

// SetCursor changes the native mouse cursor for the window.
func (w *WindowController) SetCursor(shape view.CursorShape) *WindowController {
	if w == nil || w.core == nil {
		return w
	}
	w.core.setCursor(shape)
	return w
}

// BeginDrag starts a native window move. Custom title bars call it from a
// press handler or use View.SetWindowDrag.
func (w *WindowController) BeginDrag() *WindowController {
	if w == nil || w.core == nil || w.core.native == nil {
		return w
	}
	if dragger, ok := w.core.native.(system.WindowDragger); ok {
		dragger.BeginDrag()
	}
	return w
}

// Close closes the window through the normal lifecycle path.
func (w *WindowController) Close() *WindowController {
	if w != nil && w.core != nil {
		w.core.requestPresentation(presentationClose)
	}
	return w
}

func (w *WindowController) backend() system.WindowControllerBackend {
	if w == nil || w.core == nil || w.core.native == nil {
		return nil
	}
	backend, _ := w.core.native.(system.WindowControllerBackend)
	return backend
}

package window

import (
	"testing"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func (w *fakeNativeWindow) WindowState() system.WindowState { return w.windowState }
func (w *fakeNativeWindow) Maximize() {
	w.windowState = system.WindowStateMaximized
	w.notifyWindowState()
}
func (w *fakeNativeWindow) Unmaximize() {
	w.windowState = system.WindowStateNormal
	w.notifyWindowState()
}
func (w *fakeNativeWindow) Minimize() {
	w.windowState = system.WindowStateMinimized
	w.notifyWindowState()
}
func (w *fakeNativeWindow) Restore() {
	w.windowState = system.WindowStateNormal
	w.notifyWindowState()
}
func (w *fakeNativeWindow) SetFullscreen(enabled bool) {
	if enabled {
		w.windowState = system.WindowStateFullscreen
	} else {
		w.windowState = system.WindowStateNormal
	}
	w.notifyWindowState()
}
func (w *fakeNativeWindow) SetMinimumSize(width, height int) {
	w.minWidth, w.minHeight = width, height
}
func (w *fakeNativeWindow) SetMaximumSize(width, height int) {
	w.maxWidth, w.maxHeight = width, height
}
func (w *fakeNativeWindow) SetAlwaysOnTop(enabled bool) { w.alwaysOnTop = enabled }
func (w *fakeNativeWindow) SetOpacity(opacity float32)  { w.opacity = opacity }
func (w *fakeNativeWindow) SetIgnoreMouseEvents(enabled bool) {
	w.ignoreMouse = enabled
}
func (w *fakeNativeWindow) RequestAttention() { w.attentionRequests++ }

func (w *fakeNativeWindow) SetWindowStateHandler(handler func(system.WindowState)) bool {
	w.stateHandler = handler
	return true
}

func (w *fakeNativeWindow) notifyWindowState() {
	if w.stateHandler != nil {
		w.stateHandler(w.windowState)
	}
}

func TestContextGetWindowControlsNativeWindow(t *testing.T) {
	var logEvents []string
	core, _, backend := newRootCore(t, newTestWindow("main", &logEvents))
	controller := core.ctx.GetWindow()
	native := backend.windows[0]

	if controller == nil {
		t.Fatal("GetWindow returned nil")
	}
	if controller != core.ctx.GetWindow() {
		t.Fatal("GetWindow did not return a stable controller")
	}
	if !controller.IsVisible() || !native.shown {
		t.Fatal("initial window should be visible")
	}

	controller.SetTitle("Editor").SetSize(720, 480).SetPosition(32, 48)
	if controller.Title() != "Editor" || native.title != "Editor" {
		t.Fatalf("title = %q native = %q", controller.Title(), native.title)
	}
	if width, height := controller.Size(); width != 720 || height != 480 {
		t.Fatalf("size = %dx%d", width, height)
	}
	if native.width != 720 || native.height != 480 {
		t.Fatalf("native size = %vx%v", native.width, native.height)
	}
	if native.x != 32 || native.y != 48 {
		t.Fatalf("native position = %d,%d", native.x, native.y)
	}

	if !controller.SupportsWindowControls() {
		t.Fatal("fake backend window controls were not detected")
	}
	var states []WindowState
	controller.OnStateChanged(func(state WindowState) { states = append(states, state) })
	controller.Maximize()
	if controller.State() != WindowMaximized || native.windowState != system.WindowStateMaximized {
		t.Fatalf("maximize state = %v native=%v", controller.State(), native.windowState)
	}
	if len(states) == 0 || states[len(states)-1] != WindowMaximized {
		t.Fatalf("state callbacks = %v", states)
	}
	controller.Unmaximize()
	if controller.State() != WindowNormal {
		t.Fatalf("unmaximize state = %v", controller.State())
	}
	controller.ToggleMaximize()
	if controller.State() != WindowMaximized {
		t.Fatalf("toggle maximize state = %v", controller.State())
	}
	controller.ToggleMaximize()
	if controller.State() != WindowNormal {
		t.Fatalf("toggle restore state = %v", controller.State())
	}
	controller.Minimize()
	if controller.State() != WindowMinimized {
		t.Fatalf("minimize state = %v", controller.State())
	}
	controller.Restore()
	if controller.State() != WindowNormal {
		t.Fatalf("restore state = %v", controller.State())
	}
	controller.SetFullscreen(true)
	if controller.State() != WindowFullscreen {
		t.Fatalf("fullscreen state = %v", controller.State())
	}
	controller.SetFullscreen(false)
	controller.SetMinimumSize(-10, 240).SetMaximumSize(1600, 1200)
	if native.minWidth != 0 || native.minHeight != 240 ||
		native.maxWidth != 1600 || native.maxHeight != 1200 {
		t.Fatalf("size limits = %+v", native)
	}
	controller.SetAlwaysOnTop(true).SetOpacity(2).SetIgnoreMouseEvents(true).RequestAttention()
	if !native.alwaysOnTop || native.opacity != 1 || !native.ignoreMouse ||
		native.attentionRequests != 1 {
		t.Fatalf("window controls = %+v", native)
	}

	controller.Hide()
	if controller.IsVisible() || native.shown {
		t.Fatal("Hide did not hide the native window")
	}
	if got := events(logEvents, "main:"); !containsEvent(got, "deactivate") || !containsEvent(got, "hide") {
		t.Fatalf("hide lifecycle = %v", got)
	}

	controller.Show()
	if !controller.IsVisible() || !native.shown {
		t.Fatal("Show did not remap the native window")
	}
	if got := events(logEvents, "main:"); !containsEvent(got, "show") || !containsEvent(got, "activate") {
		t.Fatalf("show lifecycle = %v", got)
	}
}

func TestWindowControllerNilSafety(t *testing.T) {
	var ctx *Context
	ctx.GetWindow().SetTitle("ignored").SetSize(1, 1).Hide().Show().Focus()

	var controller *WindowController
	if controller.Title() != "" || controller.IsVisible() || controller.IsActive() {
		t.Fatal("nil controller returned state")
	}
	if width, height := controller.Size(); width != 0 || height != 0 {
		t.Fatalf("nil controller size = %dx%d", width, height)
	}
}

func TestContextExposesWindowCapabilitiesThroughHost(t *testing.T) {
	core, _, backend := newRootCore(t, newTestWindow("main", nil))
	ctx := core.ctx
	if _, ok := any(ctx).(view.WindowHost); ok {
		t.Fatal("Context directly implements the window capability host")
	}
	if _, ok := any(ctx).(view.CursorHost); ok {
		t.Fatal("Context directly implements CursorHost")
	}

	provider, ok := any(ctx).(view.WindowHostProvider)
	if !ok {
		t.Fatal("Context does not provide WindowHost")
	}
	host := provider.WindowHost()
	if host == nil {
		t.Fatal("WindowHost is nil")
	}
	controller := ctx.GetWindow()
	host.BeginDrag()
	host.MinimizeWindow()
	if controller.State() != WindowMinimized {
		t.Fatalf("minimize state = %v", controller.State())
	}
	host.ToggleWindowMaximize()
	if controller.State() != WindowMaximized ||
		host.WindowButtonState() != view.WindowButtonMaximized {
		t.Fatalf("toggle state = %v button=%v",
			controller.State(), host.WindowButtonState())
	}
	host.ToggleWindowMaximize()
	if controller.State() != WindowNormal {
		t.Fatalf("restore state = %v", controller.State())
	}
	if backend.windows[0].dragCount != 1 {
		t.Fatalf("drag count = %d", backend.windows[0].dragCount)
	}
}

func TestWindowControllerCanonicalizesLocale(t *testing.T) {
	core, _, _ := newRootCore(t, newTestWindow("main", nil))
	controller := core.ctx.GetWindow()
	controller.SetLocale("zh-tw")
	if got := controller.Locale(); got != "zh-TW" {
		t.Fatalf("canonical locale = %q, want zh-TW", got)
	}
	controller.SetLocale("en_US")
	if got := controller.Locale(); got != "zh-TW" {
		t.Fatalf("invalid locale changed configuration to %q", got)
	}
}

func TestRunRejectsInvalidLocale(t *testing.T) {
	err := Run(RunConfig{
		Platform:      &fakeBackend{},
		WindowFactory: func() Window { return newTestWindow("main", nil) },
		Locale:        "en_US",
		Width:         320,
		Height:        240,
	})
	if err == nil {
		t.Fatal("Run accepted invalid locale")
	}
}

type deferredWindowHide struct {
	ctx  *Context
	hide bool
}

func (w *deferredWindowHide) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
}

func (w *deferredWindowHide) OnActivate() {
	if w.hide {
		return
	}
	w.hide = true
	w.ctx.GetWindow().Hide()
}

func TestWindowControllerDefersPresentationDuringLifecycleTransition(t *testing.T) {
	window := &deferredWindowHide{}
	core, _, _ := newRootCore(t, window)
	controller := core.ctx.GetWindow()
	if !controller.IsVisible() {
		t.Fatal("Hide ran synchronously inside OnActivate")
	}
	core.flushUIState()
	if controller.IsVisible() {
		t.Fatal("deferred Hide did not run after the lifecycle transition")
	}
}

//go:build darwin

package goview

import (
	"os"
	"structs"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

type macSmokeWindow struct {
	ctx       *Context
	scheduled bool
	destroyed bool
	renderer  RendererInfo
	label     *view.TextView
	cardText  *view.TextView
	badgeText *view.TextView
}

type macCullProbe struct{}

func (*macCullProbe) MeasureContent(*view.View, view.Canvas, view.MeasureSpec, view.MeasureSpec) view.Size {
	return view.Size{Width: 20, Height: 8}
}

func (*macCullProbe) DrawContent(_ *view.View, canvas view.Canvas, bounds view.Rect) {
	paint := view.Paint{Color: view.Hex("#15171A")}
	canvas.DrawRect(bounds, paint)
	canvas.DrawRect(bounds, paint)
}

func scheduleMacFrame(ctx *Context, delay time.Duration, fn func()) bool {
	if ctx == nil || fn == nil || ctx.BaseView() == nil {
		return false
	}
	view.AnimateFrames(ctx.BaseView(), delay, func(float32) {}, fn)
	return true
}

type macSceneSmokeProbe struct {
	ctx      *Context
	view     *view.View
	frames   int
	finished bool
	renderer RendererInfo
	image    *view.Image
}

func (*macSceneSmokeProbe) MeasureContent(*view.View, view.Canvas, view.MeasureSpec, view.MeasureSpec) view.Size {
	return view.Size{Width: 160, Height: 40}
}

func (p *macSceneSmokeProbe) DrawContent(_ *view.View, canvas view.Canvas, bounds view.Rect) {
	canvas.DrawRect(bounds, view.Paint{Color: view.Hex("#123456")})
	canvas.DrawText("async scene frame", 8, 24, view.Paint{
		Color:    view.RGB(255, 255, 255),
		TextSize: 14,
	})
	canvas.DrawImage(p.image, view.Rect{Left: 130, Top: 8, Right: 150, Bottom: 28}, view.Paint{})
}

func (p *macSceneSmokeProbe) AdvanceFrame(v *view.View, _ view.FrameTime) bool {
	p.frames++
	v.Invalidate()
	if p.frames < 20 {
		return true
	}
	p.renderer = p.ctx.GetWindow().RendererInfo()
	p.finished = true
	p.ctx.Finish()
	return false
}

type macSceneSmokeWindow struct {
	probe *macSceneSmokeProbe
}

func (w *macSceneSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.probe = &macSceneSmokeProbe{ctx: ctx}
	w.probe.image = &view.Image{
		Width:  2,
		Height: 2,
		Pix: []byte{
			255, 0, 0, 255, 0, 255, 0, 255,
			0, 0, 255, 255, 255, 255, 255, 255,
		},
	}
	w.probe.view = view.NewCustomView(ctx, w.probe)
	root := view.NewFrameLayout(ctx)
	root.AddView(w.probe.view, view.LayoutParams{Width: 160, Height: 40})
	ctx.SetContentView(root)
}

func (w *macSceneSmokeWindow) OnActivate() {
	w.probe.view.StartAnimation()
}

// TestMacOSSceneSmoke verifies asynchronous FrameScene rendering, repeated
// invalidations and teardown on the AppKit-main display frame.
func TestMacOSSceneSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_SCENE_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_SCENE_SMOKE=1 to exercise async Metal scenes")
	}
	w := &macSceneSmokeWindow{}
	err := New(
		WithTitle("goview macOS scene smoke"),
		WithSize(320, 200),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if w.probe == nil || !w.probe.finished || w.probe.frames < 20 {
		t.Fatalf("scene probe finished=%v frames=%d", w.probe != nil && w.probe.finished, w.probe.frames)
	}
	if w.probe.renderer.Backend != "AppKit Metal" {
		t.Fatalf("renderer = %q, want AppKit Metal", w.probe.renderer.Backend)
	}
}

func (w *macSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.Announce("go-view macOS smoke ready", view.AccessibilityAnnouncementPolite)
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	w.label = view.NewTextView(ctx, "go-view macOS smoke")
	root.AddView(w.label)
	root.AddView(view.NewButton(ctx, "OK"))
	image := view.NewImageView(ctx, &view.Image{
		Width:  2,
		Height: 2,
		Pix:    []byte{255, 80, 40, 255, 255, 80, 40, 255, 255, 80, 40, 255, 255, 80, 40, 255},
	})
	image.SetSize(18, 18)
	root.AddView(image)
	card := view.NewFrameLayout(ctx)
	card.SetSize(180, 32)
	card.SetBackgroundColor(view.Hex("#374151"))
	w.cardText = view.NewTextView(ctx, "cached layer")
	card.AddView(w.cardText)
	root.AddView(card)
	badge := view.NewFrameLayout(ctx)
	badge.SetSize(180, 32)
	badge.SetBackgroundColor(view.Hex("#1D4ED8"))
	w.badgeText = view.NewTextView(ctx, "second cached layer")
	badge.AddView(w.badgeText)
	root.AddView(badge)
	root.AddView(view.NewCustomView(ctx, &macCullProbe{}))
	ctx.SetContentView(root)
}

func (w *macSmokeWindow) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	delay := 350 * time.Millisecond
	if value := os.Getenv("GOUI_MACOS_SMOKE_HOLD"); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			delay = parsed
		}
	}
	duration := max(delay, 300*time.Millisecond)
	steps := []struct {
		at time.Duration
		fn func()
	}{
		{50 * time.Millisecond, func() { w.label.SetText("go-view macOS Metal 1") }},
		{100 * time.Millisecond, func() { w.label.SetText("go-view macOS Metal 2") }},
		{150 * time.Millisecond, func() { w.label.SetText("go-view macOS Metal") }},
		{175 * time.Millisecond, func() { w.cardText.SetText("cached layer refreshed") }},
		{210 * time.Millisecond, func() {
			w.label.Invalidate()
			w.cardText.Invalidate()
			w.badgeText.Invalidate()
			requestNativeRedraw()
		}},
		{225 * time.Millisecond, func() { w.ctx.GetWindow().Invalidate() }},
		{260 * time.Millisecond, requestNativeRedraw},
		{290 * time.Millisecond, requestNativeRedraw},
	}
	next := 0
	view.AnimateFrames(w.ctx.BaseView(), duration, func(progress float32) {
		elapsed := time.Duration(float64(duration) * float64(progress))
		for next < len(steps) && elapsed >= steps[next].at {
			steps[next].fn()
			next++
		}
	}, func() {
		for next < len(steps) {
			steps[next].fn()
			next++
		}
		w.renderer = w.ctx.GetWindow().RendererInfo()
		w.ctx.Finish()
	})
}

func requestNativeRedraw() {
	app := objc.ID(objc.GetClass("NSApplication")).
		Send(objc.RegisterName("sharedApplication"))
	if app == 0 {
		return
	}
	window := app.Send(objc.RegisterName("keyWindow"))
	if window == 0 {
		return
	}
	view := window.Send(objc.RegisterName("contentView"))
	if view != 0 {
		view.Send(objc.RegisterName("display"))
	}
}

func (w *macSmokeWindow) OnDestroy() {
	w.destroyed = true
}

// TestMacOSSmoke opens a real AppKit window, paints it and closes through the
// normal root-window teardown path. It is opt-in because CI may have no GUI
// session and requires the test process to run on the macOS main thread.
func TestMacOSSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_SMOKE=1 to open a real AppKit window")
	}
	w := &macSmokeWindow{}
	err := New(
		WithTitle("go-view macOS smoke"),
		WithSize(360, 220),
		WithMenu(NewMenu(MenuItem{
			Label: "Test",
			Children: []MenuItem{
				{Label: "Smoke Action", Shortcut: "Ctrl+Shift+M"},
			},
		})),
		WithTray(&Tray{
			Title:   "go-view",
			Tooltip: "go-view smoke tray",
			Items: []MenuItem{
				{Label: "Smoke", Action: func(*Context) {}},
			},
		}),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.destroyed {
		t.Fatal("window was not destroyed")
	}
	if w.renderer.Backend == "" {
		t.Fatal("window did not report its active renderer")
	}
	if os.Getenv("GOUI_RENDERER") == "gpu" && !w.renderer.Accelerated {
		t.Fatalf("GPU renderer was requested but active renderer is %q", w.renderer.Backend)
	}
	if os.Getenv("GOUI_RENDERER") == "cpu" && w.renderer.Accelerated {
		t.Fatalf("CPU renderer was requested but active renderer is %q", w.renderer.Backend)
	}
}

type macTransparentSmokeWindow struct {
	ctx            *Context
	checked        bool
	opaque         bool
	background     float64
	canKey         bool
	visible        bool
	centerIgnored  bool
	cornerIgnored  bool
	clearedIgnored bool
	renderer       RendererInfo
	scheduled      bool
}

type macSmokePoint struct {
	_    structs.HostLayout
	X, Y float64
}

type macSmokeSize struct {
	_             structs.HostLayout
	Width, Height float64
}

type macSmokeRect struct {
	_      structs.HostLayout
	Origin macSmokePoint
	Size   macSmokeSize
}

func (w *macTransparentSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewFrameLayout(ctx)
	dot := view.NewView(ctx)
	dot.SetBackgroundColor(view.RGB(255, 80, 40))
	root.AddView(dot, view.LayoutParams{
		Width:   80,
		Height:  80,
		Gravity: view.GravityCenter,
	})
	ctx.SetContentView(root)
}

func (w *macTransparentSmokeWindow) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	stage := 0
	const duration = 600 * time.Millisecond
	var window objc.ID
	var frame macSmokeRect
	var original macSmokePoint
	view.AnimateFrames(w.ctx.BaseView(), duration, func(progress float32) {
		elapsed := time.Duration(float64(duration) * float64(progress))
		if stage == 0 && elapsed >= 150*time.Millisecond {
			app := objc.ID(objc.GetClass("NSApplication")).
				Send(objc.RegisterName("sharedApplication"))
			window = app.Send(objc.RegisterName("keyWindow"))
			if window == 0 {
				w.ctx.Finish()
				stage = 4
				return
			}
			w.visible = window.Send(objc.RegisterName("isVisible")) != 0
			w.opaque = window.Send(objc.RegisterName("isOpaque")) != 0
			w.canKey = window.Send(objc.RegisterName("canBecomeKeyWindow")) != 0
			background := window.Send(objc.RegisterName("backgroundColor"))
			if background != 0 {
				w.background = objc.Send[float64](
					background,
					objc.RegisterName("alphaComponent"),
				)
			}
			frame = objc.Send[macSmokeRect](window, objc.RegisterName("frame"))
			original = frame.Origin
			point := objc.Send[macSmokePoint](
				objc.ID(objc.GetClass("NSEvent")),
				objc.RegisterName("mouseLocation"),
			)
			window.Send(
				objc.RegisterName("setFrameOrigin:"),
				macSmokePoint{
					X: point.X - frame.Size.Width/2,
					Y: point.Y - frame.Size.Height/2,
				},
			)
			stage = 1
		} else if stage == 1 && elapsed >= 300*time.Millisecond {
			w.centerIgnored = window.Send(objc.RegisterName("ignoresMouseEvents")) != 0
			point := objc.Send[macSmokePoint](
				objc.ID(objc.GetClass("NSEvent")),
				objc.RegisterName("mouseLocation"),
			)
			window.Send(
				objc.RegisterName("setFrameOrigin:"),
				macSmokePoint{X: point.X - 5, Y: point.Y - 5},
			)
			stage = 2
		} else if stage == 2 && elapsed >= 440*time.Millisecond {
			w.cornerIgnored = window.Send(objc.RegisterName("ignoresMouseEvents")) != 0
			w.ctx.SetContentView(view.NewFrameLayout(w.ctx))
			point := objc.Send[macSmokePoint](
				objc.ID(objc.GetClass("NSEvent")),
				objc.RegisterName("mouseLocation"),
			)
			window.Send(
				objc.RegisterName("setFrameOrigin:"),
				macSmokePoint{
					X: point.X - frame.Size.Width/2,
					Y: point.Y - frame.Size.Height/2,
				},
			)
			stage = 3
			scheduleMacFrame(w.ctx, 150*time.Millisecond, func() {
				w.clearedIgnored = window.Send(objc.RegisterName("ignoresMouseEvents")) != 0
				window.Send(objc.RegisterName("setFrameOrigin:"), original)
				w.renderer = w.ctx.GetWindow().RendererInfo()
				w.checked = true
				w.ctx.Finish()
			})
		}
	})
}

// TestMacOSTransparentSmoke verifies the AppKit window configuration used by
// per-pixel transparent rendering. It is opt-in for the same reason as the
// other real-window smoke tests.
func TestMacOSTransparentSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_TRANSPARENT_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_TRANSPARENT_SMOKE=1 to open a transparent AppKit window")
	}
	w := &macTransparentSmokeWindow{}
	err := New(
		WithTitle("go-view macOS transparent smoke"),
		WithSize(240, 180),
		WithResizable(false),
		WithTitleBar(TitleBarFrameless),
		WithTransparent(true),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.checked || !w.visible {
		t.Fatalf("transparent window checked=%v visible=%v", w.checked, w.visible)
	}
	if w.opaque {
		t.Fatal("transparent NSWindow remained opaque")
	}
	if !w.canKey {
		t.Fatal("frameless transparent NSWindow cannot become key")
	}
	if w.background != 0 {
		t.Fatalf("transparent background alpha = %v, want 0", w.background)
	}
	if w.centerIgnored {
		t.Fatal("opaque center ignored mouse events")
	}
	if !w.cornerIgnored {
		t.Fatal("transparent corner did not pass mouse events through")
	}
	if !w.clearedIgnored {
		t.Fatal("cleared transparent content still intercepted mouse events")
	}
	if w.renderer.Backend == "" {
		t.Fatal("transparent window did not report its renderer")
	}
}

type macWebViewSmokeWindow struct {
	ctx      *Context
	web      *view.WebView
	attached bool
}

func (w *macWebViewSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewFrameLayout(ctx)
	w.web = view.NewWebView(ctx)
	w.web.SetAccessibilityRole(view.AccessibilityGroup)
	w.web.SetSize(280, 140)
	w.web.LoadHTML(`<!doctype html><html><body style="font:16px -apple-system;padding:12px">
go-view WKWebView smoke
</body></html>`)
	root.AddView(w.web)
	ctx.SetContentView(root)
}

func (w *macWebViewSmokeWindow) OnActivate() {
	scheduleMacFrame(w.ctx, 700*time.Millisecond, func() {
		w.attached = w.web.Attached()
		w.ctx.Finish()
	})
}

// TestMacOSWebViewSmoke creates a real WKWebView. It is opt-in because a
// WebKit helper process may be unavailable in restricted test runners.
func TestMacOSWebViewSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_WEBVIEW_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_WEBVIEW_SMOKE=1 to open a real WKWebView")
	}
	w := &macWebViewSmokeWindow{}
	err := New(
		WithTitle("go-view WKWebView smoke"),
		WithSize(340, 220),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.attached {
		t.Fatal("WKWebView did not attach")
	}
}

type macWindowControlsSmokeWindow struct {
	ctx            *Context
	controller     *WindowController
	seenMax        bool
	seenNormal     bool
	stateCallbacks []WindowState
}

func (w *macWindowControlsSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.controller = ctx.GetWindow()
	w.controller.OnStateChanged(func(state WindowState) {
		w.stateCallbacks = append(w.stateCallbacks, state)
	})
	ctx.SetContentView(view.NewTextView(ctx, "window controls"))
}

func (w *macWindowControlsSmokeWindow) OnActivate() {
	if w.seenMax || w.seenNormal || w.controller == nil {
		return
	}
	w.controller.SetMinimumSize(280, 180)
	w.controller.Maximize()
	stage := 0
	const duration = 650 * time.Millisecond
	view.AnimateFrames(w.ctx.BaseView(), duration, func(progress float32) {
		elapsed := time.Duration(float64(duration) * float64(progress))
		if stage == 0 && elapsed >= 250*time.Millisecond {
			w.seenMax = w.controller.State() == WindowMaximized
			w.controller.Unmaximize()
			stage = 1
		} else if stage == 1 && elapsed >= 500*time.Millisecond {
			w.seenNormal = w.controller.State() == WindowNormal
			w.controller.SetOpacity(0.92).RequestAttention()
			stage = 2
		}
	}, func() {
		w.controller.SetOpacity(1)
		w.ctx.Finish()
	})
}

// TestMacOSWindowControlsSmoke verifies native maximize/unmaximize and simple
// presentation controls against a real NSWindow.
func TestMacOSWindowControlsSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_WINDOW_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_WINDOW_SMOKE=1 to exercise a real AppKit window")
	}
	w := &macWindowControlsSmokeWindow{}
	err := New(
		WithTitle("go-view window controls smoke"),
		WithSize(420, 280),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.seenMax {
		t.Fatal("window did not reach maximized state")
	}
	if !w.seenNormal {
		t.Fatal("window did not return to normal state")
	}
	foundMax := false
	for _, state := range w.stateCallbacks {
		if state == WindowMaximized {
			foundMax = true
			break
		}
	}
	if !foundMax {
		t.Fatalf("native state callbacks did not include maximized: %v", w.stateCallbacks)
	}
}

type macModalSmokeRoot struct {
	ctx    *Context
	opened bool
	result bool
}

func (w *macModalSmokeRoot) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "modal parent"))
}

func (w *macModalSmokeRoot) OnActivate() {
	if w.opened {
		return
	}
	w.opened = true
	ctx := w.ctx
	ctx.StartWindowForResult(
		NewIntent(func() Window { return &macModalSmokeChild{parent: w} }),
		func(result *Result) {
			w.result = result.Code == ResultOK
			scheduleMacFrame(ctx, 100*time.Millisecond, ctx.Finish)
		},
		WithModal(true),
	)
}

type macModalSmokeChild struct {
	parent    *macModalSmokeRoot
	ctx       *Context
	scheduled bool
}

func (w *macModalSmokeChild) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "modal sheet"))
}

func (w *macModalSmokeChild) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	scheduleMacFrame(w.ctx, 350*time.Millisecond, func() {
		w.ctx.SetResult(ResultOK, NewIntent(nil))
		w.ctx.Finish()
	})
}

// TestMacOSModalSmoke verifies a real AppKit sheet and owner re-enable path.
func TestMacOSModalSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_MODAL_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_MODAL_SMOKE=1 to open a real modal sheet")
	}
	w := &macModalSmokeRoot{}
	err := New(
		WithTitle("go-view modal smoke"),
		WithSize(420, 280),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.opened || !w.result {
		t.Fatalf("modal opened=%v result=%v", w.opened, w.result)
	}
}

type macNotificationSmokeWindow struct {
	ctx    *Context
	shown  bool
	closed bool
}

func (w *macNotificationSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "notification smoke"))
}

func (w *macNotificationSmokeWindow) OnActivate() {
	if w.shown {
		return
	}
	w.shown = true
	notifications := w.ctx.MustGetAdapter[Notifications]()
	if !notifications.Supported() {
		scheduleMacFrame(w.ctx, 100*time.Millisecond, w.ctx.Finish)
		return
	}
	_ = notifications.Show(NotificationOptions{
		ID:     "go-view-smoke",
		Title:  "go-view",
		Body:   "notification smoke",
		Silent: true,
	})
	scheduleMacFrame(w.ctx, 200*time.Millisecond, func() {
		_ = notifications.Close("go-view-smoke")
		w.closed = true
		w.ctx.Finish()
	})
}

// TestMacOSNotificationSmoke verifies the native notification delegate and
// close path without requiring a notification click.
func TestMacOSNotificationSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_NOTIFICATION_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_NOTIFICATION_SMOKE=1 to deliver a native notification")
	}
	w := &macNotificationSmokeWindow{}
	err := New(
		WithTitle("go-view notification smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.shown || !w.closed {
		t.Fatalf("shown=%v closed=%v", w.shown, w.closed)
	}
}

type macPowerSmokeWindow struct {
	ctx         *Context
	started     bool
	keepAwakeOK bool
}

func (w *macPowerSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "power smoke"))
}

func (w *macPowerSmokeWindow) OnActivate() {
	if w.started {
		return
	}
	w.started = true
	power := w.ctx.MustGetAdapter[Power]()
	if !power.Supported() {
		scheduleMacFrame(w.ctx, 100*time.Millisecond, w.ctx.Finish)
		return
	}
	release, err := power.KeepAwake("go-view power smoke", true)
	if err == nil && release != nil {
		w.keepAwakeOK = true
		scheduleMacFrame(w.ctx, 150*time.Millisecond, func() {
			release()
			w.ctx.Finish()
		})
		return
	}
	scheduleMacFrame(w.ctx, 100*time.Millisecond, w.ctx.Finish)
}

// TestMacOSPowerSmoke verifies native IOPM assertion creation and release.
func TestMacOSPowerSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_POWER_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_POWER_SMOKE=1 to create a native power assertion")
	}
	w := &macPowerSmokeWindow{}
	err := New(
		WithTitle("go-view power smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.started || !w.keepAwakeOK {
		t.Fatalf("started=%v keepAwake=%v", w.started, w.keepAwakeOK)
	}
}

type macShortcutSmokeWindow struct {
	ctx        *Context
	started    bool
	registered bool
}

func (w *macShortcutSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "global shortcut smoke"))
}

func (w *macShortcutSmokeWindow) OnActivate() {
	if w.started {
		return
	}
	w.started = true
	shortcuts := w.ctx.MustGetAdapter[GlobalShortcuts]()
	handle, err := shortcuts.Register(GlobalShortcut{
		Key:   "F12",
		Ctrl:  true,
		Shift: true,
	}, func() {})
	if err == nil {
		w.registered = true
	}
	scheduleMacFrame(w.ctx, 150*time.Millisecond, func() {
		if handle != nil {
			_ = handle.Close()
		}
		w.ctx.Finish()
	})
}

// TestMacOSGlobalShortcutSmoke verifies Carbon EventHotKey registration and
// cleanup without synthesizing keyboard input.
func TestMacOSGlobalShortcutSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_SHORTCUT_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_SHORTCUT_SMOKE=1 to register a global shortcut")
	}
	w := &macShortcutSmokeWindow{}
	err := New(
		WithTitle("go-view shortcut smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.started || !w.registered {
		t.Fatalf("started=%v registered=%v", w.started, w.registered)
	}
}

type macNavigationRoot struct {
	ctx      *Context
	opened   bool
	result   bool
	finished bool
}

func (w *macNavigationRoot) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.AddView(view.NewTextView(ctx, "parent"))
	ctx.SetContentView(root)
}

func (w *macNavigationRoot) OnActivate() {
	if w.opened || w.finished {
		return
	}
	w.opened = true
	ctx := w.ctx
	scheduleMacFrame(ctx, 100*time.Millisecond, func() {
		intent := NewIntent(func() Window { return &macNavigationChild{} })
		ctx.StartWindowForResult(intent, func(result *Result) {
			item, ok := result.Data.GetString("item")
			w.result = result.Code == ResultOK && ok && item == "picked"
			scheduleMacFrame(ctx, 100*time.Millisecond, func() {
				w.finished = true
				ctx.Finish()
			})
		}, WithHideParent(true))
	})
}

type macNavigationChild struct {
	ctx       *Context
	scheduled bool
}

func (w *macNavigationChild) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.AddView(view.NewTextView(ctx, "child"))
	ctx.SetContentView(root)
}

func (w *macNavigationChild) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	scheduleMacFrame(w.ctx, 100*time.Millisecond, func() {
		data := NewIntent(nil)
		data.PutString("item", "picked")
		w.ctx.SetResult(ResultOK, data)
		w.ctx.Finish()
	})
}

// TestMacOSNavigationSmoke opens a real child NSWindow with HideParent, returns
// a Result and restores the parent window.
func TestMacOSNavigationSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_NAV_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_NAV_SMOKE=1 to open real AppKit windows")
	}
	root := &macNavigationRoot{}
	err := New(
		WithTitle("go-view macOS navigation smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return root }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !root.opened {
		t.Fatal("root never opened a child")
	}
	if !root.result {
		t.Fatal("child Result was not delivered correctly")
	}
	if !root.finished {
		t.Fatal("root did not finish")
	}
}

type macMultiRootFirst struct {
	ctx     *Context
	started bool
	second  *macMultiRootSecond
}

func (w *macMultiRootFirst) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "first root"))
}

func (w *macMultiRootFirst) OnActivate() {
	if w.started {
		return
	}
	w.started = true
	ctx := w.ctx
	stage := 0
	const duration = 400 * time.Millisecond
	view.AnimateFrames(ctx.BaseView(), duration, func(progress float32) {
		elapsed := time.Duration(float64(duration) * float64(progress))
		if stage == 0 && elapsed >= 100*time.Millisecond {
			stage = 1
			ctx.StartRootWindow(NewIntent(func() Window { return w.second }))
		}
	}, ctx.Finish)
}

type macMultiRootSecond struct {
	ctx     *Context
	started bool
	closed  bool
}

func (w *macMultiRootSecond) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "second root"))
}

func (w *macMultiRootSecond) OnActivate() {
	if w.started {
		return
	}
	w.started = true
	scheduleMacFrame(w.ctx, 100*time.Millisecond, w.ctx.Finish)
}

func (w *macMultiRootSecond) OnDestroy() {
	w.closed = true
}

// TestMacOSMultiRootSmoke verifies that closing one real NSWindow task leaves
// the application running until the remaining root task closes.
func TestMacOSMultiRootSmoke(t *testing.T) {
	if os.Getenv("GOUI_MACOS_MULTIROOT_SMOKE") == "" {
		t.Skip("set GOUI_MACOS_MULTIROOT_SMOKE=1 to open multiple AppKit root windows")
	}
	second := &macMultiRootSecond{}
	first := &macMultiRootFirst{second: second}
	err := New(
		WithTitle("go-view macOS multi-root smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return first }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !second.started || !second.closed {
		t.Fatalf("second started=%v closed=%v", second.started, second.closed)
	}
}

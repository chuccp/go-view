package goview

import (
	"context"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chuccp/go-view/async"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

type fakeBackend struct {
	opts         system.Options
	window       *fakeNativeWindow
	windows      []*fakeNativeWindow
	quit         bool
	closed       bool
	dark         bool
	menu         []system.MenuItem
	menuFn       func(int)
	tray         *system.Tray
	trayFn       func(int)
	announcement string
	onRun        func()
}

func (b *fakeBackend) CreateWindow(host system.Host, opts system.Options) (system.Window, error) {
	b.opts = opts
	b.window = &fakeNativeWindow{
		host:   host,
		width:  float32(opts.Width),
		height: float32(opts.Height),
	}
	b.windows = append(b.windows, b.window)
	return b.window, nil
}

func (b *fakeBackend) Run() error {
	if b.onRun != nil {
		b.onRun()
	}
	return nil
}
func (b *fakeBackend) Quit()                { b.quit = true }
func (b *fakeBackend) Close()               { b.closed = true }
func (b *fakeBackend) IsUIThread() bool     { return true }
func (b *fakeBackend) SystemDarkMode() bool { return b.dark }
func (b *fakeBackend) SetMenu(items []system.MenuItem, fn func(int)) {
	b.menu = items
	b.menuFn = fn
}
func (b *fakeBackend) SetTray(tray *system.Tray, fn func(int)) {
	b.tray = tray
	b.trayFn = fn
}
func (b *fakeBackend) Announce(text string, _ view.AccessibilityAnnouncementPriority) bool {
	b.announcement = text
	return true
}

func (b *fakeBackend) SupportsTransparentWindows() bool { return true }

type blockingBackend struct {
	fakeBackend
	started  chan struct{}
	quit     chan struct{}
	startOne sync.Once
	quitOne  sync.Once
}

func (b *blockingBackend) Run() error {
	b.startOne.Do(func() { close(b.started) })
	<-b.quit
	return nil
}

func (b *blockingBackend) Quit() {
	b.fakeBackend.Quit()
	b.quitOne.Do(func() { close(b.quit) })
}

type fakeNativeWindow struct {
	host      system.Host
	width     float32
	height    float32
	x, y      int
	title     string
	destroyed bool
	shown     bool
}

func (w *fakeNativeWindow) Show() {
	w.shown = true
	w.host.Visible(true)
	w.host.Activate(true)
}
func (w *fakeNativeWindow) Hide()                 { w.host.Visible(false) }
func (w *fakeNativeWindow) Focus()                { w.host.Activate(true) }
func (w *fakeNativeWindow) SetTitle(title string) { w.title = title }
func (w *fakeNativeWindow) SetSize(width, height int) {
	w.width, w.height = float32(width), float32(height)
}
func (w *fakeNativeWindow) SetPosition(x, y int) { w.x, w.y = x, y }
func (w *fakeNativeWindow) Invalidate()          {}
func (w *fakeNativeWindow) Wake()                {}
func (w *fakeNativeWindow) Destroy()             { w.destroyed = true }
func (w *fakeNativeWindow) Metrics() (float32, float32, float32) {
	return w.width, w.height, 1
}

type testApplication struct {
	ApplicationBase
	log []string
}

type registeredAdapter struct {
	ctx *Context
}

type adapterRegistrationWindow struct {
	ctx    *Context
	first  *registeredAdapter
	second *registeredAdapter
}

func (w *adapterRegistrationWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.first, _ = ctx.GetAdapter[*registeredAdapter]()
	w.second, _ = ctx.GetAdapter[*registeredAdapter]()
	ctx.SetContentView(view.NewTextView(ctx, "adapter"))
}

func (w *adapterRegistrationWindow) OnActivate() { w.ctx.Finish() }

func TestRegisterAdapter(t *testing.T) {
	w := &adapterRegistrationWindow{}
	factoryCalls := 0
	var panicValue any
	u, _ := newFakeUI(t,
		WithPanicHandler(func(value any) { panicValue = value }),
		WithAdapter(func(ctx *Context) *registeredAdapter {
			factoryCalls++
			return &registeredAdapter{ctx: ctx}
		}),
		WithRootWindow(func() Window { return w }),
	)
	err := u.Run()
	if err != nil {
		t.Fatal(err)
	}
	if w.first == nil || w.first != w.second || w.first.ctx != w.ctx {
		t.Fatalf("registered adapters = first:%p second:%p", w.first, w.second)
	}
	if factoryCalls != 1 {
		t.Fatalf("factory calls = %d, want 1", factoryCalls)
	}
	if panicValue != nil {
		t.Fatalf("adapter run panicked: %v", panicValue)
	}
}

func (a *testApplication) OnCreate()    { a.log = append(a.log, "app-create") }
func (a *testApplication) OnTerminate() { a.log = append(a.log, "app-terminate") }

type chainWindow struct {
	ctx   *Context
	log   []string
	title string
}

func (w *chainWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.log = append(w.log, "create")
	root := ctx.GetContentViewLayout("missing-layout", "main")
	if tv, ok := root.FindViewByName[view.TextView]("title"); ok {
		w.title = tv.GetText()
	}
}
func (w *chainWindow) OnShow()                     { w.log = append(w.log, "show") }
func (w *chainWindow) OnActivate()                 { w.log = append(w.log, "activate") }
func (w *chainWindow) OnDeactivate()               { w.log = append(w.log, "deactivate") }
func (w *chainWindow) OnHide()                     { w.log = append(w.log, "hide") }
func (w *chainWindow) OnDestroy()                  { w.log = append(w.log, "destroy") }
func (w *chainWindow) OnWindowFocusChanged(_ bool) { w.log = append(w.log, "focus") }

func newFakeUI(t *testing.T, options ...Option) (*UI, *fakeBackend) {
	t.Helper()
	backend := &fakeBackend{}
	u := New(options...)
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	return u, backend
}

func TestUIRunsWindowWithResources(t *testing.T) {
	fsys := fstest.MapFS{
		"values/strings.xml": &fstest.MapFile{Data: []byte(`<resources><string name="title">Hello</string></resources>`)},
		"layout/main.xml": &fstest.MapFile{Data: []byte(
			`<LinearLayout orientation="vertical"><TextView id="@+id/title" text="@string/title" /></LinearLayout>`,
		)},
	}
	w := &chainWindow{}
	app := &testApplication{}
	u, backend := newFakeUI(t,
		WithTitle("Counter"),
		WithSize(400, 300),
		WithResizable(false),
		WithResourceFS(fsys),
		WithApplication(func() Application { return app }),
		WithRootWindow(func() Window { return w }),
	)
	err := u.Run()
	if err != nil {
		t.Fatal(err)
	}
	if backend.opts.Title != "Counter" || backend.opts.Width != 400 || backend.opts.Height != 300 || backend.opts.Resizable {
		t.Fatalf("options = %+v", backend.opts)
	}
	if w.title != "Hello" {
		t.Fatalf("layout title = %q", w.title)
	}
	wantLog := []string{"create", "show", "activate", "focus", "focus", "deactivate", "hide", "destroy"}
	if !reflect.DeepEqual(w.log, wantLog) {
		t.Fatalf("window log = %v, want %v", w.log, wantLog)
	}
	if !reflect.DeepEqual(app.log, []string{"app-create", "app-terminate"}) {
		t.Fatalf("app log = %v", app.log)
	}
	if !backend.window.destroyed {
		t.Fatal("native window was not destroyed")
	}
	if !backend.quit {
		t.Fatal("backend quit was not requested")
	}
	if !backend.closed {
		t.Fatal("backend was not closed")
	}
}

func TestUIRunValidation(t *testing.T) {
	t.Run("missing window", func(t *testing.T) {
		u, backend := newFakeUI(t)
		if err := u.Run(); err == nil || !strings.Contains(err.Error(), "Window factory") {
			t.Fatalf("err = %v", err)
		}
		if !backend.closed {
			t.Fatal("backend not closed")
		}
	})
	t.Run("bad size", func(t *testing.T) {
		u, _ := newFakeUI(t,
			WithSize(0, 10),
			WithRootWindow(func() Window { return &chainWindow{} }),
		)
		if err := u.Run(); err == nil || !strings.Contains(err.Error(), "invalid window size") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("bad resources", func(t *testing.T) {
		u, _ := newFakeUI(t,
			WithResourceFS(fstest.MapFS{
				"values/strings.xml": &fstest.MapFile{Data: []byte(`<resources><nope name="x">x</nope></resources>`)},
			}),
			WithRootWindow(func() Window { return &chainWindow{} }),
		)
		if err := u.Run(); err == nil || !strings.Contains(err.Error(), "unknown values element") {
			t.Fatalf("err = %v", err)
		}
	})
}

type contextCaptureWindow struct {
	ctx     *Context
	created chan struct{}
}

func (w *contextCaptureWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	close(w.created)
	ctx.SetContentView(view.NewTextView(ctx, "context"))
}

type contextCaptureWorker struct {
	WorkerBase
	ctx     *ApplicationContext
	created chan struct{}
}

func (w *contextCaptureWorker) OnCreate(ctx *ApplicationContext) {
	w.ctx = ctx
	close(w.created)
}

func TestUIRunWithCtxCancelsLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	backend := &blockingBackend{
		started: make(chan struct{}),
		quit:    make(chan struct{}),
	}
	window := &contextCaptureWindow{created: make(chan struct{})}
	worker := &contextCaptureWorker{created: make(chan struct{})}
	ui := New(
		WithDependency(worker),
		WithLaunchWorker(func() *contextCaptureWorker { return worker }),
		WithRootWindow(func() Window { return window }),
	)
	ui.newPlatform = func() (system.Backend, error) { return backend, nil }

	runErr := make(chan error, 1)
	go func() {
		runErr <- ui.RunWithCtx(ctx)
	}()

	select {
	case <-backend.started:
	case <-time.After(time.Second):
		t.Fatal("message loop did not start")
	}
	select {
	case <-window.created:
	case <-time.After(time.Second):
		t.Fatal("Window did not receive a context")
	}
	select {
	case <-worker.created:
	case <-time.After(time.Second):
		t.Fatal("Worker did not receive a context")
	}

	cancel()
	select {
	case err := <-runErr:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("RunWithCtx error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("RunWithCtx did not stop after cancellation")
	}
	select {
	case <-window.ctx.Done():
	default:
		t.Fatal("Window context was not canceled")
	}
	select {
	case <-worker.ctx.Done():
	default:
		t.Fatal("Worker context was not canceled")
	}
	if !backend.closed {
		t.Fatal("backend was not closed")
	}
}

func TestUIRunWithCtxRejectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := New(
		WithRootWindow(func() Window { return &minimalWindow{} }),
	).RunWithCtx(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

type minimalWindow struct {
	created bool
}

func (w *minimalWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.created = true
	ctx.SetContentView(view.NewTextView(ctx, "minimal"))
}

func TestUIMinimalWindowWithoutBase(t *testing.T) {
	w := &minimalWindow{}
	backend := &fakeBackend{}
	u := New(WithRootWindow(func() Window { return w }))
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if !w.created {
		t.Fatal("OnCreate was not called")
	}
	if !backend.window.destroyed || !backend.quit {
		t.Fatal("minimal Window did not complete the run/quit path")
	}
}

type headlessWindow struct {
	ctx       *Context
	label     *view.TextView
	lifecycle []string
	scheduled bool
	state     *view.DisplayState[string]
}

func (w *headlessWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.lifecycle = append(w.lifecycle, "create")
	w.label = view.NewTextView(ctx, "headless")
	w.label.SetID(view.ID("label"))
	ctx.SetContentView(w.label)
}

func (w *headlessWindow) OnShow() { w.lifecycle = append(w.lifecycle, "show") }
func (w *headlessWindow) OnActivate() {
	w.lifecycle = append(w.lifecycle, "activate")
	if w.scheduled {
		return
	}
	w.scheduled = true
	w.state = view.NewDisplayState(w.label.View, func(text string) {
		w.lifecycle = append(w.lifecycle, text)
		w.label.SetText(text)
	})
	w.state.Store("nested")
}
func (w *headlessWindow) OnDestroy() { w.lifecycle = append(w.lifecycle, "destroy") }

func TestUIHeadlessRunsWithoutPlatformBackend(t *testing.T) {
	w := &headlessWindow{}
	u := New(
		WithHeadless(nil),
		WithSize(320, 200),
		WithRootWindow(func() Window { return w }),
	)
	u.newPlatform = func() (system.Backend, error) {
		return nil, errors.New("platform backend must not be used in headless mode")
	}
	err := u.Run()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(w.lifecycle, []string{
		"create", "show", "activate", "nested", "destroy",
	}) {
		t.Fatalf("lifecycle = %v", w.lifecycle)
	}
	if w.ctx == nil {
		t.Fatal("headless Window did not receive a Context")
	}
	if width, height := w.label.GetWidth(), w.label.GetHeight(); width <= 0 || height <= 0 {
		t.Fatalf("headless layout size = %v x %v", width, height)
	}
	if text := w.label.GetText(); text != "nested" {
		t.Fatalf("label text = %q, want nested", text)
	}
}

type headlessEventWindow struct {
	ctx        *Context
	label      *view.TextView
	mouseDowns int
	renderer   RendererInfo
}

func (w *headlessEventWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	w.label = view.NewTextView(ctx, "before")
	root.AddView(w.label)
	root.OnMouseDown(func(*view.Event) {
		w.mouseDowns++
		w.label.SetText("clicked")
	})
	ctx.SetContentView(root)
}

func (w *headlessEventWindow) OnActivate() {
	w.renderer = w.ctx.GetWindow().RendererInfo()
}

func TestUIHeadlessScriptInterleavesCaptures(t *testing.T) {
	w := &headlessEventWindow{}
	before := &ScreenshotOptions{MaxDimension: 640}
	after := &ScreenshotOptions{MaxDimension: 640}
	final := &ScreenshotOptions{MaxDimension: 640}
	script := NewHeadless().
		Capture(before).
		MouseMove(4, 4).
		MouseDown(4, 4).
		MouseUp(4, 4).
		Resize(240, 140).
		Capture(after)
	err := New(
		WithHeadless(script),
		WithSize(200, 120),
		WithScreenshot(final),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if w.mouseDowns != 1 {
		t.Fatalf("mouse down count = %d, want 1", w.mouseDowns)
	}
	if before.Image == nil || before.Image.Bounds() != image.Rect(0, 0, 200, 120) {
		t.Fatalf("before image = %v", before.Image)
	}
	if after.Image == nil || after.Image.Bounds() != image.Rect(0, 0, 240, 140) {
		t.Fatalf("after image = %v", after.Image)
	}
	if final.Image == nil || final.Image.Bounds() != image.Rect(0, 0, 240, 140) {
		t.Fatalf("final image = %v", final.Image)
	}
	if w.renderer.Backend != "Headless" || w.renderer.Accelerated {
		t.Fatalf("renderer = %+v", w.renderer)
	}
}

func TestUIHeadlessLiveInteraction(t *testing.T) {
	w := &headlessEventWindow{}
	headless := NewHeadless(WithLive(), WithDensity(2))
	runErr := make(chan error, 1)
	async.Go(func() error {
		runErr <- New(
			WithHeadless(headless),
			WithSize(160, 100),
			WithRootWindow(func() Window { return w }),
		).Run()
		return nil
	})

	before := &ScreenshotOptions{MaxDimension: 640}
	shotErr := make(chan error, 1)
	async.Go(func() error {
		shotErr <- headless.Screenshot(before)
		return nil
	})
	select {
	case err := <-shotErr:
		if err != nil {
			headless.Close()
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		headless.Close()
		t.Fatal("initial live screenshot timed out")
	}
	if before.Image == nil || before.Image.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("before image = %v", before.Image)
	}
	if w.mouseDowns != 0 {
		t.Fatalf("mouse down count = %d before interaction", w.mouseDowns)
	}

	headless.MouseDown(4, 4).MouseUp(4, 4)
	after := &ScreenshotOptions{MaxDimension: 640}
	if err := headless.Screenshot(after); err != nil {
		headless.Close()
		t.Fatal(err)
	}
	if w.mouseDowns != 1 {
		t.Fatalf("mouse down count = %d, want 1", w.mouseDowns)
	}
	if after.Image == nil || after.Image.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("after image = %v", after.Image)
	}

	headless.Close()
	select {
	case err := <-runErr:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("live run did not exit after Close")
	}
	select {
	case <-headless.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("Headless.Done did not close")
	}
}

func TestUIHeadlessScreenshotRequiresLive(t *testing.T) {
	err := NewHeadless().Screenshot(&ScreenshotOptions{})
	if err == nil || !strings.Contains(err.Error(), "Live mode") {
		t.Fatalf("err = %v", err)
	}
}

type headlessDelayedWindow struct {
	ctx   *Context
	label *view.TextView
	state *view.DisplayState[string]
}

func (w *headlessDelayedWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.label = view.NewTextView(ctx, "before")
	ctx.SetContentView(w.label)
	w.state = view.NewDisplayState(w.label.View, func(text string) {
		w.label.SetText(text)
	})
}

func (w *headlessDelayedWindow) OnActivate() {
	time.AfterFunc(15*time.Millisecond, func() {
		w.state.Store("delayed")
	})
}

type headlessDropTarget struct {
	drops int
	files []string
}

func (*headlessDropTarget) OnDragEnter(*view.View, *view.DragEvent) bool { return true }
func (*headlessDropTarget) OnDragOver(*view.View, *view.DragEvent) bool  { return true }
func (*headlessDropTarget) OnDragLeave(*view.View, *view.DragEvent)      {}
func (d *headlessDropTarget) OnDrop(_ *view.View, ev *view.DragEvent) {
	d.drops++
	d.files = append([]string(nil), ev.Data.Files...)
}

type headlessDropWindow struct {
	target *headlessDropTarget
}

func (w *headlessDropWindow) OnCreate(ctx *Context, _ *Bundle) {
	view := view.NewCustomView(ctx, w.target)
	view.SetSize(200, 120)
	ctx.SetContentView(view)
}

func TestUIHeadlessScriptInjectsDragAndDrop(t *testing.T) {
	target := &headlessDropTarget{}
	script := NewHeadless().
		DragEnter([]string{"a.txt"}, 10, 10).
		Drop([]string{"a.txt"}, 10, 10)
	err := New(
		WithHeadless(script),
		WithSize(200, 120),
		WithRootWindow(func() Window { return &headlessDropWindow{target: target} }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if target.drops != 1 || !reflect.DeepEqual(target.files, []string{"a.txt"}) {
		t.Fatalf("drop target = %+v", target)
	}
}

func TestUIHeadlessSettlesDelayedCallbacks(t *testing.T) {
	w := &headlessDelayedWindow{}
	err := New(
		WithHeadless(NewHeadless(WithSettle(80*time.Millisecond))),
		WithSize(200, 120),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if text := w.label.GetText(); text != "delayed" {
		t.Fatalf("label = %q, want delayed", text)
	}
}

func TestUIHeadlessWritesCompressedScreenshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "headless.jpg")
	w := &headlessWindow{}
	shot := &ScreenshotOptions{
		MaxDimension: 1200,
	}
	err := New(
		WithHeadless(nil),
		WithSize(1600, 900),
		WithScreenshot(shot),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if shot.Image == nil || shot.Image.Bounds() != image.Rect(0, 0, 1200, 675) {
		t.Fatalf("captured image bounds = %v", shot.Image.Bounds())
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(file, shot.Image, &jpeg.Options{Quality: 82}); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() < 1024 {
		t.Fatalf("screenshot size = %d, expected rendered content", info.Size())
	}
	file, err = os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	config, err := jpeg.DecodeConfig(file)
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != 1200 || config.Height != 675 {
		t.Fatalf("screenshot size = %dx%d, want 1200x675", config.Width, config.Height)
	}
}

func TestUIHeadlessScreenshotDensity(t *testing.T) {
	w := &headlessWindow{}
	shot := &ScreenshotOptions{
		Density:      2,
		MaxDimension: 1200,
	}
	err := New(
		WithHeadless(nil),
		WithSize(160, 100),
		WithScreenshot(shot),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if w.ctx == nil || w.ctx.Density() != 2 {
		t.Fatalf("window density = %v", w.ctx)
	}
	if shot.Image == nil || shot.Image.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("captured image bounds = %v", shot.Image.Bounds())
	}
}

func TestUIHeadlessScreenshotOptionsAreFrozen(t *testing.T) {
	shot := &ScreenshotOptions{
		Density:      2,
		MaxDimension: 1200,
	}
	ui := New(
		WithHeadless(nil),
		WithSize(160, 100),
		WithScreenshot(shot),
		WithRootWindow(func() Window { return &headlessWindow{} }),
	)
	shot.Density = 1
	shot.MaxDimension = 10
	if err := ui.Run(); err != nil {
		t.Fatal(err)
	}
	if shot.Image == nil || shot.Image.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("captured image bounds = %v, want frozen 2x options", shot.Image.Bounds())
	}
}

func TestUIHeadlessScriptCaptureDensity(t *testing.T) {
	capture := &ScreenshotOptions{Density: 2, MaxDimension: 1200}
	err := New(
		WithHeadless(NewHeadless().Capture(capture)),
		WithSize(100, 80),
		WithRootWindow(func() Window { return &headlessWindow{} }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if capture.Image == nil || capture.Image.Bounds() != image.Rect(0, 0, 200, 160) {
		t.Fatalf("captured image bounds = %v", capture.Image.Bounds())
	}
}

func TestUIHeadlessScreenshotCanReturnImageOnly(t *testing.T) {
	shot := &ScreenshotOptions{MaxDimension: 640}
	err := New(
		WithHeadless(nil),
		WithSize(800, 600),
		WithScreenshot(shot),
		WithRootWindow(func() Window { return &headlessWindow{} }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if shot.Image == nil || shot.Image.Bounds() != image.Rect(0, 0, 640, 480) {
		t.Fatalf("captured image bounds = %v", shot.Image.Bounds())
	}
}

func TestUIScreenshotRequiresHeadless(t *testing.T) {
	err := New(
		WithSize(320, 200),
		WithScreenshot(&ScreenshotOptions{}),
		WithRootWindow(func() Window { return &headlessWindow{} }),
	).Run()
	if err == nil || !strings.Contains(err.Error(), "requires Headless") {
		t.Fatalf("err = %v", err)
	}
}

type menuTestWindow struct {
	ctx     *Context
	created bool
}

func (w *menuTestWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.created = true
	ctx.SetContentView(view.NewTextView(ctx, "menu"))
}

func TestApplicationMenuDispatchesActiveContext(t *testing.T) {
	backend := &fakeBackend{}
	var actionContext *Context
	backend.onRun = func() {
		if len(backend.menu) != 1 || len(backend.menu[0].Children) != 2 {
			t.Fatalf("menu = %#v", backend.menu)
		}
		action := backend.menu[0].Children[0]
		if action.Label != "Open" || action.Shortcut.Key != "o" || !action.Shortcut.Ctrl {
			t.Fatalf("action item = %#v", action)
		}
		backend.menuFn(action.ID)
	}
	w := &menuTestWindow{}
	u := New(
		WithRootWindow(func() Window { return w }),
		WithMenu(NewMenu(MenuItem{
			Label: "File",
			Children: []MenuItem{
				{Label: "Open", Shortcut: "Ctrl+O", Action: func(ctx *Context) { actionContext = ctx }},
				MenuSeparator(),
			},
		})),
	)
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	err := u.Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.created || actionContext != w.ctx {
		t.Fatalf("created=%v actionContext=%p windowContext=%p", w.created, actionContext, w.ctx)
	}
}

func TestContextAnnouncementsReachBackend(t *testing.T) {
	backend := &fakeBackend{}
	w := &announceWindow{}
	u := New(WithRootWindow(func() Window { return w }))
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if backend.announcement != "ready" || w.announced != "ready" {
		t.Fatalf("backend=%q window=%q", backend.announcement, w.announced)
	}
}

type contextDeviceWindow struct {
	same bool
}

func (w *contextDeviceWindow) OnCreate(ctx *Context, _ *Bundle) {
	first := ctx.MustGetAdapter[*DeviceManager]()
	second := ctx.MustGetAdapter[*DeviceManager]()
	w.same = first != nil && first == second
	ctx.SetContentView(view.NewTextView(ctx, first.System().GOOS))
}

func TestContextDeviceManagerIsApplicationScoped(t *testing.T) {
	w := &contextDeviceWindow{}
	err := New(
		WithHeadless(nil),
		WithSize(320, 200),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.same {
		t.Fatal("Context.Device did not return a shared manager")
	}
}

type announceWindow struct {
	announced string
}

func (w *announceWindow) OnCreate(ctx *Context, _ *Bundle) {
	if ctx.Announce("ready", view.AccessibilityAnnouncementPolite) {
		w.announced = "ready"
	}
	ctx.SetContentView(view.NewTextView(ctx, "announce"))
}

func TestSystemTrayDispatchesActiveContext(t *testing.T) {
	backend := &fakeBackend{}
	var actionContext *Context
	backend.onRun = func() {
		if backend.tray == nil || backend.tray.Title != "go-view" ||
			backend.tray.Tooltip != "go-view actions" || len(backend.tray.Items) != 1 {
			t.Fatalf("tray = %#v", backend.tray)
		}
		backend.trayFn(backend.tray.Items[0].ID)
	}
	w := &menuTestWindow{}
	u := New(
		WithRootWindow(func() Window { return w }),
		WithTray(&Tray{
			Title:   "go-view",
			Tooltip: "go-view actions",
			Items: []MenuItem{{
				Label:  "Show",
				Action: func(ctx *Context) { actionContext = ctx },
			}},
		}),
	)
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	err := u.Run()
	if err != nil {
		t.Fatal(err)
	}
	if actionContext != w.ctx {
		t.Fatalf("actionContext=%p windowContext=%p", actionContext, w.ctx)
	}
	if backend.tray != nil {
		t.Fatal("tray was not removed during shutdown")
	}
}

type testStoreService struct {
	Name string
}

type testAPIService struct {
	BaseURL string
}

type testFactoryService struct {
	BaseURL string
}

type serviceApplication struct {
	ApplicationBase
	Store   *testStoreService `inject:""`
	APIFlag string
}

func (a *serviceApplication) OnCreate() {
	if a.Store != nil {
		a.APIFlag = "created:" + a.Store.Name
	}
}

func (a *serviceApplication) ProvideDependencies(dependencies *DependencyRegistry) {
	_ = dependencies.Inject(&testAPIService{BaseURL: a.APIFlag})
}

type serviceWindow struct {
	ctx     *Context
	Store   *testStoreService   `inject:""`
	API     *testAPIService     `inject:""`
	Factory *testFactoryService `inject:""`
	Lookup  *testStoreService
	Created bool
}

func (w *serviceWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.Created = w.Store != nil && w.API != nil && w.Factory != nil
	w.Lookup, _ = ctx.GetDependency[*testStoreService]()
	ctx.SetContentView(view.NewTextView(ctx, "dependencies"))
}

func TestApplicationDependenciesInjectedBeforeWindowCreate(t *testing.T) {
	store := &testStoreService{Name: "orders"}
	app := &serviceApplication{}
	w := &serviceWindow{}
	factoryCalled := false
	err := New(
		WithHeadless(nil),
		WithSize(320, 200),
		WithApplication(func() Application { return app }),
		WithDependency(store),
		WithDependencyFactory(func(current Application) *testFactoryService {
			factoryCalled = true
			if current != app || app.APIFlag != "created:orders" {
				t.Fatalf("factory app = %#v, flag = %q", current, app.APIFlag)
			}
			return &testFactoryService{BaseURL: app.APIFlag}
		}),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !factoryCalled || !w.Created {
		t.Fatalf("factoryCalled=%v windowCreated=%v", factoryCalled, w.Created)
	}
	if w.Store != store || w.Lookup != store {
		t.Fatalf("store injection=%p lookup=%p want %p", w.Store, w.Lookup, store)
	}
	if w.API == nil || w.API.BaseURL != "created:orders" {
		t.Fatalf("API dependency = %#v", w.API)
	}
	if w.Factory == nil || w.Factory.BaseURL != "created:orders" {
		t.Fatalf("factory dependency = %#v", w.Factory)
	}
}

type missingDependencyWindow struct {
	Store *testStoreService `inject:""`
}

func (w *missingDependencyWindow) OnCreate(ctx *Context, _ *Bundle) {
	ctx.SetContentView(view.NewTextView(ctx, "missing"))
}

func TestWindowDependencyInjectionFailsFast(t *testing.T) {
	err := New(
		WithHeadless(nil),
		WithRootWindow(func() Window { return &missingDependencyWindow{} }),
	).Run()
	if err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("err = %v", err)
	}
}

type startupTestService struct {
	WorkerBase
	log              []string
	createCtx        *ApplicationContext
	lifecycleContext context.Context
}

func (s *startupTestService) OnCreate(ctx *ApplicationContext) {
	s.createCtx = ctx
	s.lifecycleContext = ctx
	if s.Context() != ctx {
		panic("WorkerBase context was not bound before OnCreate")
	}
	s.log = append(s.log, "create")
}

func (s *startupTestService) OnStart(intent *Intent) {
	value := ""
	if intent != nil {
		value, _ = intent.GetString("run")
	}
	s.log = append(s.log, "start:"+value)
}

func (s *startupTestService) OnDestroy() {
	s.log = append(s.log, "destroy")
}

type triggeredTestService struct {
	WorkerBase
	log               []string
	createCtx         *ApplicationContext
	lifecycleContexts []context.Context
}

func (s *triggeredTestService) OnCreate(ctx *ApplicationContext) {
	s.createCtx = ctx
	s.lifecycleContexts = append(s.lifecycleContexts, ctx)
	s.log = append(s.log, "create")
}

func (s *triggeredTestService) OnStart(intent *Intent) {
	value := ""
	if intent != nil {
		value, _ = intent.GetString("run")
	}
	s.log = append(s.log, "start:"+value)
}

func (s *triggeredTestService) OnDestroy() {
	s.log = append(s.log, "destroy")
}

type serviceTriggerWindow struct {
	dependenciesOK bool
	triggered      *triggeredTestService
	ctx            *Context
}

func (w *serviceTriggerWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	_, w.dependenciesOK = ctx.GetDependency[*startupTestService]()
	_, w.dependenciesOK = ctx.GetDependency[*triggeredTestService]()
	ctx.SetContentView(view.NewTextView(ctx, "worker triggers"))
}

func (w *serviceTriggerWindow) OnActivate() {
	intent := NewIntent(nil).PutString("run", "ui")
	StartWorker(w.ctx, w.triggered, intent)
}

func TestStartedWorkersLaunchAndTriggerFromUI(t *testing.T) {
	startup := &startupTestService{}
	triggered := &triggeredTestService{}
	w := &serviceTriggerWindow{triggered: triggered}
	err := New(
		WithHeadless(nil),
		WithSize(320, 200),
		WithDependency(startup),
		WithDependency(triggered),
		WithLaunchWorker(func() *startupTestService { return startup }),
		WithWorker(func() *triggeredTestService { return triggered }),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.dependenciesOK {
		t.Fatal("Window could not resolve registered Workers")
	}
	if startup.createCtx == nil || triggered.createCtx == nil {
		t.Fatalf("Worker contexts startup=%p triggered=%p", startup.createCtx, triggered.createCtx)
	}
	if startup.createCtx == w.ctx.ApplicationContext || triggered.createCtx == w.ctx.ApplicationContext {
		t.Fatal("Worker reused the process-wide ApplicationContext as its lifecycle context")
	}
	if startup.createCtx.App() != w.ctx.ApplicationContext.App() ||
		triggered.createCtx.App() != w.ctx.ApplicationContext.App() {
		t.Fatal("Worker contexts did not retain access to the Application")
	}
	if startup.lifecycleContext == nil {
		t.Fatal("startup Worker lifecycle context is nil")
	}
	select {
	case <-startup.lifecycleContext.Done():
	default:
		t.Fatal("startup Worker lifecycle context was not canceled")
	}
	select {
	case <-triggered.createCtx.Done():
	default:
		t.Fatal("triggered Worker lifecycle context was not canceled")
	}
	if want := []string{"create", "start:", "destroy"}; !reflect.DeepEqual(startup.log, want) {
		t.Fatalf("startup log = %v", startup.log)
	}
	if want := []string{"create", "start:ui", "destroy"}; !reflect.DeepEqual(triggered.log, want) {
		t.Fatalf("triggered log = %v", triggered.log)
	}
}

type restartWindow struct {
	ctx     *Context
	service *triggeredTestService
}

func (w *restartWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "restart service"))
}

func (w *restartWindow) OnActivate() {
	first := NewIntent(nil).PutString("run", "first")
	second := NewIntent(nil).PutString("run", "second")
	StartWorker(w.ctx, w.service, first)
	StopWorker(w.ctx, w.service)
	StartWorker(w.ctx, w.service, second)
}

func TestRegisterWorkerByType(t *testing.T) {
	worker := &triggeredTestService{}
	w := &serviceTriggerWindow{triggered: worker}
	err := New(
		WithHeadless(nil),
		WithSize(320, 200),
		WithDependency(worker),
		WithWorker(func() *triggeredTestService { return worker }),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.dependenciesOK {
		t.Fatal("registered Worker was not available as a dependency")
	}
	want := []string{"create", "start:ui", "destroy"}
	if !reflect.DeepEqual(worker.log, want) {
		t.Fatalf("worker log = %v, want %v", worker.log, want)
	}
}

func TestWorkerStopAndRestart(t *testing.T) {
	service := &triggeredTestService{}
	w := &restartWindow{service: service}
	err := New(
		WithHeadless(nil),
		WithSize(320, 200),
		WithDependency(service),
		WithWorker(func() *triggeredTestService { return service }),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"create", "start:first", "destroy",
		"create", "start:second", "destroy",
	}
	if !reflect.DeepEqual(service.log, want) {
		t.Fatalf("service log = %v, want %v", service.log, want)
	}
	if len(service.lifecycleContexts) != 2 {
		t.Fatalf("lifecycle contexts = %d, want 2", len(service.lifecycleContexts))
	}
	if service.lifecycleContexts[0] == service.lifecycleContexts[1] {
		t.Fatal("Worker restart reused the canceled lifecycle context")
	}
	for index, ctx := range service.lifecycleContexts {
		select {
		case <-ctx.Done():
		default:
			t.Fatalf("Worker lifecycle context %d was not canceled", index)
		}
	}
}

func TestPanicHandler(t *testing.T) {
	panicWindow := &panicOnCreateWindow{}
	var recovered any
	u, _ := newFakeUI(t,
		WithRootWindow(func() Window { return panicWindow }),
		WithPanicHandler(func(r any) { recovered = r }),
	)
	err := u.Run()
	if err == nil || !strings.Contains(err.Error(), "OnCreate panic") {
		t.Fatalf("err = %v", err)
	}
	if recovered != "boom" {
		t.Fatalf("recovered = %v", recovered)
	}
}

type panicOnCreateWindow struct{}

func (w *panicOnCreateWindow) OnCreate(*Context, *Bundle) { panic("boom") }

type themeCaptureWindow struct {
	dark   bool
	locale string
}

func (w *themeCaptureWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.dark = ctx.Theme().Dark
	w.locale = ctx.Configuration().Locale
	ctx.SetContentView(view.NewTextView(ctx, "theme"))
}

type themeModeProbeWindow struct {
	dark  bool
	bg    view.Color
	after []bool
}

func (w *themeModeProbeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.dark = ctx.Theme().Dark
	w.bg = ctx.Theme().Background
	ctx.SetContentView(view.NewTextView(ctx, "theme"))
	ctx.GetWindow().SetThemeMode(ThemeSystem)
	w.after = append(w.after, ctx.Theme().Dark)
	ctx.GetWindow().SetThemeMode(ThemeDark)
	w.after = append(w.after, ctx.Theme().Dark)
	ctx.GetWindow().SetThemeMode(ThemeLight)
	w.after = append(w.after, ctx.Theme().Dark)
}

func TestUIWindowChromeOptions(t *testing.T) {
	backend := &fakeBackend{}
	u := New(
		WithTitleBar(TitleBarHidden),
		WithMinSize(900, 600),
		WithMaxSize(1600, 1000),
		WithRootWindow(func() Window { return &themeCaptureWindow{} }),
	)
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	opts := backend.opts
	if !opts.HideTitleBar || opts.Frameless {
		t.Fatalf("title bar options = %+v", opts)
	}
	if opts.MinWidth != 900 || opts.MinHeight != 600 || opts.MaxWidth != 1600 || opts.MaxHeight != 1000 {
		t.Fatalf("size limits = %d/%d %d/%d", opts.MinWidth, opts.MinHeight, opts.MaxWidth, opts.MaxHeight)
	}

	backend = &fakeBackend{}
	u = New(
		WithTitleBar(TitleBarFrameless),
		WithRootWindow(func() Window { return &themeCaptureWindow{} }),
	)
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if !backend.opts.HideTitleBar || !backend.opts.Frameless {
		t.Fatalf("frameless options = %+v", backend.opts)
	}
}

func TestUIThemePairAndMode(t *testing.T) {
	light := view.LightTheme()
	light.Background = view.Hex("#010203")
	dark := view.DarkTheme()
	dark.Background = view.Hex("#040506")
	backend := &fakeBackend{dark: true}
	probe := &themeModeProbeWindow{}
	u := New(
		WithThemes(light, dark),
		WithRootWindow(func() Window { return probe }),
	)
	u.newPlatform = func() (system.Backend, error) { return backend, nil }
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if !probe.dark || probe.bg != dark.Background {
		t.Fatalf("initial theme = dark:%v bg:%v", probe.dark, probe.bg)
	}
	want := []bool{true, true, false}
	for i, value := range probe.after {
		if value != want[i] {
			t.Fatalf("mode switch %d = %v, want %v", i, value, want[i])
		}
	}

	probe = &themeModeProbeWindow{}
	u = New(
		WithThemes(light, dark),
		WithThemeMode(ThemeLight),
		WithRootWindow(func() Window { return probe }),
	)
	u.newPlatform = func() (system.Backend, error) { return &fakeBackend{dark: true}, nil }
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if probe.dark || probe.bg != light.Background {
		t.Fatalf("fixed light theme = dark:%v bg:%v", probe.dark, probe.bg)
	}
}

func TestUISystemThemeAndLocale(t *testing.T) {
	newUI := func(dark bool, options ...Option) (*UI, *fakeBackend) {
		backend := &fakeBackend{dark: dark}
		u := New(options...)
		u.newPlatform = func() (system.Backend, error) { return backend, nil }
		return u, backend
	}

	w := &themeCaptureWindow{}
	u, _ := newUI(true, WithLocale("de-DE"), WithRootWindow(func() Window { return w }))
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if !w.dark {
		t.Fatal("default theme did not follow system dark mode")
	}
	if w.locale != "de-DE" {
		t.Fatalf("locale = %q, want de-DE", w.locale)
	}

	w = &themeCaptureWindow{}
	u, _ = newUI(false, WithLocale("ZH-hans"), WithRootWindow(func() Window { return w }))
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if w.locale != "zh-Hans" {
		t.Fatalf("canonical locale = %q, want zh-Hans", w.locale)
	}

	w = &themeCaptureWindow{}
	u, _ = newUI(true, WithTheme(view.LightTheme()), WithRootWindow(func() Window { return w }))
	if err := u.Run(); err != nil {
		t.Fatal(err)
	}
	if w.dark {
		t.Fatal("explicit light theme was overridden by system dark mode")
	}
}

func TestUIRejectsInvalidLocale(t *testing.T) {
	backend := &fakeBackend{}
	err := New(
		WithLocale("en_US"),
		WithRootWindow(func() Window { return &minimalWindow{} }),
	).runWith(backend)
	if err == nil {
		t.Fatal("UI accepted an invalid locale")
	}
}

type transparentHeadlessWindow struct{}

func (w *transparentHeadlessWindow) OnCreate(ctx *Context, _ *Bundle) {
	root := view.NewFrameLayout(ctx)
	dot := view.NewView(ctx)
	dot.SetBackgroundColor(view.RGB(255, 0, 0))
	root.AddView(dot, view.LayoutParams{Width: 20, Height: 20, Gravity: view.GravityCenter})
	ctx.SetContentView(root)
}

func TestUITransparentHeadlessPreservesAlpha(t *testing.T) {
	shot := &ScreenshotOptions{MaxDimension: 640}
	err := New(
		WithHeadless(nil),
		WithTransparent(true),
		WithSize(80, 80),
		WithScreenshot(shot),
		WithRootWindow(func() Window { return &transparentHeadlessWindow{} }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if shot.Image == nil {
		t.Fatal("transparent screenshot is nil")
	}
	if _, _, _, alpha := shot.Image.At(2, 2).RGBA(); alpha != 0 {
		t.Fatalf("corner alpha = %d, want 0", alpha)
	}
	if _, _, _, alpha := shot.Image.At(40, 40).RGBA(); alpha != 0xffff {
		t.Fatalf("content alpha = %d, want opaque", alpha)
	}
}

func TestUITransparentReachesBackendOptions(t *testing.T) {
	backend := &fakeBackend{}
	err := New(
		WithTransparent(true),
		WithRootWindow(func() Window { return &minimalWindow{} }),
	).runWith(backend)
	if err != nil {
		t.Fatal(err)
	}
	if !backend.opts.Transparent {
		t.Fatal("Transparent did not reach system.Options")
	}
}

type managerStartWindow struct {
	ctx     *Context
	started bool
	start   func(*Context)
}

func (w *managerStartWindow) OnCreate(ctx *Context, _ *Bundle) { w.ctx = ctx }

func (w *managerStartWindow) OnActivate() {
	if w.started {
		return
	}
	w.started = true
	if w.start != nil {
		w.start(w.ctx)
	}
}

type petProbeWindow struct {
	onCreate func(*Context)
}

func (w *petProbeWindow) OnCreate(ctx *Context, _ *Bundle) {
	if w.onCreate != nil {
		w.onCreate(ctx)
	}
	ctx.SetContentView(view.NewView(ctx))
}

func TestUIStartTransparentPetRootHeadless(t *testing.T) {
	petCreated := false
	manager := &managerStartWindow{}
	manager.start = func(ctx *Context) {
		ok := ctx.StartRootWindowWithOptions(
			NewIntent(func() Window { return &petProbeWindow{onCreate: func(*Context) { petCreated = true }} }),
			WithTitle("pet"),
			WithSize(160, 160),
			WithTitleBar(TitleBarFrameless),
			WithTransparent(true),
			WithAlwaysOnTop(true),
			WithStateKey("pet-headless"),
		)
		if !ok {
			t.Error("StartRootWindowWithOptions returned false")
		}
	}
	err := New(
		WithHeadless(NewHeadless(WithSettle(80*time.Millisecond))),
		WithSize(320, 240),
		WithRootWindow(func() Window { return manager }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !petCreated {
		t.Fatal("transparent pet root was not created")
	}
}

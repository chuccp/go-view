package window

import (
	"strings"
	"testing"

	"github.com/chuccp/go-view/internal/softcanvas"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

type debugModeWindow struct {
	ctx    *Context
	label  *view.TextView
	button *view.Button
	clicks int
}

func (w *debugModeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.label = view.NewTextView(ctx, "before")
	w.label.SetID(view.ID("debug-content"))
	w.button = view.NewButton(ctx, "Action")
	w.button.OnClick(func(*view.Event) {
		w.clicks++
	})
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.AddView(w.label)
	root.AddView(w.button)
	ctx.SetContentView(root)
}

func newDebugModeTestCore(
	t *testing.T,
) (*windowCore, *windowHost, *fakeBackend, *debugModeWindow) {
	t.Helper()
	backend := &fakeBackend{}
	host := newTestHost(backend)
	host.debugMode = true
	w := &debugModeWindow{}
	core, err := newWindowCore(host, func() Window { return w }, system.Options{
		Title:     "debug",
		Width:     800,
		Height:    600,
		Resizable: true,
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	host.addRoot(core)
	t.Cleanup(func() {
		if !core.destroyed {
			core.closeNow()
		}
	})
	core.create(nil)
	core.show()
	return core, host, backend, w
}

func openDebugInspectorForTest(t *testing.T, core *windowCore) *windowCore {
	t.Helper()
	button, ok := core.host.Content().FindViewByTag[view.View]("DebugInspectorButton")
	if !ok || !button.PerformClick() {
		t.Fatal("floating XML button could not open the inspector")
	}
	if core.debugPanel == nil || core.debugPanel.destroyed {
		t.Fatal("separate XML inspector Window was not created")
	}
	return core.debugPanel
}

func TestDebugModeUsesSeparateLiveInspectorWindow(t *testing.T) {
	core, host, backend, w := newDebugModeTestCore(t)
	if got := w.ctx.BaseView(); got == nil || got.GetTag() != "LinearLayout" {
		t.Fatalf("Context.BaseView = %#v, want application root", got)
	}
	wrapper := core.host.Content()
	if wrapper == nil || wrapper.GetTag() != "DebugInspectorHost" {
		t.Fatalf("host content = %#v, want debug wrapper", wrapper)
	}
	if wrapper == w.ctx.BaseView() {
		t.Fatal("debug wrapper replaced the application content root")
	}
	w.ctx.SetContentView(w.ctx.BaseView())
	if core.host.Content() != wrapper {
		t.Fatal("setting the same content root recreated the debug wrapper")
	}

	panel := openDebugInspectorForTest(t, core)
	if len(host.rootSnapshot()) != 2 || panel == core || panel.ctx == w.ctx {
		t.Fatal("XML inspector is not a separate root Window")
	}
	if panel.rootFlag != true || panel.modal {
		t.Fatal("XML inspector must be a non-modal native utility Window")
	}
	_, hasNestedDebugButton := panel.host.Content().FindViewByTag[view.View]("DebugInspectorButton")
	if panel.debugMode || hasNestedDebugButton {
		t.Fatal("inspector Window recursively mounted another Debug button")
	}
	if strings.Contains(backend.opts.Title, "Debug") {
		t.Fatalf("inspector native title still contains Debug: %q", backend.opts.Title)
	}
	panelTitle, ok := panel.ctx.BaseView().FindViewByTag[view.TextView]("DebugInspectorTitle")
	if !ok || strings.Contains(panelTitle.GetText(), "Debug") {
		t.Fatalf("inspector header title = %q, want no Debug label", panelTitle.GetText())
	}
	code, ok := panel.ctx.BaseView().FindViewByTag[view.CodeEditor]("DebugInspectorXML")
	if !ok {
		t.Fatal("inspector XML editor was not mounted")
	}
	if got := code.GetText(); !strings.Contains(got, `text="before"`) {
		t.Fatalf("inspector did not capture initial XML:\n%s", got)
	}

	w.label.SetText("after")
	core.paint(nil)
	if got := code.GetText(); !strings.Contains(got, `text="after"`) {
		t.Fatalf("inspector did not follow a live source frame:\n%s", got)
	}

	button, _ := wrapper.FindViewByTag[view.View]("DebugInspectorButton")
	if button.GetVisibility() != view.Gone {
		t.Fatal("Debug button remained visible while the inspector Window was open")
	}
	core.openDebugInspectorPanel()
	if len(host.rootSnapshot()) != 2 || core.debugPanel != panel {
		t.Fatal("requesting an open inspector created a duplicate Window")
	}

	panel.closeNow()
	if core.debugPanel != nil {
		t.Fatal("closed inspector Window was not detached from the source")
	}
	if button.GetVisibility() != view.Visible {
		t.Fatal("Debug button was not restored after closing the inspector")
	}
	reopened := openDebugInspectorForTest(t, core)
	if reopened == panel || len(host.rootSnapshot()) != 2 {
		t.Fatal("inspector did not open again after being closed")
	}
}

func TestDebugInspectorButtonIsDraggableAndPanelIsNativeResizable(t *testing.T) {
	core, _, backend, _ := newDebugModeTestCore(t)
	canvas := softcanvas.New(800, 600)
	core.paint(canvas)

	wrapper := core.host.Content()
	button, ok := wrapper.FindViewByTag[view.View]("DebugInspectorButton")
	if !ok {
		t.Fatal("floating XML button was not mounted")
	}
	buttonBounds := button.BoundsInWindow()
	buttonCenterX := buttonBounds.Left + buttonBounds.Width()/2
	buttonCenterY := buttonBounds.Top + buttonBounds.Height()/2
	if buttonBounds.Right != 784 || buttonBounds.Bottom != 584 {
		t.Fatalf(
			"floating Debug button is not anchored bottom-right: bounds=%+v",
			buttonBounds,
		)
	}
	core.mouseDown(buttonCenterX, buttonCenterY, view.MouseLeft)
	core.mouseMove(buttonCenterX-90, buttonCenterY-60)
	core.mouseUp(buttonCenterX-90, buttonCenterY-60, view.MouseLeft)
	movedBounds := button.BoundsInWindow()
	if movedBounds.Left > buttonBounds.Left-20 || movedBounds.Top > buttonBounds.Top-20 {
		t.Fatalf("Debug button did not move: before=%+v after=%+v", buttonBounds, movedBounds)
	}
	if core.debugPanel != nil {
		t.Fatal("dragging the XML button also opened the inspector")
	}

	clickX := movedBounds.Left + movedBounds.Width()/2
	clickY := movedBounds.Top + movedBounds.Height()/2
	core.mouseDown(clickX, clickY, view.MouseLeft)
	core.mouseUp(clickX, clickY, view.MouseLeft)
	if core.debugPanel == nil {
		t.Fatal("clicking the moved XML button did not open the inspector")
	}
	if !backend.opts.Resizable || !backend.opts.Utility || backend.opts.Parent == nil ||
		backend.opts.HideTitleBar {
		t.Fatalf(
			"inspector native Window is not a resizable native utility: %+v",
			backend.opts,
		)
	}
	if backend.opts.Width != 600 || backend.opts.Height != 520 {
		t.Fatalf("inspector size = %dx%d, want 600x520", backend.opts.Width, backend.opts.Height)
	}
}

func TestDebugInspectorWindowIsNotModalAndParentStillWorks(t *testing.T) {
	core, _, _, w := newDebugModeTestCore(t)
	canvas := softcanvas.New(800, 600)
	core.paint(canvas)
	panel := openDebugInspectorForTest(t, core)

	if view.HasOverlay(w.ctx) || panel.modal {
		t.Fatal("XML inspector must not be modal")
	}
	// Clicking the source window activates it again while the inspector stays
	// open, which is what the native backend does when the user clicks it.
	core.handleActivate(true)
	buttonBounds := w.button.BaseView().BoundsInWindow()
	buttonX := buttonBounds.Left + buttonBounds.Width()/2
	buttonY := buttonBounds.Top + buttonBounds.Height()/2
	core.mouseDown(buttonX, buttonY, view.MouseLeft)
	core.mouseUp(buttonX, buttonY, view.MouseLeft)
	if w.clicks != 1 {
		t.Fatalf("application button clicks = %d, want 1 while inspector is open", w.clicks)
	}
	if core.debugPanel != panel || panel.destroyed || panel.modal {
		t.Fatal("using the source window changed or blocked the inspector")
	}
}

func TestDebugModeOptionIsFrozenIntoAppConfig(t *testing.T) {
	cfg := ConfigureApp(WithDebugMode(true))
	if !cfg.DebugMode {
		t.Fatal("WithDebugMode(true) was not retained in AppConfig")
	}
	if cfg := ConfigureApp(); cfg.DebugMode {
		t.Fatal("DebugMode must be disabled by default")
	}
}

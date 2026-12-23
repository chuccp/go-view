package window

import (
	"testing"

	"github.com/chuccp/go-view/internal/system"
	publicsystem "github.com/chuccp/go-view/system"
	"github.com/chuccp/go-view/view"
)

func TestTitleBarOptionsAndController(t *testing.T) {
	log := []string{}
	backend := &fakeBackend{}
	host := newTestHost(backend)
	var ctx *Context
	w := newTestWindow("root", &log)
	w.onCreate = func(c *Context, _ *Bundle) {
		ctx = c
		c.GetWindow().
			SetIcon(view.NewImage(8, 8)).
			BeginDrag()
		if insets := c.GetWindow().TitleBarInsets(); insets != (view.Insets{}) {
			t.Fatalf("insets = %+v", insets)
		}
	}
	core, err := newWindowCore(host, func() Window { return w }, system.Options{
		Title:        "test",
		Width:        400,
		Height:       300,
		Resizable:    true,
		HideTitleBar: true,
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
	if !backend.opts.HideTitleBar {
		t.Fatal("native options lost HideTitleBar")
	}
	if len(backend.windows) != 1 || backend.windows[0].icon == nil {
		t.Fatal("window icon was not delivered to the backend")
	}
	if backend.windows[0].dragCount != 1 {
		t.Fatalf("drag count = %d", backend.windows[0].dragCount)
	}
	if ctx == nil {
		t.Fatal("window was not created")
	}
}

func TestDialogOverlayThroughContext(t *testing.T) {
	log := []string{}
	w := newTestWindow("root", &log)
	var ctx *Context
	w.onCreate = func(c *Context, _ *Bundle) {
		ctx = c
		button := view.NewButton(c, "content")
		button.SetID(view.ID("content"))
		c.SetContentView(button)
		button.RequestFocus()
	}
	root, _, _ := newRootCore(t, w)

	dialog := view.NewDialog(ctx, view.WithContent(view.NewButton(ctx, "dialog")))
	if !dialog.Show() {
		t.Fatal("dialog did not show through window Context")
	}
	if !view.HasOverlay(ctx) || !view.HasOverlay(root.ctx) {
		t.Fatal("Context did not report the overlay")
	}
	root.keyDown(view.KeyEscape, 0, false, false, false)
	if view.HasOverlay(ctx) || dialog.IsShowing() {
		t.Fatal("Escape did not dismiss the dialog")
	}
}

func TestCompositionThroughWindow(t *testing.T) {
	log := []string{}
	w := newTestWindow("root", &log)
	var ctx *Context
	var edit *view.EditText
	w.onCreate = func(c *Context, _ *Bundle) {
		ctx = c
		edit = view.NewEditText(c, "")
		edit.SetID(view.ID("edit"))
		c.SetContentView(edit)
		edit.RequestFocus()
	}
	root, _, _ := newRootCore(t, w)

	root.Composition("ni", 1)
	if !edit.IsComposing() || edit.CompositionText() != "ni" {
		t.Fatalf("composition = %v/%q", edit.IsComposing(), edit.CompositionText())
	}
	root.TextInputString("你")
	if edit.IsComposing() || edit.GetText() != "你" {
		t.Fatalf("committed = %q composing=%v", edit.GetText(), edit.IsComposing())
	}
	if _, _, _, _, ok := root.CaretRect(); ok {
		// Caret metrics are produced by a paint pass; no paint has run here.
		t.Fatal("caret unexpectedly available before paint")
	}
	_ = ctx
}

func TestContextClipboardDelegation(t *testing.T) {
	log := []string{}
	w := newTestWindow("root", &log)
	var ctx *Context
	w.onCreate = func(c *Context, _ *Bundle) { ctx = c }
	_, _, backend := newRootCore(t, w)

	clipboard, ok := ctx.GetAdapter[publicsystem.ClipboardAdapter]()
	if !ok || clipboard == nil {
		t.Fatal("clipboard adapter is unavailable")
	}
	if err := clipboard.WriteText("copied text"); err != nil {
		t.Fatal(err)
	}
	if backend.clipboard != "copied text" {
		t.Fatalf("backend clipboard = %q", backend.clipboard)
	}
	text, err := clipboard.ReadText()
	if err != nil || text != "copied text" {
		t.Fatalf("ReadText = %q, %v", text, err)
	}
}

func TestSpinnerOverlayThroughContext(t *testing.T) {
	log := []string{}
	w := newTestWindow("root", &log)
	var ctx *Context
	var spinner *view.Spinner
	w.onCreate = func(c *Context, _ *Bundle) {
		ctx = c
		spinner = view.NewSpinner(c, "A", "B")
		spinner.SetID(view.ID("spinner"))
		c.SetContentView(spinner)
		spinner.RequestFocus()
	}
	root, _, _ := newRootCore(t, w)
	root.paint(nil)
	if !spinner.PerformClick() {
		t.Fatal("spinner click was not handled")
	}
	if !view.HasOverlay(ctx) {
		t.Fatal("spinner did not open an overlay in the window")
	}
	root.keyDown(view.KeyEscape, 0, false, false, false)
	if view.HasOverlay(ctx) {
		t.Fatal("Escape did not dismiss the spinner dropdown")
	}
}

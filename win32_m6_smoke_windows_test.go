//go:build windows

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type m6SmokeState struct {
	spinnerOpened    bool
	spinnerDismissed bool
	dialogShown      bool
	dialogDismissed  bool
	finished         bool
}

type m6SmokeWindow struct {
	ctx     *Context
	spinner *view.Spinner
	state   *m6SmokeState
	started bool
}

func (w *m6SmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.Padding(20)
	root.SetGap(12)
	w.spinner = view.NewSpinner(ctx, "Small", "Medium", "Large")
	w.spinner.SetID(view.ID("spinner"))
	root.AddView(w.spinner)
	root.AddView(view.NewButton(ctx, "Open dialog"))
	ctx.SetContentView(root)
}

func (w *m6SmokeWindow) OnActivate() {
	if w.started {
		return
	}
	w.started = true
	time.AfterFunc(120*time.Millisecond, func() {
		w.spinner.PerformClick()
		w.state.spinnerOpened = view.HasOverlay(w.ctx)
		w.ctx.OverlayHost().DismissOverlay()
		w.state.spinnerDismissed = !view.HasOverlay(w.ctx)

		content := view.NewLinearLayout(w.ctx, view.Vertical)
		content.SetGap(10)
		content.AddView(view.NewTextView(w.ctx, "Modal dialog"))
		dialog := view.NewDialog(w.ctx, view.WithContent(content))
		ok := view.NewButton(w.ctx, "OK")
		ok.OnClick(func(*view.Event) {
			w.state.dialogDismissed = true
			dialog.Dismiss()
		})
		content.AddView(ok)
		w.state.dialogShown = dialog.Show() && view.HasOverlay(w.ctx)
		time.AfterFunc(120*time.Millisecond, func() {
			ok.PerformClick()
			w.state.dialogDismissed = w.state.dialogDismissed && !view.HasOverlay(w.ctx)
			w.state.finished = true
			w.ctx.Finish()
		})
	})
}

// TestWin32M6Smoke opens a real window and exercises the Spinner overlay and
// modal Dialog. It is opt-in for interactive desktops.
func TestWin32M6Smoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_M6_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_M6_SMOKE=1 to open a real window")
	}
	state := &m6SmokeState{}
	err := New(
		WithTitle("go-view M6 smoke"),
		WithSize(380, 260),
		WithRootWindow(func() Window { return &m6SmokeWindow{state: state} }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !state.spinnerOpened {
		t.Fatal("Spinner did not open its overlay")
	}
	if !state.spinnerDismissed {
		t.Fatal("Spinner overlay did not dismiss")
	}
	if !state.dialogShown {
		t.Fatal("Dialog did not show its overlay")
	}
	if !state.dialogDismissed {
		t.Fatal("Dialog button click did not dismiss the dialog")
	}
	if !state.finished {
		t.Fatal("M6 smoke window did not finish")
	}
}

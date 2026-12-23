//go:build windows

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type m5SmokeState struct {
	recreated bool
	restored  bool
	themed    bool
	finished  bool
}

type m5SmokeWindow struct {
	ctx        *Context
	label      *view.TextView
	shared     *m5SmokeState
	fromSaved  bool
	recreating bool
}

func (w *m5SmokeWindow) OnCreate(ctx *Context, saved *Bundle) {
	w.ctx = ctx
	w.fromSaved = saved != nil
	if saved != nil {
		w.shared.recreated = true
	}
	w.label = view.NewTextView(ctx, "initial")
	w.label.SetID(view.ID("label"))
	ctx.SetContentView(w.label)
}

func (w *m5SmokeWindow) OnActivate() {
	if w.shared.finished {
		return
	}
	if !w.fromSaved {
		if w.recreating {
			return
		}
		w.recreating = true
		w.label.SetText("recreated")
		time.AfterFunc(120*time.Millisecond, func() {
			w.ctx.Recreate()
		})
		return
	}
	if w.label.GetText() == "recreated" {
		w.shared.restored = true
	}
	w.ctx.GetWindow().SetTheme(view.DarkTheme())
	w.shared.themed = w.ctx.Configuration().Dark
	time.AfterFunc(120*time.Millisecond, func() {
		w.shared.finished = true
		w.ctx.Finish()
	})
}

// TestWin32M5Smoke exercises Recreate, view-state restoration, focus and theme
// changes against a real Win32 window. It is opt-in for interactive desktops.
func TestWin32M5Smoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_M5_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_M5_SMOKE=1 to open a real window")
	}
	state := &m5SmokeState{}
	err := New(
		WithTitle("go-view M5 smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return &m5SmokeWindow{shared: state} }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !state.recreated {
		t.Fatal("Window was not recreated")
	}
	if !state.restored {
		t.Fatal("view state was not restored across Recreate")
	}
	if !state.themed {
		t.Fatal("theme change was not reflected in Configuration")
	}
	if !state.finished {
		t.Fatal("recreated window did not finish")
	}
}

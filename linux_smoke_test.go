//go:build linux

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type linuxSmokeWindow struct {
	ctx       *Context
	scheduled bool
	destroyed bool
}

func (w *linuxSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.AddView(view.NewTextView(ctx, "go-view Linux/X11 smoke"))
	root.AddView(view.NewButton(ctx, "OK"))
	ctx.SetContentView(root)
}

func (w *linuxSmokeWindow) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	time.AfterFunc(200*time.Millisecond, w.ctx.Finish)
}

func (w *linuxSmokeWindow) OnDestroy() {
	w.destroyed = true
}

// TestLinuxSmoke creates a real X11 window, paints it and exits. Run it under
// Xvfb or an interactive Linux desktop.
func TestLinuxSmoke(t *testing.T) {
	if os.Getenv("GOUI_LINUX_SMOKE") == "" {
		t.Skip("set GOUI_LINUX_SMOKE=1 under X11 to open a real window")
	}
	w := &linuxSmokeWindow{}
	err := New(
		WithTitle("go-view Linux smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.destroyed {
		t.Fatal("window was not destroyed")
	}
}

type linuxMultiRootFirst struct {
	ctx       *Context
	started   bool
	destroyed bool
	second    *linuxMultiRootSecond
}

func (w *linuxMultiRootFirst) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "first task"))
}

func (w *linuxMultiRootFirst) OnActivate() {
	if w.started {
		return
	}
	w.started = true
	time.AfterFunc(80*time.Millisecond, func() {
		w.ctx.StartRootWindow(NewIntent(func() Window { return w.second }))
	})
	time.AfterFunc(350*time.Millisecond, w.ctx.Finish)
}

func (w *linuxMultiRootFirst) OnDestroy() { w.destroyed = true }

type linuxMultiRootSecond struct {
	ctx       *Context
	scheduled bool
	destroyed bool
}

func (w *linuxMultiRootSecond) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.SetContentView(view.NewTextView(ctx, "second task"))
}

func (w *linuxMultiRootSecond) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	time.AfterFunc(80*time.Millisecond, w.ctx.Finish)
}

func (w *linuxMultiRootSecond) OnDestroy() { w.destroyed = true }

// TestLinuxMultiRootSmoke verifies independent X11 root windows.
func TestLinuxMultiRootSmoke(t *testing.T) {
	if os.Getenv("GOUI_LINUX_MULTIROOT_SMOKE") == "" {
		t.Skip("set GOUI_LINUX_MULTIROOT_SMOKE=1 under X11 to open real windows")
	}
	second := &linuxMultiRootSecond{}
	first := &linuxMultiRootFirst{second: second}
	err := New(
		WithTitle("go-view Linux multi-root smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return first }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !first.destroyed || !second.destroyed {
		t.Fatalf("first destroyed=%v second destroyed=%v", first.destroyed, second.destroyed)
	}
}

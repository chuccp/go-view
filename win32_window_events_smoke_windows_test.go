//go:build windows

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type windowEventSmokeWindow struct {
	ctx        *Context
	controller *WindowController
	seen       map[WindowEventType]bool
	scheduled  bool
}

func (w *windowEventSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	w.seen = make(map[WindowEventType]bool)
	w.controller = ctx.GetWindow()
	w.controller.OnAny(func(event *WindowEvent) {
		w.seen[event.Type] = true
	})

	root := view.NewLinearLayout(ctx, view.Vertical)
	root.Padding(20)
	root.AddView(view.NewTextView(ctx, "WindowController event smoke"))
	ctx.SetContentView(root)
}

func (w *windowEventSmokeWindow) OnActivate() {
	if w.scheduled {
		return
	}
	w.scheduled = true
	time.AfterFunc(40*time.Millisecond, func() {
		w.controller.SetTitle("go-view event smoke changed")
	})
	time.AfterFunc(80*time.Millisecond, func() {
		w.controller.SetPosition(120, 100)
	})
	time.AfterFunc(120*time.Millisecond, func() {
		w.controller.SetSize(520, 360)
	})
	time.AfterFunc(180*time.Millisecond, func() {
		w.controller.SetFullscreen(true)
	})
	time.AfterFunc(360*time.Millisecond, func() {
		w.controller.SetFullscreen(false)
	})
	time.AfterFunc(500*time.Millisecond, func() {
		w.controller.Minimize()
	})
	time.AfterFunc(700*time.Millisecond, func() {
		w.controller.Restore()
	})
	time.AfterFunc(850*time.Millisecond, func() {
		w.controller.Close()
	})
}

func TestWin32WindowControllerEventSmoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_EVENT_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_EVENT_SMOKE=1 to exercise native window events")
	}
	w := &windowEventSmokeWindow{}
	err := New(
		WithTitle("go-view event smoke"),
		WithSize(480, 320),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	for _, typ := range []WindowEventType{
		WindowEventCreated,
		WindowEventShown,
		WindowEventFocused,
		WindowEventBlurred,
		WindowEventMoved,
		WindowEventResized,
		WindowEventTitleChanged,
		WindowEventEnteredFullscreen,
		WindowEventLeftFullscreen,
		WindowEventHidden,
		WindowEventMinimized,
		WindowEventRestored,
		WindowEventStateChanged,
		WindowEventCloseRequested,
		WindowEventClosed,
	} {
		if !w.seen[typ] {
			t.Errorf("native event %q was not observed", typ)
		}
	}
}

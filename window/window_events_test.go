package window

import (
	"testing"

	"github.com/chuccp/go-view/event"
	"github.com/chuccp/go-view/view"
)

func TestWindowControllerEventStream(t *testing.T) {
	core, _, backend := newRootCore(t, newTestWindow("main", nil))
	controller := core.ctx.GetWindow()
	native := backend.windows[0]

	var got []WindowEventType
	eventByType := make(map[WindowEventType]*WindowEvent)
	cancelAll := controller.OnAny(func(event *WindowEvent) {
		got = append(got, event.Type)
		eventByType[event.Type] = event
	})
	defer cancelAll.Cancel()

	focuses := 0
	cancelFocus := controller.OnFocus(func(event *WindowEvent) {
		if event.Focused {
			focuses++
		}
	})
	defer cancelFocus.Cancel()
	var resizes []WindowEvent
	cancelResize := controller.OnResize(func(event *WindowEvent) {
		resizes = append(resizes, *event)
	})
	defer cancelResize.Cancel()

	core.handleActivate(false)
	core.handleActivate(true)
	core.handleResize(420, 300, 1.5)
	core.Moved(10, 20)
	core.Moved(10, 20)
	controller.SetPosition(30, 40)
	controller.SetTitle("Events")
	controller.SetTheme(view.DarkTheme())
	controller.SetLocale("zh-CN")
	controller.Maximize()
	controller.Minimize()
	controller.Restore()
	controller.SetFullscreen(true)
	controller.SetFullscreen(false)
	controller.SetSize(500, 360)

	if focuses != 1 {
		t.Fatalf("focus listener calls = %d, want 1", focuses)
	}
	for _, typ := range []WindowEventType{
		WindowEventFocused,
		WindowEventBlurred,
		WindowEventResized,
		WindowEventMoved,
		WindowEventTitleChanged,
		WindowEventThemeChanged,
		WindowEventLocaleChanged,
		WindowEventMaximized,
		WindowEventMinimized,
		WindowEventRestored,
		WindowEventEnteredFullscreen,
		WindowEventLeftFullscreen,
		WindowEventStateChanged,
	} {
		if !containsWindowEvent(got, typ) {
			t.Fatalf("missing event %q in %v", typ, got)
		}
	}
	if countWindowEvent(got, WindowEventMoved) != 2 {
		t.Fatalf("move events = %d, want 2 after duplicate suppression", countWindowEvent(got, WindowEventMoved))
	}
	for _, typ := range []WindowEventType{
		WindowEventFocused,
		WindowEventBlurred,
		WindowEventMaximized,
		WindowEventMinimized,
		WindowEventRestored,
		WindowEventEnteredFullscreen,
		WindowEventLeftFullscreen,
	} {
		if count := countWindowEvent(got, typ); count != 1 {
			t.Fatalf("%s events = %d, want 1", typ, count)
		}
	}
	if len(resizes) == 0 || resizes[0].Width != 420 || resizes[0].Height != 300 {
		t.Fatalf("resize events = %+v", resizes)
	}
	moved := eventByType[WindowEventMoved]
	if moved == nil || moved.X != 30 || moved.Y != 40 {
		t.Fatalf("last move event = %+v", moved)
	}
	if x, y := controller.Position(); x != 30 || y != 40 {
		t.Fatalf("position = %d,%d", x, y)
	}
	if native.title != "Events" {
		t.Fatalf("native title = %q", native.title)
	}
}

func TestWindowControllerEventCancellationAndCustomEmit(t *testing.T) {
	core, _, _ := newRootCore(t, newTestWindow("main", nil))
	controller := core.ctx.GetWindow()

	var custom WindowEvent
	cancel := controller.OnEvent("app.sync", func(event *WindowEvent) {
		custom = *event
		event.StopPropagation()
	})
	defer cancel.Cancel()
	later := 0
	cancelLater := controller.OnEvent("app.sync", func(*WindowEvent) {
		later++
	})
	defer cancelLater.Cancel()

	if !controller.Emit(WindowEvent{
		Type: "app.sync",
		Data: "done",
	}) {
		t.Fatal("Emit returned false")
	}
	if custom.Data != "done" || custom.Controller != controller || custom.Context != core.ctx {
		t.Fatalf("custom event = %+v", custom)
	}
	if later != 0 {
		t.Fatal("StopPropagation did not stop later listeners")
	}

	cancel.Cancel()
	if !controller.Emit(WindowEvent{Type: "app.sync"}) {
		t.Fatal("second Emit returned false")
	}
	if custom.Data != "done" {
		t.Fatal("removed listener ran")
	}

	closeEvents := 0
	cancelClose := controller.OnCloseRequested(func(event *WindowEvent) {
		closeEvents++
		event.PreventDefault()
	})
	defer cancelClose.Cancel()
	if core.handleCloseRequested() {
		t.Fatal("prevented close request still closed the window")
	}
	if closeEvents != 1 || core.destroyed {
		t.Fatalf("close events = %d destroyed=%v", closeEvents, core.destroyed)
	}
}

func TestWindowControllerClosedEventAndCleanup(t *testing.T) {
	core, _, _ := newRootCore(t, newTestWindow("main", nil))
	controller := core.ctx.GetWindow()
	closed := 0
	controller.OnClosed(func(event *WindowEvent) {
		if event.Type == WindowEventClosed {
			closed++
		}
	})

	core.finish()
	if closed != 1 {
		t.Fatalf("closed events = %d, want 1", closed)
	}
	if controller.Emit(WindowEvent{Type: "late"}) {
		t.Fatal("Emit succeeded after the window was destroyed")
	}
}

func TestWindowEventSubscriptionPauseResumeCancel(t *testing.T) {
	core, _, _ := newRootCore(t, newTestWindow("main", nil))
	controller := core.ctx.GetWindow()
	var calls []string
	first := controller.OnResize(func(*WindowEvent) {
		calls = append(calls, "first")
	})
	second := controller.OnResize(func(*WindowEvent) {
		calls = append(calls, "second")
	})

	if !first.Pause() || first.State() != event.SubscriptionPaused {
		t.Fatalf("first subscription state = %v", first.State())
	}
	core.handleResize(410, 300, 1)
	if len(calls) != 1 || calls[0] != "second" {
		t.Fatalf("paused dispatch = %v", calls)
	}
	calls = nil
	if !first.Resume() || first.State() != event.SubscriptionActive {
		t.Fatalf("resumed state = %v", first.State())
	}
	core.handleResize(420, 310, 1)
	if len(calls) != 2 || calls[0] != "first" || calls[1] != "second" {
		t.Fatalf("resumed dispatch = %v", calls)
	}

	calls = nil
	first.Cancel()
	first.Cancel()
	if first.State() != event.SubscriptionClosed || first.Resume() {
		t.Fatalf("cancelled state = %v", first.State())
	}
	core.handleResize(430, 320, 1)
	if len(calls) != 1 || calls[0] != "second" {
		t.Fatalf("cancelled dispatch = %v", calls)
	}
	second.Cancel()
}

func TestWindowRecreateClosesPreviousGeneration(t *testing.T) {
	core, _, _ := newRootCoreFactory(t, func() Window {
		return newTestWindow("main", nil)
	})
	controller := core.ctx.GetWindow()
	resize := controller.OnResize(func(*WindowEvent) {})

	if !core.requestRecreate() {
		t.Fatal("Recreate was not scheduled")
	}
	if resize.State() != event.SubscriptionClosed {
		t.Fatalf("Recreate subscription state = %v", resize.State())
	}
	if resize.Resume() {
		t.Fatal("Resume succeeded for a closed previous generation")
	}
}

func TestWindowEventListenerPanicDoesNotStopOtherListeners(t *testing.T) {
	core, host, _ := newRootCore(t, newTestWindow("main", nil))
	controller := core.ctx.GetWindow()
	var panics []any
	host.onPanic = func(recovered any) {
		panics = append(panics, recovered)
	}
	first := controller.OnResize(func(*WindowEvent) {
		panic("first")
	})
	secondCalls := 0
	second := controller.OnResize(func(*WindowEvent) {
		secondCalls++
	})
	defer first.Cancel()
	defer second.Cancel()

	core.handleResize(450, 320, 1)
	if len(panics) != 1 || secondCalls != 1 {
		t.Fatalf("panics=%v second calls=%d", panics, secondCalls)
	}
}

func containsWindowEvent(events []WindowEventType, want WindowEventType) bool {
	return countWindowEvent(events, want) > 0
}

func countWindowEvent(events []WindowEventType, want WindowEventType) int {
	count := 0
	for _, event := range events {
		if event == want {
			count++
		}
	}
	return count
}

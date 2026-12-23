package window

import (
	"reflect"
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestLifecycleVisibleFocusTransitions(t *testing.T) {
	log := []string{}
	w := newTestWindow("w", &log)
	root, _, _ := newRootCore(t, w)

	if state := root.life.State(); state != StateActive {
		t.Fatalf("state = %v, want active", state)
	}
	if want := []string{"create", "show", "activate", "focus:true"}; !reflect.DeepEqual(events(log, "w:"), want) {
		t.Fatalf("log = %v, want %v", events(log, "w:"), want)
	}

	// Losing activation deactivates but keeps the window visible/shown.
	root.handleActivate(false)
	if state := root.life.State(); state != StateShown {
		t.Fatalf("after blur state = %v, want shown", state)
	}
	if want := []string{"create", "show", "activate", "focus:true", "focus:false", "deactivate"}; !reflect.DeepEqual(events(log, "w:"), want) {
		t.Fatalf("after blur log = %v", events(log, "w:"))
	}
	root.handleActivate(true)
	if state := root.life.State(); state != StateActive {
		t.Fatalf("after focus state = %v, want active", state)
	}

	// Hiding hides the window; showing activates it again.
	root.native.Hide()
	if state := root.life.State(); state != StateCreated {
		t.Fatalf("after hide state = %v, want created", state)
	}
	root.native.Show()
	if state := root.life.State(); state != StateActive {
		t.Fatalf("after show state = %v, want active", state)
	}
	got := events(log, "w:")
	tail := got[len(got)-3:]
	want := []string{"show", "activate", "focus:true"}
	if !reflect.DeepEqual(tail, want) {
		t.Fatalf("show tail = %v, want %v (full %v)", tail, want, got)
	}
}

func TestLifecycleActivationBeforeVisibility(t *testing.T) {
	log := []string{}
	w := newTestWindow("w", &log)
	root, _, _ := newRootCore(t, w)

	root.handleVisible(false)
	if state := root.life.State(); state != StateCreated {
		t.Fatalf("after hide state = %v, want created", state)
	}
	before := len(events(log, "w:"))

	// A backend may report activation before the visibility event. The core
	// normalizes that to OnShow followed by OnActivate once the window is shown.
	root.handleActivate(true)
	if state := root.life.State(); state != StateCreated {
		t.Fatalf("hidden window state = %v, want created", state)
	}
	root.handleVisible(true)
	if state := root.life.State(); state != StateActive {
		t.Fatalf("after show state = %v, want active", state)
	}
	got := events(log, "w:")[before:]
	if want := []string{"show", "activate", "focus:true"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after activation-before-visibility log = %v, want %v", got, want)
	}
}

func TestLifecycleObserver(t *testing.T) {
	log := []string{}
	w := newTestWindow("w", &log)
	root, _, _ := newRootCore(t, w)

	var observed []LifecycleEvent
	remove := root.life.AddObserver(LifecycleObserverFunc(func(event LifecycleEvent) {
		observed = append(observed, event)
	}))
	// Registering after the window is active replays the path to that state.
	if want := []LifecycleEvent{EventCreate, EventShow, EventActivate}; !reflect.DeepEqual(observed, want) {
		t.Fatalf("replayed = %v, want %v", observed, want)
	}
	remove()
	observed = nil
	root.finish()
	if len(observed) != 0 {
		t.Fatalf("removed observer received %v", observed)
	}
}

func TestContextFindWidgetAndContentView(t *testing.T) {
	log := []string{}
	w := newTestWindow("w", &log)
	w.onCreate = func(ctx *Context, _ *Bundle) {
		tv := view.NewTextView(ctx, "hello")
		tv.SetID(view.ID("answer"))
		ctx.SetContentView(tv)
	}
	root, _, _ := newRootCore(t, w)

	found, ok := w.ctx.FindViewByName[view.TextView]("answer")
	if !ok || found == nil {
		t.Fatalf("FindWidget = %v, %v", found, ok)
	}
	if got, ok := w.ctx.BaseView().FindViewById[view.View]("answer"); !ok || got != found.View {
		t.Fatalf("FindViewById = %v, want %v", got, found.View)
	}
	if w.ctx.BaseView() != found.View {
		t.Fatal("BaseView did not return the content root")
	}
	root.finish()
}

func TestGetContentViewLayoutWithoutNameCreatesEmptyRoot(t *testing.T) {
	for _, tc := range []struct {
		name  string
		names []string
	}{
		{name: "no arguments"},
		{name: "empty name", names: []string{""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := []string{}
			w := newTestWindow("w", &log)
			var content *view.View
			var existing *view.View
			w.onCreate = func(ctx *Context, _ *Bundle) {
				content = ctx.GetContentViewLayout(tc.names...)
				existing = ctx.GetContentViewLayout("does-not-exist")
			}
			root, _, _ := newRootCore(t, w)
			if content == nil {
				t.Fatal("GetContentViewLayout returned nil")
			}
			if _, ok := content.Widget().(*view.FrameLayout); !ok {
				t.Fatalf("empty content root = %T, want *view.FrameLayout", content.Widget())
			}
			if w.ctx.BaseView() != content {
				t.Fatal("empty content root was not installed")
			}
			if existing != content {
				t.Fatal("GetContentViewLayout did not return the existing root")
			}
			root.finish()
		})
	}
}

func TestFinishDuringOnCreate(t *testing.T) {
	log := []string{}
	w := newTestWindow("w", &log)
	w.onCreate = func(ctx *Context, _ *Bundle) { ctx.Finish() }
	root, host, backend := newRootCore(t, w)

	if !root.destroyed {
		t.Fatal("finish during OnCreate did not destroy the window")
	}
	if !host.closing {
		t.Fatal("closing the root did not mark the host closing")
	}
	if !backend.quit {
		t.Fatal("closing the root did not quit the backend")
	}
	if want := []string{"create", "destroy"}; !reflect.DeepEqual(events(log, "w:"), want) {
		t.Fatalf("log = %v, want %v", events(log, "w:"), want)
	}
}

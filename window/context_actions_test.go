package window

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestWindowViewActionRegistry(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("parent", nil))
	calls := 0
	err := root.ctx.BindViewAction("save", func(ctx view.Context, event *view.Event) {
		if ctx != root.ctx || event == nil || event.Type != view.EventClick {
			t.Fatalf("action context/event = %T/%v", ctx, event)
		}
		calls++
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := root.ctx.BindViewAction("save", func(view.Context, *view.Event) {}); err == nil {
		t.Fatal("duplicate action registration succeeded")
	}
	action, ok := root.ctx.ResolveViewAction("save")
	if !ok {
		t.Fatal("registered action was not resolved")
	}
	action(root.ctx, &view.Event{Type: view.EventClick})
	if calls != 1 {
		t.Fatalf("action calls = %d, want 1", calls)
	}
	root.ctx.releaseViewActions()
	if _, ok := root.ctx.ResolveViewAction("save"); ok {
		t.Fatal("released action remained registered")
	}
}

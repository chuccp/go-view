//go:build windows

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type navSmokeRoot struct {
	ctx      *Context
	opened   bool
	result   bool
	finished bool
}

func (w *navSmokeRoot) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.AddView(view.NewTextView(ctx, "parent"))
	ctx.SetContentView(root)
}

func (w *navSmokeRoot) OnActivate() {
	if w.opened || w.finished {
		return
	}
	w.opened = true
	ctx := w.ctx
	time.AfterFunc(100*time.Millisecond, func() {
		childIntent := NewIntent(func() Window { return &navSmokeChild{} })
		ctx.StartWindowForResult(childIntent, func(result *Result) {
			w.result = result.Code == ResultOK
			if item, ok := result.Data.GetString("item"); !ok || item != "picked" {
				w.result = false
			}
			time.AfterFunc(150*time.Millisecond, func() {
				w.finished = true
				ctx.Finish()
			})
		}, WithHideParent(true))
	})
}

type navSmokeChild struct {
	ctx *Context
}

func (w *navSmokeChild) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.AddView(view.NewTextView(ctx, "child"))
	ctx.SetContentView(root)
}

func (w *navSmokeChild) OnActivate() {
	time.AfterFunc(150*time.Millisecond, func() {
		data := NewIntent(nil)
		data.PutString("item", "picked")
		w.ctx.SetResult(ResultOK, data)
		w.ctx.Finish()
	})
}

// TestWin32NavigationSmoke opens a child window with HideParent, returns a
// Result and closes the application. It is opt-in for interactive desktops.
func TestWin32NavigationSmoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_NAV_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_NAV_SMOKE=1 to open real windows")
	}
	root := &navSmokeRoot{}
	err := New(
		WithTitle("go-view navigation smoke"),
		WithSize(360, 220),
		WithRootWindow(func() Window { return root }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !root.opened {
		t.Fatal("root never opened a child")
	}
	if !root.result {
		t.Fatal("child Result was not delivered correctly")
	}
	if !root.finished {
		t.Fatal("root did not finish")
	}
}

//go:build windows

package goview

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type transparentSmokeWindow struct {
	ctx   *Context
	ready bool
	once  sync.Once
}

func (w *transparentSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	ctx.GetWindow().SetAlwaysOnTop(true)
	root := view.NewFrameLayout(ctx)
	dot := view.NewView(ctx)
	dot.SetBackgroundColor(view.RGB(255, 128, 64))
	root.AddView(dot, view.LayoutParams{Width: 80, Height: 80, Gravity: view.GravityCenter})
	ctx.SetContentView(root)
	time.AfterFunc(25*time.Millisecond, w.startProbe)
}

func (w *transparentSmokeWindow) OnActivate() {
	w.startProbe()
}

func (w *transparentSmokeWindow) startProbe() {
	w.once.Do(func() {
		deadline := time.Now().Add(4 * time.Second)
		var poll func()
		poll = func() {
			info := w.ctx.GetWindow().RendererInfo()
			if strings.Contains(info.Backend, "layered") ||
				strings.Contains(info.Backend, "D3D11") {
				w.ready = true
				w.ctx.GetWindow().SetOpacity(0.8)
				w.ctx.GetWindow().SetOpacity(1)
				time.AfterFunc(150*time.Millisecond, w.ctx.Finish)
				return
			}
			if time.Now().After(deadline) {
				w.ctx.Finish()
				return
			}
			time.AfterFunc(25*time.Millisecond, poll)
		}
		time.AfterFunc(25*time.Millisecond, poll)
	})
}

// TestWin32TransparentSmoke opens a real per-pixel-alpha window. It is opt-in
// because it needs an interactive desktop.
func TestWin32TransparentSmoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_TRANSPARENT_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_TRANSPARENT_SMOKE=1 to open a transparent window")
	}
	w := &transparentSmokeWindow{}
	err := New(
		WithTitle("go-view transparent smoke"),
		WithSize(240, 240),
		WithResizable(false),
		WithTitleBar(TitleBarFrameless),
		WithTransparent(true),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.ready {
		t.Fatal("transparent layered renderer did not initialize")
	}
}

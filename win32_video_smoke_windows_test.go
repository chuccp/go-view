//go:build windows

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/media"
	"github.com/chuccp/go-view/view"
)

type videoSmokeWindow struct {
	ctx     *Context
	player  *media.VideoPlayer
	surface *view.SurfaceView
	source  string
	ready   bool
	err     error
}

func (w *videoSmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewFrameLayout(ctx)
	w.surface = view.NewSurfaceView(ctx)
	root.AddView(w.surface, view.LayoutParams{
		Width:  view.MatchParent,
		Height: view.MatchParent,
	})
	w.player = media.NewVideoPlayer(ctx)
	if err := w.player.BindSurface(w.surface); err != nil {
		w.err = err
	}
	if w.source != "" {
		if err := w.player.Play(w.source); err != nil {
			w.err = err
		}
	}
	ctx.SetContentView(root)
}

func (w *videoSmokeWindow) OnActivate() {
	time.AfterFunc(800*time.Millisecond, func() {
		w.ready = w.err == nil && w.surface.HasSurfaceHandler() && w.player.Ready()
		w.ctx.Finish()
	})
}

func TestWin32NativeVideoSmoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_VIDEO_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_VIDEO_SMOKE=1 to open the native video surface")
	}
	w := &videoSmokeWindow{source: os.Getenv("GOUI_VIDEO_SMOKE_FILE")}
	err := New(
		WithTitle("go-view native video smoke"),
		WithSize(480, 320),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.ready {
		t.Fatal("native video surface did not become ready")
	}
}

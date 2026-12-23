//go:build windows

package goview

import (
	"os"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type webView2SmokeWindow struct {
	ctx      *Context
	web      *view.WebView
	attached bool
	ready    bool
}

func (w *webView2SmokeWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	root := view.NewFrameLayout(ctx)
	root.SetPadding(12, 12, 12, 12)
	w.web = view.NewWebView(ctx)
	w.web.SetSize(360, 200)
	w.web.LoadHTML(`<!doctype html><html><head><meta charset="utf-8">
<style>body{margin:0;font:16px sans-serif;background:#fff;color:#111;padding:12px}</style>
</head><body>go-view WebView2 smoke</body></html>`)
	root.AddView(w.web)
	ctx.SetContentView(root)
}

func (w *webView2SmokeWindow) OnActivate() {
	deadline := time.Now().Add(4 * time.Second)
	var poll func()
	poll = func() {
		w.attached = w.web.Attached()
		if w.web.Ready() || time.Now().After(deadline) {
			w.ready = w.web.Ready()
			if w.ready {
				w.web.LoadURL("about:blank")
			}
			hold := os.Getenv("GOUI_WIN32_WEBVIEW_SMOKE_HOLD")
			if hold == "" {
				hold = "200ms"
			}
			if duration, err := time.ParseDuration(hold); err == nil {
				time.AfterFunc(duration, w.ctx.Finish)
				return
			}
			w.ctx.Finish()
			return
		}
		time.AfterFunc(50*time.Millisecond, poll)
	}
	time.AfterFunc(50*time.Millisecond, poll)
}

// TestWin32WebViewSmoke opens a real window with a WebView2 child. It is
// opt-in because it needs an interactive desktop and the WebView2 Runtime.
func TestWin32WebViewSmoke(t *testing.T) {
	if os.Getenv("GOUI_WIN32_WEBVIEW_SMOKE") == "" {
		t.Skip("set GOUI_WIN32_WEBVIEW_SMOKE=1 to open a real WebView2")
	}
	w := &webView2SmokeWindow{}
	err := New(
		WithTitle("go-view WebView2 smoke"),
		WithSize(420, 280),
		WithRootWindow(func() Window { return w }),
	).Run()
	if err != nil {
		t.Fatal(err)
	}
	if !w.attached {
		t.Fatal("WebView2 did not attach")
	}
	if !w.ready {
		t.Fatal("WebView2 controller did not become ready")
	}
}

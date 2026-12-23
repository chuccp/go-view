package view

import (
	"maps"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type nativeViewTestContext struct {
	*testContext
	bridge *fakeNativeViewHost
}

func (c *nativeViewTestContext) NativeViewHost() NativeViewHost {
	if c == nil {
		return nil
	}
	return c.bridge
}

type fakeNativeViewHost struct {
	attaches int
	updates  int
	detaches int
	id       uint64
	kind     string
	props    NativeViewProps
	rect     Rect
	visible  bool
}

func (h *fakeNativeViewHost) AttachNativeView(
	id uint64,
	kind string,
	props NativeViewProps,
) bool {
	h.attaches++
	h.id = id
	h.kind = kind
	h.props = cloneNativeProps(props)
	return true
}

func (h *fakeNativeViewHost) UpdateNativeView(
	id uint64,
	kind string,
	props NativeViewProps,
	rect Rect,
	visible bool,
) bool {
	h.updates++
	h.id = id
	h.kind = kind
	h.props = cloneNativeProps(props)
	h.rect = rect
	h.visible = visible
	return true
}

func (h *fakeNativeViewHost) DetachNativeView(id uint64) {
	h.detaches++
	h.id = id
}

func (h *fakeNativeViewHost) NativeViewReady(uint64) bool { return true }

func cloneNativeProps(props NativeViewProps) NativeViewProps {
	clone := maps.Clone(props)
	if clone == nil {
		clone = make(NativeViewProps)
	}
	return clone
}

func TestWebViewNativeLifecycle(t *testing.T) {
	ctx := &nativeViewTestContext{
		testContext: &testContext{},
		bridge:      &fakeNativeViewHost{},
	}
	root, _ := newTestRoot(ctx, 300, 200)
	frame := NewFrameLayout(ctx)
	web := NewWebView(ctx)
	web.SetSize(240, 160)
	frame.AddView(web)
	root.SetContent(frame)
	root.Process()

	if ctx.bridge.attaches != 1 || !web.Attached() || !web.Ready() {
		t.Fatalf("attach count = %d, attached = %v, ready = %v",
			ctx.bridge.attaches, web.Attached(), web.Ready())
	}
	if ctx.bridge.id == 0 || ctx.bridge.kind != "webview" {
		t.Fatalf("native identity = id %d kind %q", ctx.bridge.id, ctx.bridge.kind)
	}

	if ctx.bridge.rect.Width() != 240 || ctx.bridge.rect.Height() != 160 {
		t.Fatalf("native rect = %+v", ctx.bridge.rect)
	}
	if !ctx.bridge.visible {
		t.Fatal("native view was not visible after layout")
	}

	web.LoadURL("https://example.com")
	root.Process()
	if got := ctx.bridge.props["url"]; got != "https://example.com" {
		t.Fatalf("url = %v", got)
	}

	file := filepath.Join(t.TempDir(), "page.html")
	web.LoadFile(file)
	root.Process()
	if got, _ := ctx.bridge.props["url"].(string); !strings.HasPrefix(got, "file://") || !strings.Contains(got, "page.html") {
		t.Fatalf("local file url = %v", ctx.bridge.props["url"])
	}
	web.SetUserAgent("go-view-test")
	root.Process()
	if got := ctx.bridge.props["user_agent"]; got != "go-view-test" {
		t.Fatalf("user agent = %v", got)
	}
	revision := ctx.bridge.props["_revision"]
	root.Process()
	if ctx.bridge.props["_revision"] != revision {
		t.Fatalf("paint changed command revision: before=%v after=%v",
			revision, ctx.bridge.props["_revision"])
	}

	web.Reload()
	root.Process()
	reloaded := ctx.bridge.props["_revision"]
	if reloaded == revision {
		t.Fatal("Reload did not issue a new revision")
	}

	web.SetVisibility(Invisible)
	root.Process()
	if ctx.bridge.visible {
		t.Fatal("native view stayed visible after Invisible")
	}
	web.SetVisibility(Visible)
	root.Process()
	if !ctx.bridge.visible {
		t.Fatal("native view did not reappear after Visible")
	}

	web.OnWindowVisibilityChanged(web.View, false)
	root.Process()
	if ctx.bridge.visible {
		t.Fatal("native view stayed visible after window hide")
	}
	web.OnWindowVisibilityChanged(web.View, true)
	root.Process()
	if !ctx.bridge.visible {
		t.Fatal("native view did not reappear after window show")
	}

	root.SetContent(nil)
	if ctx.bridge.detaches != 1 || web.Attached() {
		t.Fatalf("detach count = %d, attached = %v", ctx.bridge.detaches, web.Attached())
	}
	root.Process()
	if ctx.bridge.updates == 0 {
		t.Fatal("native frames were never synchronized")
	}
}

func TestNativeViewClipsToAncestorAndOverlay(t *testing.T) {
	ctx := &nativeViewTestContext{
		testContext: &testContext{},
		bridge:      &fakeNativeViewHost{},
	}
	root, canvas := newTestRoot(ctx, 200, 100)
	frame := NewFrameLayout(ctx)
	web := NewWebView(ctx)
	web.SetSize(300, 60)
	frame.AddView(web)
	root.SetContent(frame)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	if ctx.bridge.rect.Width() != 200 {
		t.Fatalf("clipped native width = %v, want 200", ctx.bridge.rect.Width())
	}

	root.ShowOverlay(NewTextView(ctx, "modal"))
	host.Paint(canvas)
	if ctx.bridge.visible {
		t.Fatal("native view remained above modal overlay")
	}
	root.DismissOverlay()
	host.Paint(canvas)
	if !ctx.bridge.visible {
		t.Fatal("native view did not return after dismiss")
	}
}

func TestWebViewWindowsFileURL(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path forms")
	}
	if got := fileURL(`C:\tmp\demo.html`); got != "file:///C:/tmp/demo.html" {
		t.Fatalf("fileURL = %q", got)
	}
}

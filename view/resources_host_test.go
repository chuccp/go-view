package view

import (
	"context"
	"testing"
	"time"
)

type resourceHostContext struct {
	res         *Resources
	cursor      CursorShape
	drags       int
	minimized   int
	maximized   int
	closed      int
	button      WindowButtonState
	announced   string
	priority    AccessibilityAnnouncementPriority
	attachedID  uint64
	updatedID   uint64
	detachedID  uint64
	readyID     uint64
	ready       bool
	attachCalls int
	updateCalls int
}

func (c *resourceHostContext) Theme() *Theme         { return LightTheme() }
func (c *resourceHostContext) Density() float32      { return 1 }
func (c *resourceHostContext) Resources() *Resources { return c.res }
func (c *resourceHostContext) Deadline() (time.Time, bool) {
	return context.Background().Deadline()
}
func (c *resourceHostContext) Done() <-chan struct{} { return context.Background().Done() }
func (c *resourceHostContext) Err() error            { return context.Background().Err() }
func (c *resourceHostContext) Value(key any) any     { return context.Background().Value(key) }
func (c *resourceHostContext) IsUIThread() bool      { return true }

func (c *resourceHostContext) SetCursor(shape CursorShape) { c.cursor = shape }

func (c *resourceHostContext) BeginDrag() { c.drags++ }

func (c *resourceHostContext) MinimizeWindow()       { c.minimized++ }
func (c *resourceHostContext) ToggleWindowMaximize() { c.maximized++ }
func (c *resourceHostContext) CloseWindow()          { c.closed++ }
func (c *resourceHostContext) WindowButtonState() WindowButtonState {
	return c.button
}

func (c *resourceHostContext) Announce(
	text string,
	priority AccessibilityAnnouncementPriority,
) bool {
	c.announced = text
	c.priority = priority
	return true
}

func (c *resourceHostContext) NativeViewHost() NativeViewHost { return c }

func (c *resourceHostContext) AttachNativeView(
	id uint64,
	kind string,
	props NativeViewProps,
) bool {
	c.attachCalls++
	c.attachedID = id
	return props != nil && kind != ""
}

func (c *resourceHostContext) UpdateNativeView(
	id uint64,
	kind string,
	props NativeViewProps,
	rect Rect,
	visible bool,
) bool {
	c.updateCalls++
	c.updatedID = id
	return visible
}

func (c *resourceHostContext) DetachNativeView(id uint64) { c.detachedID = id }

func (c *resourceHostContext) NativeViewReady(id uint64) bool {
	c.readyID = id
	return c.ready
}

func TestResourceContextForwardsAllOptionalHosts(t *testing.T) {
	base := &resourceHostContext{button: WindowButtonMaximized, ready: true}
	ctx := resourceContextFor(base, &Resources{})

	windowHost := ctx.(WindowHostProvider).WindowHost()
	if windowHost == nil {
		t.Fatal("WindowHost was not forwarded")
	}
	windowHost.SetCursor(CursorPointer)
	windowHost.BeginDrag()
	controls := windowHost
	controls.MinimizeWindow()
	controls.ToggleWindowMaximize()
	controls.CloseWindow()
	if controls.WindowButtonState() != WindowButtonMaximized {
		t.Fatal("WindowButtonState was not forwarded")
	}
	if !ctx.(AccessibilityAnnouncer).Announce("ready", AccessibilityAnnouncementAssertive) {
		t.Fatal("Announce was not forwarded")
	}
	host := ctx.(NativeViewHostProvider).NativeViewHost()
	if host == nil {
		t.Fatal("native view host was not forwarded")
	}
	if !host.AttachNativeView(7, "webview", NativeViewProps{"url": "https://example.com"}) {
		t.Fatal("AttachNativeView was not forwarded")
	}
	if !host.UpdateNativeView(7, "webview", nil, Rect{Right: 10}, true) {
		t.Fatal("UpdateNativeView was not forwarded")
	}
	host.DetachNativeView(7)
	if !host.NativeViewReady(7) {
		t.Fatal("NativeViewReady was not forwarded")
	}

	if base.cursor != CursorPointer || base.drags != 1 {
		t.Fatalf("cursor/drag = %v/%d", base.cursor, base.drags)
	}
	if base.minimized != 1 || base.maximized != 1 || base.closed != 1 {
		t.Fatalf("window controls = %d/%d/%d", base.minimized, base.maximized, base.closed)
	}
	if base.announced != "ready" || base.priority != AccessibilityAnnouncementAssertive {
		t.Fatalf("announcement = %q/%v", base.announced, base.priority)
	}
	if base.attachCalls != 1 || base.updateCalls != 1 || base.attachedID != 7 ||
		base.updatedID != 7 || base.detachedID != 7 || base.readyID != 7 {
		t.Fatalf("native bridge = attach:%d update:%d ids:%d/%d/%d/%d",
			base.attachCalls, base.updateCalls, base.attachedID, base.updatedID,
			base.detachedID, base.readyID)
	}
}

func TestResourceContextOptionalHostFallbacks(t *testing.T) {
	ctx := resourceContextFor(baseContext{}, &Resources{})
	if ctx.(AccessibilityAnnouncer).Announce("x", AccessibilityAnnouncementPolite) {
		t.Fatal("Announce fallback reported success")
	}
	if host := ctx.(NativeViewHostProvider).NativeViewHost(); host != nil {
		t.Fatal("NativeViewHost fallback should be nil")
	}
	if windowHost := ctx.(WindowHostProvider).WindowHost(); windowHost != nil {
		t.Fatal("WindowHost fallback should be nil")
	}
}

package window

import (
	"image"

	"github.com/chuccp/go-view/internal/system"
	mediaSurface "github.com/chuccp/go-view/media/surface"
	"github.com/chuccp/go-view/view"
)

func (c *windowCore) Resize(width, height, density float32) {
	c.handleResize(width, height, density)
}

// SystemThemeChanged is called when the OS light/dark preference changes.
func (c *windowCore) SystemThemeChanged(dark bool) {
	c.handleSystemThemeChanged(dark)
}

// Visible is called when the native window is shown, hidden or minimized.
func (c *windowCore) Visible(visible bool) { c.handleVisible(visible) }

// Activate is called when the native window gains or loses activation.
func (c *windowCore) Activate(active bool) { c.handleActivate(active) }

// Paint draws the current view tree into canvas.
func (c *windowCore) Paint(canvas view.Canvas) { c.paint(canvas) }

// BuildFrame records the latest immutable display list for an async renderer.
func (c *windowCore) BuildFrame(canvas view.Canvas) *view.FrameScene {
	if c == nil || c.destroyed || c.host == nil {
		return nil
	}
	c.flushUIState()
	scene := c.host.BuildFrame(canvas)
	c.finishPaint()
	return scene
}

// RequestFullRedraw marks the entire tree dirty after renderer recovery.
func (c *windowCore) RequestFullRedraw() {
	if c == nil || c.destroyed || c.host == nil {
		return
	}
	c.host.Invalidate()
	if c.native != nil {
		c.native.Invalidate()
	}
}

// NeedsPaint reports whether the retained view tree changed since the last
// successful paint.
func (c *windowCore) NeedsPaint() bool {
	return c == nil || c.host == nil || c.host.NeedsPaint()
}

// DisplayFrame runs callbacks queued for one display refresh.
func (c *windowCore) DisplayFrame() bool {
	if c == nil || c.destroyed || c.host == nil {
		return false
	}
	ran := c.host.RunFrame()
	if !c.host.NeedsFrame() && !c.host.NeedsPaint() {
		c.setAnimationActive(false)
	}
	return ran
}

// LastPaintTiming reports retained layout and draw durations.
func (c *windowCore) LastPaintTiming() system.PaintTiming {
	if c == nil || c.host == nil {
		return system.PaintTiming{}
	}
	timing := c.host.LastPaintTiming()
	return system.PaintTiming{Layout: timing.Layout, Draw: timing.Draw, Total: timing.Total}
}

// LastFrameTelemetry reports retained pipeline stage and cache counters.
func (c *windowCore) LastFrameTelemetry() view.FrameTelemetry {
	if c == nil || c.host == nil {
		return view.FrameTelemetry{}
	}
	return c.host.LastFrameTelemetry()
}

// MouseMove routes a pointer move.
func (c *windowCore) MouseMove(x, y float32) { c.mouseMove(x, y) }

// MouseLeave clears hover state.
func (c *windowCore) MouseLeave() { c.mouseLeave() }

// MouseDown routes a button press.
func (c *windowCore) MouseDown(x, y float32, button view.MouseButton) {
	c.mouseDown(x, y, button)
}

// MouseUp routes a button release.
func (c *windowCore) MouseUp(x, y float32, button view.MouseButton) {
	c.mouseUp(x, y, button)
}

// MouseWheel routes a wheel event.
func (c *windowCore) MouseWheel(x, y, deltaX, deltaY float32) {
	c.mouseWheel(x, y, deltaX, deltaY)
}

// TextInput routes committed text (including IME results) to the focused view.
func (c *windowCore) TextInput(r rune) { c.textInput(r) }

// TextInputString routes a committed IME result as one textinput event.
func (c *windowCore) TextInputString(text string) {
	if c.canInput() {
		c.host.TextInputString(text)
	}
}

// Composition routes an IME composition update to the focused view.
func (c *windowCore) Composition(text string, cursor int) {
	if c.canInput() {
		c.host.Composition(text, cursor)
	}
}

// CaretRect reports the focused text caret in window DIPs for IME placement.
func (c *windowCore) CaretRect() (x, y, width, height float32, ok bool) {
	if c == nil || c.host == nil {
		return 0, 0, 0, 0, false
	}
	r, ok := c.host.CaretRect()
	if !ok {
		return 0, 0, 0, 0, false
	}
	return r.Left, r.Top, r.Width(), r.Height(), true
}

// AccessibilityTree returns the current platform-neutral semantic tree.
func (c *windowCore) AccessibilityTree() []view.AccessibilityNode {
	if c == nil || c.host == nil {
		return nil
	}
	return c.host.AccessibilityTree()
}

// PerformAccessibilityAction invokes press or focus on a semantic node.
func (c *windowCore) PerformAccessibilityAction(id uint64, action string) bool {
	if c == nil || c.host == nil {
		return false
	}
	return c.host.PerformAccessibilityAction(id, action)
}

func (c *windowCore) attachNativeView(id uint64, kind string, props map[string]any) bool {
	backend, ok := c.native.(system.NativeViewBackend)
	if !ok {
		return false
	}
	return backend.AttachNativeView(id, kind, props)
}

func (c *windowCore) updateNativeView(id uint64, kind string, props map[string]any, rect view.Rect, visible bool) bool {
	backend, ok := c.native.(system.NativeViewBackend)
	if !ok {
		return false
	}
	return backend.UpdateNativeView(id, kind, props, rect, visible)
}

func (c *windowCore) detachNativeView(id uint64) {
	if backend, ok := c.native.(system.NativeViewBackend); ok {
		backend.DetachNativeView(id)
	}
}

func (c *windowCore) nativeViewReady(id uint64) bool {
	if backend, ok := c.native.(system.NativeViewStatusBackend); ok {
		return backend.NativeViewReady(id)
	}
	return false
}

func (c *windowCore) nativeMediaStatus(id uint64) (mediaSurface.Status, bool) {
	if backend, ok := c.native.(system.NativeVideoStatusBackend); ok {
		status, ok := backend.NativeVideoStatus(id)
		return mediaSurface.Status{
			Position: status.Position,
			Duration: status.Duration,
			State:    status.State,
			Rate:     status.Rate,
			Width:    status.Width,
			Height:   status.Height,
		}, ok
	}
	return mediaSurface.Status{}, false
}

func (c *windowCore) captureMedia(id uint64) (*image.RGBA, error) {
	if backend, ok := c.native.(system.NativeMediaCaptureBackend); ok {
		return backend.CaptureMedia(id)
	}
	return nil, ErrCaptureUnsupported
}

// DragEnter routes a native drag-enter event into the View tree.
func (c *windowCore) DragEnter(data system.ClipboardData, x, y float32) bool {
	if c == nil || c.destroyed || c.host == nil {
		return false
	}
	return c.host.DragEnter(toUITransferData(data), x, y)
}

// DragOver routes a native drag-over event into the View tree.
func (c *windowCore) DragOver(data system.ClipboardData, x, y float32) bool {
	if c == nil || c.destroyed || c.host == nil {
		return false
	}
	return c.host.DragOver(toUITransferData(data), x, y)
}

// DragLeave ends the active native drag.
func (c *windowCore) DragLeave() {
	if c != nil && !c.destroyed && c.host != nil {
		c.host.DragLeave()
	}
}

// Drop routes a native drop into the View tree.
func (c *windowCore) Drop(data system.ClipboardData, x, y float32) bool {
	if c == nil || c.destroyed || c.host == nil {
		return false
	}
	return c.host.Drop(toUITransferData(data), x, y)
}

func toUITransferData(data system.ClipboardData) view.TransferData {
	out := view.TransferData{
		Items: make([]view.TransferItem, 0, len(data.Items)),
		Files: append([]string(nil), data.Files...),
	}
	for _, item := range data.Items {
		out.Items = append(out.Items, view.TransferItem{
			MIME: item.MIME,
			Data: append([]byte(nil), item.Data...),
		})
	}
	return out
}

// KeyDown routes a key press.
func (c *windowCore) KeyDown(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	c.keyDown(code, r, shift, ctrl, alt)
}

// KeyUp routes a key release.
func (c *windowCore) KeyUp(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	c.keyUp(code, r, shift, ctrl, alt)
}

// CloseRequested lets the Window veto a title-bar close.
func (c *windowCore) CloseRequested() bool { return c.handleCloseRequested() }

// NativeDestroyed handles a window destroyed by the OS.
func (c *windowCore) NativeDestroyed() { c.handleNativeDestroyed() }

// ReportPanic forwards a backend callback panic to the configured handler.
func (c *windowCore) ReportPanic(recovered any) {
	if c != nil && c.appHost != nil {
		c.appHost.reportPanic(recovered)
	}
}

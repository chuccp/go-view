package headless

import (
	"image"
	"sync"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

type Window struct {
	mu        sync.Mutex
	host      system.Host
	width     float32
	height    float32
	density   float32
	title     string
	x, y      int
	resizable bool
	visible   bool
	active    bool
	destroyed bool
	wake      bool
	paint     bool
	frame     *image.RGBA
	fonts     []string
}

func (w *Window) takeWork() (wake, paint, destroyed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	wake, paint = w.wake, w.paint
	w.wake, w.paint = false, false
	return wake, paint, w.destroyed
}

func (w *Window) isDestroyed() bool {
	if w == nil {
		return true
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.destroyed
}

func (w *Window) work(wake, paint bool) {
	if w == nil {
		return
	}
	w.mu.Lock()
	if !w.destroyed {
		w.wake = w.wake || wake
		w.paint = w.paint || paint
	}
	w.mu.Unlock()
}

func (w *Window) paintSize() (int, int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return max(1, int(w.width+0.5)), max(1, int(w.height+0.5))
}

func (w *Window) setFrame(frame *image.RGBA) {
	w.mu.Lock()
	w.frame = frame
	w.mu.Unlock()
}

func (w *Window) frameImage() *image.RGBA {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.frame
}

func (w *Window) beginVisible(active bool) bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.destroyed {
		return false
	}
	w.visible = true
	w.active = active
	return true
}

// Quit marks the virtual application as quitting.
func (w *Window) Show() {
	if !w.beginVisible(true) {
		return
	}
	w.host.Visible(true)
	w.host.Activate(true)
	w.Invalidate()
}

// ShowInactive shows the virtual window without activating it.
func (w *Window) ShowInactive() {
	if !w.beginVisible(false) {
		return
	}
	w.host.Visible(true)
	w.Invalidate()
}

// Hide makes the virtual window invisible.
func (w *Window) Hide() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.destroyed {
		w.mu.Unlock()
		return
	}
	w.visible = false
	w.active = false
	w.mu.Unlock()
	w.host.Visible(false)
}

// Focus activates the virtual window.
func (w *Window) Focus() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.destroyed {
		w.mu.Unlock()
		return
	}
	w.active = true
	w.mu.Unlock()
	w.host.Activate(true)
}

func (w *Window) isActive() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.destroyed && w.visible && w.active
}

func (w *Window) dispatchInput(fn func(system.Host)) {
	if w == nil || fn == nil {
		return
	}
	w.mu.Lock()
	if w.destroyed || w.host == nil {
		w.mu.Unlock()
		return
	}
	host := w.host
	w.mu.Unlock()
	fn(host)
	w.work(true, true)
}

// MouseMove injects a pointer move at window DIP coordinates.
func (w *Window) MouseMove(x, y float32) {
	w.dispatchInput(func(h system.Host) { h.MouseMove(x, y) })
}

// MouseLeave injects a pointer leave.
func (w *Window) MouseLeave() {
	w.dispatchInput(func(h system.Host) { h.MouseLeave() })
}

// MouseDown injects a pointer press at window DIP coordinates.
func (w *Window) MouseDown(x, y float32, button view.MouseButton) {
	w.dispatchInput(func(h system.Host) { h.MouseDown(x, y, button) })
}

// MouseUp injects a pointer release at window DIP coordinates.
func (w *Window) MouseUp(x, y float32, button view.MouseButton) {
	w.dispatchInput(func(h system.Host) { h.MouseUp(x, y, button) })
}

// MouseWheel injects a wheel event at window DIP coordinates.
func (w *Window) MouseWheel(x, y, deltaX, deltaY float32) {
	w.dispatchInput(func(h system.Host) { h.MouseWheel(x, y, deltaX, deltaY) })
}

// TextInput injects committed text, as an IME or keyboard would.
func (w *Window) TextInput(text string) {
	if text == "" {
		return
	}
	w.dispatchInput(func(h system.Host) { h.TextInputString(text) })
}

// Composition injects an IME composition update; an empty text ends it.
func (w *Window) Composition(text string, cursor int) {
	w.dispatchInput(func(h system.Host) { h.Composition(text, cursor) })
}

// KeyDown injects a key press.
func (w *Window) KeyDown(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	w.dispatchInput(func(h system.Host) { h.KeyDown(code, r, shift, ctrl, alt) })
}

// KeyUp injects a key release.
func (w *Window) KeyUp(code view.KeyCode, r rune, shift, ctrl, alt bool) {
	w.dispatchInput(func(h system.Host) { h.KeyUp(code, r, shift, ctrl, alt) })
}

func (w *Window) dragDrop(fn func(system.DragDropHost) bool) bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	if w.destroyed || w.host == nil {
		w.mu.Unlock()
		return false
	}
	host := w.host
	w.mu.Unlock()
	drag, ok := host.(system.DragDropHost)
	if !ok {
		return false
	}
	result := fn(drag)
	w.work(true, true)
	return result
}

// DragEnter injects a native file drag entering at window DIP coordinates.
func (w *Window) DragEnter(paths []string, x, y float32) bool {
	data := system.ClipboardData{Files: append([]string(nil), paths...)}
	return w.dragDrop(func(h system.DragDropHost) bool { return h.DragEnter(data, x, y) })
}

// DragOver injects a native file drag moving at window DIP coordinates.
func (w *Window) DragOver(paths []string, x, y float32) bool {
	data := system.ClipboardData{Files: append([]string(nil), paths...)}
	return w.dragDrop(func(h system.DragDropHost) bool { return h.DragOver(data, x, y) })
}

// DragLeave ends an injected native drag.
func (w *Window) DragLeave() {
	w.dragDrop(func(h system.DragDropHost) bool {
		h.DragLeave()
		return true
	})
}

// Drop injects a native file drop at window DIP coordinates.
func (w *Window) Drop(paths []string, x, y float32) bool {
	data := system.ClipboardData{Files: append([]string(nil), paths...)}
	return w.dragDrop(func(h system.DragDropHost) bool { return h.Drop(data, x, y) })
}

// RendererInfo identifies the software headless renderer.
func (w *Window) RendererInfo() system.RendererInfo {
	return system.RendererInfo{Backend: "Headless", Accelerated: false}
}

// SetTitle changes the virtual title.
func (w *Window) SetTitle(title string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	if !w.destroyed {
		w.title = title
	}
	w.mu.Unlock()
}

// SetSize changes the virtual DIP client size.
func (w *Window) SetSize(width, height int) {
	if w == nil || width <= 0 || height <= 0 {
		return
	}
	w.mu.Lock()
	if w.destroyed {
		w.mu.Unlock()
		return
	}
	w.width, w.height = float32(width), float32(height)
	density := w.density
	w.mu.Unlock()
	w.host.Resize(float32(width), float32(height), density)
}

// SetPosition records the virtual top-left position.
func (w *Window) SetPosition(x, y int) {
	if w == nil {
		return
	}
	w.mu.Lock()
	if !w.destroyed {
		w.x, w.y = x, y
	}
	w.mu.Unlock()
}

// Invalidate queues a layout/draw pass through the no-op headless canvas.
func (w *Window) Invalidate() {
	w.work(false, true)
}

// Wake queues posted callbacks and a repaint. It is safe to call from any
// goroutine; the callbacks run later from Backend.Run.
func (w *Window) Wake() {
	w.work(true, true)
}

// Destroy marks the virtual window destroyed.
func (w *Window) Destroy() {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.destroyed = true
	w.visible = false
	w.active = false
	w.wake = false
	w.paint = false
	w.mu.Unlock()
}

// Metrics returns the virtual DIP size and density.
func (w *Window) Metrics() (width, height, density float32) {
	if w == nil {
		return 0, 0, 1
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.destroyed {
		return 0, 0, 1
	}
	density = w.density
	if density <= 0 {
		density = 1
	}
	return w.width, w.height, density
}

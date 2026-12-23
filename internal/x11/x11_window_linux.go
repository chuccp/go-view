//go:build linux

package x11

import (
	"image"
	"runtime"
	"unsafe"

	"github.com/chuccp/go-view/internal/softcanvas"
)

func (w *x11Window) Show() {
	w.visible = true
	xMapRaised(w.backend.display, w.xid)
	xFlush(w.backend.display)
	w.host.Visible(true)
	w.Focus()
	w.Invalidate()
}

// ShowInactive maps the window without moving the input focus.
func (w *x11Window) ShowInactive() {
	if w == nil || w.backend == nil || w.xid == 0 {
		return
	}
	w.visible = true
	xMapRaised(w.backend.display, w.xid)
	xFlush(w.backend.display)
	w.host.Visible(true)
	w.Invalidate()
}

func (w *x11Window) Hide() {
	w.visible = false
	xUnmapWindow(w.backend.display, w.xid)
	xFlush(w.backend.display)
	w.host.Visible(false)
}

func (w *x11Window) Focus() {
	if w == nil || w.backend == nil || w.xid == 0 {
		return
	}
	xSetInputFocus(w.backend.display, w.xid, 2, 0)
	xFlush(w.backend.display)
	w.active = true
	w.host.Activate(true)
}

func (w *x11Window) SetTitle(title string) {
	if w == nil || w.xid == 0 {
		return
	}
	w.title = title
	xStoreName(w.backend.display, w.xid, title)
	xFlush(w.backend.display)
}

func (w *x11Window) SetSize(width, height int) {
	if w == nil || width <= 0 || height <= 0 {
		return
	}
	w.width, w.height = float32(width), float32(height)
	xResizeWindow(w.backend.display, w.xid, uint32(width), uint32(height))
	xFlush(w.backend.display)
}

func (w *x11Window) SetPosition(x, y int) {
	if w == nil {
		return
	}
	w.x, w.y = x, y
	xMoveWindow(w.backend.display, w.xid, int32(x), int32(y))
	xFlush(w.backend.display)
}

// WindowBounds returns the last X11 configure position and client size.
func (w *x11Window) WindowBounds() (x, y, width, height int) {
	if w == nil {
		return 0, 0, 0, 0
	}
	return w.x, w.y, int(w.width + 0.5), int(w.height + 0.5)
}

func (w *x11Window) Invalidate() {
	if w != nil {
		w.dirty.Store(true)
	}
}

func (w *x11Window) Wake() {
	w.Invalidate()
}

func (w *x11Window) Destroy() {
	if w == nil || w.xid == 0 {
		return
	}
	w.paintMu.Lock()
	defer w.paintMu.Unlock()
	if w.xid == 0 {
		return
	}
	registryMu.Lock()
	delete(registry, w.handle)
	registryMu.Unlock()
	xDestroyWindow(w.backend.display, w.xid)
	for i, cursor := range w.cursors {
		if cursor != 0 {
			xFreeCursor(w.backend.display, cursor)
			w.cursors[i] = 0
		}
	}
	xFlush(w.backend.display)
	w.xid = 0
}

func (w *x11Window) Metrics() (width, height, density float32) {
	if w == nil {
		return 0, 0, 1
	}
	return w.width, w.height, 1
}

func (w *x11Window) destroyed() {
	registryMu.Lock()
	delete(registry, w.handle)
	registryMu.Unlock()
	w.xid = 0
	if w.host != nil {
		w.host.NativeDestroyed()
	}
}

func (w *x11Window) paint() {
	if w == nil || w.xid == 0 || w.width <= 0 || w.height <= 0 {
		return
	}
	width, height := int(w.width+0.5), int(w.height+0.5)
	canvas := softcanvas.New(width, height)
	if canvas == nil {
		return
	}
	w.host.Paint(canvas)
	frame := canvas.Snapshot()
	canvas.Close()
	if frame == nil {
		return
	}
	w.putImage(frame)
}

func (w *x11Window) putImage(frame *image.RGBA) {
	width, height := frame.Bounds().Dx(), frame.Bounds().Dy()
	stride := width * 4
	data := malloc(uintptr(stride * height))
	if data == nil {
		return
	}
	pixels := unsafe.Slice((*byte)(data), stride*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			source := y*frame.Stride + x*4
			target := y*stride + x*4
			pixels[target] = frame.Pix[source+2]
			pixels[target+1] = frame.Pix[source+1]
			pixels[target+2] = frame.Pix[source]
			pixels[target+3] = 0
		}
	}
	w.paintMu.Lock()
	defer w.paintMu.Unlock()
	if w.xid == 0 {
		return
	}
	imagePtr := xCreateImage(
		w.backend.display,
		w.backend.visual,
		uint32(w.backend.depth),
		zPixmap,
		0,
		data,
		uint32(width),
		uint32(height),
		32,
		int32(stride),
	)
	if imagePtr == 0 {
		return
	}
	xPutImage(
		w.backend.display,
		w.xid,
		w.backend.gc,
		imagePtr,
		0, 0, 0, 0,
		uint32(width),
		uint32(height),
	)
	xDestroyImage(imagePtr)
	xFlush(w.backend.display)
	runtime.KeepAlive(frame)
}

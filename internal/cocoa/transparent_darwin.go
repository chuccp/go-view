//go:build darwin

package cocoa

import (
	"math"

	"github.com/ebitengine/purego/objc"
)

// startTransparentTracking installs a lightweight timer that updates AppKit's
// window-wide mouse policy from the latest rendered alpha mask. AppKit has no
// per-pixel window hit region equivalent to a Win32 layered window.
func (w *cocoaWindow) startTransparentTracking() {
	if w == nil || !w.transparent || w.view == 0 || w.hitTimer != 0 {
		return
	}
	w.hitTimer = objc.ID(objc.GetClass("NSTimer")).Send(
		selector("scheduledTimerWithTimeInterval:target:selector:userInfo:repeats:"),
		float64(1.0/60.0),
		w.view,
		selector("goUITransparentHitTest:"),
		objc.ID(0),
		true,
	)
}

func (w *cocoaWindow) stopTransparentTracking() {
	if w == nil {
		return
	}
	if w.hitTimer != 0 {
		w.hitTimer.Send(selector("invalidate"))
		w.hitTimer = 0
	}
	if w.hitMask != nil {
		w.hitMask.dispose()
		w.hitMask = nil
	}
	w.hitMaskDirty = false
}

func (w *cocoaWindow) markTransparentHitMaskDirty() {
	if w == nil || !w.transparent {
		return
	}
	w.hitMaskDirty = true
	w.updateTransparentHitTest()
}

func (w *cocoaWindow) ensureTransparentHitMask() bool {
	if w == nil || !w.transparent || w.host == nil {
		return false
	}
	width, height, _ := w.Metrics()
	pixelWidth := int(math.Ceil(float64(width)))
	pixelHeight := int(math.Ceil(float64(height)))
	if pixelWidth <= 0 || pixelHeight <= 0 {
		return false
	}
	if w.hitMask == nil || w.hitMask.width != pixelWidth || w.hitMask.height != pixelHeight {
		if w.hitMask != nil {
			w.hitMask.dispose()
		}
		w.hitMask = newBitmapCanvas(pixelWidth, pixelHeight, 1)
		if w.hitMask == nil {
			return false
		}
	} else {
		w.hitMask.clear()
	}
	w.host.Paint(w.hitMask)
	w.hitMaskDirty = false
	return true
}

func (w *cocoaWindow) updateTransparentHitTest() {
	if w == nil || !w.transparent || w.window == 0 || w.view == 0 {
		return
	}
	if w.ignoreMouse {
		w.setMouseIgnored(true)
		return
	}
	if w.window.Send(selector("isVisible")) == 0 {
		return
	}

	screenPoint := objc.Send[nsPoint](
		objc.ID(objc.GetClass("NSEvent")),
		selector("mouseLocation"),
	)
	windowPoint := objc.Send[nsPoint](
		w.window,
		selector("convertPointFromScreen:"),
		screenPoint,
	)
	viewPoint := objc.Send[nsPoint](
		w.view,
		selector("convertPoint:fromView:"),
		windowPoint,
		objc.ID(0),
	)
	x := math.Floor(viewPoint.X)
	y := math.Floor(viewPoint.Y)
	bounds := objc.Send[nsRect](w.view, selector("bounds"))
	if x < 0 || y < 0 || x >= bounds.Size.Width || y >= bounds.Size.Height {
		w.setMouseIgnored(true)
		return
	}
	if w.hitMaskDirty && !w.ensureTransparentHitMask() {
		return
	}
	if w.hitMask == nil || x >= float64(w.hitMask.width) || y >= float64(w.hitMask.height) {
		return
	}
	alpha := w.hitMask.pixel(int(x), int(y)).A
	w.setMouseIgnored(alpha == 0)
}

func (w *cocoaWindow) setMouseIgnored(ignored bool) {
	if w == nil || w.window == 0 || w.mouseIgnored == ignored {
		return
	}
	wasIgnored := w.mouseIgnored
	w.window.Send(selector("setIgnoresMouseEvents:"), ignored)
	w.mouseIgnored = ignored
	if ignored && !wasIgnored && w.host != nil {
		w.host.MouseLeave()
	}
}

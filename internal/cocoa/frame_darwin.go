//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

var (
	_ system.WindowDragger        = (*cocoaWindow)(nil)
	_ system.WindowTitleBarInsets = (*cocoaWindow)(nil)
)

// BeginDrag starts a native window move using the current mouse event.
func (w *cocoaWindow) BeginDrag() {
	if w == nil || w.window == 0 {
		return
	}
	app := objc.ID(objc.GetClass("NSApplication")).Send(selector("sharedApplication"))
	if app == 0 {
		return
	}
	event := app.Send(selector("currentEvent"))
	if event == 0 {
		return
	}
	w.window.Send(selector("performWindowDragWithEvent:"), event)
}

// TitleBarInsets reports the room taken by the traffic lights over a hidden
// title bar, measured from the left and top edges in DIPs.
func (w *cocoaWindow) TitleBarInsets() view.Insets {
	if w == nil || w.window == 0 || !w.hiddenTitleBar {
		return view.Insets{}
	}
	frame := objc.Send[nsRect](w.window, selector("frame"))
	content := objc.Send[nsRect](w.window, selector("contentLayoutRect"))
	top := frame.Size.Height - content.Origin.Y - content.Size.Height
	if top < 0 {
		top = 0
	}
	if top == 0 {
		top = 28
	}
	left := float64(78)
	if zoom := w.window.Send(selector("standardWindowButton:"), 2); zoom != 0 {
		buttonFrame := objc.Send[nsRect](zoom, selector("frame"))
		windowRect := objc.Send[nsRect](
			zoom,
			selector("convertRect:toView:"),
			nsRect{Size: buttonFrame.Size},
			objc.ID(0),
		)
		if windowRect.Size.Width > 0 {
			left = windowRect.Origin.X + windowRect.Size.Width
		}
	}
	return view.Insets{Left: float32(left), Top: float32(top)}
}

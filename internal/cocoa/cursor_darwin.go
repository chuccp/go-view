//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

// SetCursor changes the cursor shown over the window's content view.
func (w *cocoaWindow) SetCursor(shape system.CursorShape) {
	if w == nil {
		return
	}
	w.cursorShape = shape
	w.applyCursor()
}

func (w *cocoaWindow) applyCursor() {
	if w == nil {
		return
	}
	cursor := nativeCursor(w.cursorShape)
	if cursor != 0 {
		cursor.Send(selector("set"))
	}
}

func nativeCursor(shape system.CursorShape) objc.ID {
	name := "arrowCursor"
	switch shape {
	case system.CursorPointer:
		name = "pointingHandCursor"
	case system.CursorText:
		name = "IBeamCursor"
	case system.CursorCrosshair:
		name = "crosshairCursor"
	case system.CursorMove:
		name = "openHandCursor"
	case system.CursorNotAllowed:
		name = "operationNotAllowedCursor"
	case system.CursorResizeNS:
		name = "resizeUpDownCursor"
	case system.CursorResizeEW:
		name = "resizeLeftRightCursor"
	case system.CursorResizeNWSE, system.CursorResizeNESW:
		name = "crosshairCursor"
	case system.CursorWait:
		name = "busyButClickableCursor"
	}
	class := objc.GetClass("NSCursor")
	if class == 0 {
		return 0
	}
	return objc.ID(class).Send(selector(name))
}

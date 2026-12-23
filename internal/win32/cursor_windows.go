//go:build windows

package win32

import "github.com/chuccp/go-view/internal/system"

var procSetCursor = user32.NewProc("SetCursor")

var _ system.CursorSetter = (*win32Window)(nil)

func win32CursorID(shape system.CursorShape) uintptr {
	switch shape {
	case system.CursorPointer:
		return idcHand
	case system.CursorText:
		return idcIBeam
	case system.CursorCrosshair:
		return idcCross
	case system.CursorMove:
		return idcSizeAll
	case system.CursorNotAllowed:
		return idcNo
	case system.CursorResizeNS:
		return idcSizeNS
	case system.CursorResizeEW:
		return idcSizeWE
	case system.CursorResizeNWSE:
		return idcSizeNWSE
	case system.CursorResizeNESW:
		return idcSizeNESW
	case system.CursorWait:
		return idcWait
	case system.CursorHelp:
		return idcHelp
	default:
		return idcArrow
	}
}

// SetCursor changes the client-area cursor. WM_SETCURSOR re-applies it when
// Windows asks for the cursor, so the shape survives calls to DefWindowProc.
func (w *win32Window) SetCursor(shape system.CursorShape) {
	if w == nil {
		return
	}
	w.cursorShape = shape
	if w.hwnd != 0 {
		w.applyCursor()
	}
}

func (w *win32Window) applyCursor() {
	if w == nil || w.hwnd == 0 {
		return
	}
	cursor, _, _ := procLoadCursorW.Call(0, win32CursorID(w.cursorShape))
	if cursor != 0 {
		procSetCursor.Call(cursor)
	}
}

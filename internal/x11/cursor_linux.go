//go:build linux

package x11

import "github.com/chuccp/go-view/internal/system"

func x11CursorGlyph(shape system.CursorShape) uint32 {
	switch shape {
	case system.CursorPointer:
		return 60 // XC_hand2
	case system.CursorText:
		return 152 // XC_xterm
	case system.CursorCrosshair:
		return 34 // XC_crosshair
	case system.CursorMove:
		return 52 // XC_fleur
	case system.CursorNotAllowed:
		return 36 // XC_X_cursor
	case system.CursorResizeNS:
		return 116 // XC_sb_v_double_arrow
	case system.CursorResizeEW:
		return 108 // XC_sb_h_double_arrow
	case system.CursorResizeNWSE:
		return 14 // XC_bottom_right_corner
	case system.CursorResizeNESW:
		return 12 // XC_bottom_left_corner
	case system.CursorWait:
		return 150 // XC_watch
	case system.CursorHelp:
		return 92 // XC_question_arrow
	default:
		return 68 // XC_left_ptr
	}
}

// SetCursor changes the pointer shown over the window.
func (w *x11Window) SetCursor(shape system.CursorShape) {
	if w == nil || w.xid == 0 || w.backend == nil {
		return
	}
	index := int(shape)
	if index < 0 || index >= len(w.cursors) {
		index = 0
	}
	cursor := w.cursors[index]
	if cursor == 0 {
		cursor = xCreateFontCursor(w.backend.display, x11CursorGlyph(shape))
		if cursor == 0 {
			return
		}
		w.cursors[index] = cursor
	}
	xDefineCursor(w.backend.display, w.xid, cursor)
	xFlush(w.backend.display)
}

package window

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func systemCursor(shape view.CursorShape) system.CursorShape {
	switch shape {
	case view.CursorPointer:
		return system.CursorPointer
	case view.CursorText:
		return system.CursorText
	case view.CursorCrosshair:
		return system.CursorCrosshair
	case view.CursorMove:
		return system.CursorMove
	case view.CursorNotAllowed:
		return system.CursorNotAllowed
	case view.CursorResizeNS:
		return system.CursorResizeNS
	case view.CursorResizeEW:
		return system.CursorResizeEW
	case view.CursorResizeNWSE:
		return system.CursorResizeNWSE
	case view.CursorResizeNESW:
		return system.CursorResizeNESW
	case view.CursorWait:
		return system.CursorWait
	case view.CursorHelp:
		return system.CursorHelp
	default:
		return system.CursorDefault
	}
}

func (c *windowCore) setCursor(shape view.CursorShape) {
	if c == nil || c.native == nil {
		return
	}
	if setter, ok := c.native.(system.CursorSetter); ok {
		setter.SetCursor(systemCursor(shape))
	}
}

package window

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

type windowCapabilityHost struct {
	ctx *Context
}

var _ view.WindowHost = windowCapabilityHost{}

func (h windowCapabilityHost) SetCursor(shape view.CursorShape) {
	if h.ctx == nil || h.ctx.core == nil {
		return
	}
	h.ctx.core.setCursor(shape)
}

func (h windowCapabilityHost) BeginDrag() {
	if h.ctx == nil || h.ctx.core == nil || h.ctx.core.native == nil {
		return
	}
	if dragger, ok := h.ctx.core.native.(system.WindowDragger); ok {
		dragger.BeginDrag()
	}
}

func (h windowCapabilityHost) MinimizeWindow() {
	if h.ctx != nil {
		h.ctx.GetWindow().Minimize()
	}
}

func (h windowCapabilityHost) ToggleWindowMaximize() {
	if h.ctx != nil {
		h.ctx.GetWindow().ToggleMaximize()
	}
}

func (h windowCapabilityHost) CloseWindow() {
	if h.ctx != nil {
		h.ctx.GetWindow().Close()
	}
}

func (h windowCapabilityHost) WindowButtonState() view.WindowButtonState {
	if h.ctx == nil {
		return view.WindowButtonNormal
	}
	switch h.ctx.GetWindow().State() {
	case WindowMaximized, WindowFullscreen:
		return view.WindowButtonMaximized
	default:
		return view.WindowButtonNormal
	}
}

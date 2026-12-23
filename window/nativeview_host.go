package window

import "github.com/chuccp/go-view/view"

type nativeViewHost struct {
	ctx *Context
}

var _ view.NativeViewHost = nativeViewHost{}

func (h nativeViewHost) AttachNativeView(
	id uint64,
	kind string,
	props view.NativeViewProps,
) bool {
	if h.ctx == nil || h.ctx.core == nil {
		return false
	}
	return h.ctx.core.attachNativeView(id, kind, map[string]any(props))
}

func (h nativeViewHost) UpdateNativeView(
	id uint64,
	kind string,
	props view.NativeViewProps,
	rect view.Rect,
	visible bool,
) bool {
	if h.ctx == nil || h.ctx.core == nil {
		return false
	}
	return h.ctx.core.updateNativeView(id, kind, map[string]any(props), rect, visible)
}

func (h nativeViewHost) DetachNativeView(id uint64) {
	if h.ctx != nil && h.ctx.core != nil {
		h.ctx.core.detachNativeView(id)
	}
}

func (h nativeViewHost) NativeViewReady(id uint64) bool {
	return h.ctx != nil && h.ctx.core != nil && h.ctx.core.nativeViewReady(id)
}

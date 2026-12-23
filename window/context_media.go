package window

import (
	"image"
	"sync/atomic"

	mediaSurface "github.com/chuccp/go-view/media/surface"
	"github.com/chuccp/go-view/view"
)

var nextMediaContextID atomic.Uint64

// MediaHost returns the media capability for this Window. The returned host
// contains the update/detach/status/capture plumbing; keeping it off Context
// prevents those implementation details from becoming public Context methods.
func (c *Context) MediaHost() mediaSurface.Host {
	if c == nil || c.core == nil {
		return nil
	}
	return mediaHost{ctx: c}
}

type mediaHost struct {
	ctx *Context
}

var _ mediaSurface.Host = mediaHost{}

func (h mediaHost) ID() uint64 {
	if h.ctx == nil || h.ctx.core == nil {
		return 0
	}
	return h.ctx.core.mediaContextID
}

func (h mediaHost) Update(
	id uint64,
	kind string,
	props map[string]any,
	bounds mediaSurface.Rect,
	visible bool,
) bool {
	if h.ctx == nil || h.ctx.core == nil {
		return false
	}
	return h.ctx.core.updateNativeView(id, kind, props, view.Rect{
		Left: bounds.Left, Top: bounds.Top,
		Right: bounds.Right, Bottom: bounds.Bottom,
	}, visible)
}

func (h mediaHost) Detach(id uint64) {
	if h.ctx != nil && h.ctx.core != nil {
		h.ctx.core.detachNativeView(id)
	}
}

func (h mediaHost) Ready(id uint64) bool {
	return h.ctx != nil && h.ctx.core != nil && h.ctx.core.nativeViewReady(id)
}

func (h mediaHost) Status(id uint64) (mediaSurface.Status, bool) {
	if h.ctx == nil || h.ctx.core == nil {
		return mediaSurface.Status{}, false
	}
	return h.ctx.core.nativeMediaStatus(id)
}

func (h mediaHost) Capture(id uint64) (*image.RGBA, error) {
	if h.ctx == nil || h.ctx.core == nil {
		return nil, ErrCaptureUnsupported
	}
	return h.ctx.core.captureMedia(id)
}

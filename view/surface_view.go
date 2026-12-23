package view

import (
	"errors"
	"image"

	mediaSurface "github.com/chuccp/go-view/media/surface"
)

var (
	// ErrSurfaceCaptureUnsupported reports a Surface driver without snapshot
	// support.
	ErrSurfaceCaptureUnsupported = errors.New("goview: surface capture is unsupported")
)

// SurfaceCaptureProvider optionally captures the current pixels of a native
// Surface. WindowController.CaptureView uses it before falling back to window
// capture.
type SurfaceCaptureProvider interface {
	CaptureSurface() (*image.RGBA, error)
}

// SurfaceView reserves a ViewTree area for a native media or rendering
// surface. It does not own a media player; a SurfaceDriver controls what is
// rendered into it.
type SurfaceView struct {
	*View

	handler       mediaSurface.SurfaceHandler
	attached      bool
	windowVisible bool
}

type surfaceViewContent struct {
	owner *SurfaceView
}

func (*surfaceViewContent) isNativeSurfaceContent() {}

// NewSurfaceView creates an empty native surface host. Its layout is defined
// by the normal View layout APIs.
func NewSurfaceView(ctx Context) *SurfaceView {
	surface := &SurfaceView{windowVisible: true}
	surface.View = NewCustomView(ctx, &surfaceViewContent{owner: surface})
	surface.SetTag("SurfaceView")
	surface.SetAccessible(false)
	surface.SetFocusable(false)
	return surface
}

// MediaContextID identifies the Window context that owns this Surface.
func (s *SurfaceView) MediaContextID() uint64 {
	if s == nil || s.ctx == nil {
		return 0
	}
	if ctx, ok := s.ctx.(interface{ MediaHost() mediaSurface.Host }); ok {
		host := ctx.MediaHost()
		if host != nil {
			return host.ID()
		}
	}
	return 0
}

// SetSurfaceHandler binds one SurfaceHandler.
func (s *SurfaceView) SetSurfaceHandler(handler mediaSurface.SurfaceHandler) {
	if s == nil || s.handler == handler {
		return
	}
	if s.handler != nil {
		s.handler.SurfaceDetached(s)
	}
	s.handler = handler
	if handler != nil {
		if s.attached {
			handler.SurfaceAttached(s)
		}
		s.syncSurface()
	}
}

// ClearSurfaceHandler removes handler if it is still active.
func (s *SurfaceView) ClearSurfaceHandler(handler mediaSurface.SurfaceHandler) bool {
	if s == nil || s.handler == nil || s.handler != handler {
		return false
	}
	s.handler.SurfaceDetached(s)
	s.handler = nil
	return true
}

// HasSurfaceHandler reports whether a native producer is bound.
func (s *SurfaceView) HasSurfaceHandler() bool {
	return s != nil && s.handler != nil
}

// CaptureSurface asks the bound handler for its current pixels.
func (s *SurfaceView) CaptureSurface() (*image.RGBA, error) {
	if s == nil || s.handler == nil {
		return nil, ErrSurfaceCaptureUnsupported
	}
	provider, ok := s.handler.(mediaSurface.SurfaceCaptureProvider)
	if !ok {
		return nil, ErrSurfaceCaptureUnsupported
	}
	return provider.CaptureSurface()
}

func (s *SurfaceView) syncSurface() {
	if s == nil || s.handler == nil {
		return
	}
	rect, visible := s.mediaRect()
	s.handler.SurfaceUpdated(s, rect, visible)
}

func (s *SurfaceView) mediaRect() (mediaSurface.Rect, bool) {
	v := s.View
	if v == nil || v.root == nil || !s.windowVisible || !v.IsShown() || v.root.HasOverlay() {
		return mediaSurface.Rect{}, false
	}
	rect := v.absoluteBounds()
	rootBounds := Rect{Right: v.root.width, Bottom: v.root.height}
	rect = intersectRect(rect, rootBounds)
	for ancestor := v.parentView(); ancestor != nil; ancestor = ancestor.parentView() {
		clip := ancestor.absoluteBounds().Inset(ancestor.padding)
		rect = intersectRect(rect, clip)
	}
	return mediaSurface.Rect{
		Left: rect.Left, Top: rect.Top,
		Right: rect.Right, Bottom: rect.Bottom,
	}, rect.Width() > 0 && rect.Height() > 0
}

func (c *surfaceViewContent) OnAttachedToWindow(v *View) {
	if c == nil || c.owner == nil {
		return
	}
	c.owner.attached = true
	if c.owner.handler != nil {
		c.owner.handler.SurfaceAttached(c.owner)
	}
	c.owner.syncSurface()
}

func (c *surfaceViewContent) OnDetachedFromWindow(*View) {
	if c == nil || c.owner == nil {
		return
	}
	if c.owner.handler != nil {
		c.owner.handler.SurfaceDetached(c.owner)
	}
	c.owner.attached = false
}

func (c *surfaceViewContent) LayoutContent(*View, Rect) {
	if c != nil && c.owner != nil {
		c.owner.syncSurface()
	}
}

func (c *surfaceViewContent) OnVisibilityChanged(*View) {
	if c != nil && c.owner != nil {
		c.owner.syncSurface()
	}
}

func (c *surfaceViewContent) OnWindowVisibilityChanged(_ *View, visible bool) {
	if c == nil || c.owner == nil {
		return
	}
	c.owner.windowVisible = visible
	c.owner.syncSurface()
}

func (c *surfaceViewContent) DrawContent(v *View, canvas Canvas, bounds Rect) {
	if c == nil || c.owner == nil || c.owner.handler != nil || v == nil || canvas == nil {
		return
	}
	canvas.DrawRect(bounds, Paint{Color: v.Theme().Colors.SurfaceVariant})
}

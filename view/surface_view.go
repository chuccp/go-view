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
func (c *surfaceViewContent) syncFrame() {
	if c != nil && c.owner != nil {
		c.owner.syncSurface()
	}
}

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
	if handler, ok := s.handler.(mediaSurface.SurfaceOverlayHandler); ok {
		var overlays []mediaSurface.Rect
		if visible {
			overlays = s.visibleOverlayRects(Rect{Left: rect.Left, Top: rect.Top, Right: rect.Right, Bottom: rect.Bottom})
		}
		handler.SetSurfaceOverlays(s, overlays)
	}
}

// visibleOverlayRects discovers ordinary views painted AFTER this native
// surface in the retained tree. Like an HTML <video> element replaced in
// normal stacking order, later siblings/descendants overlay it. Native child
// windows sit above the parent window's painting on Windows, so the backend
// uses these automatically discovered regions to cut the surface underneath.
func (s *SurfaceView) visibleOverlayRects(surfaceRect Rect) []mediaSurface.Rect {
	if s == nil || s.View == nil || s.View.root == nil {
		return nil
	}
	top := s.View
	for top.parentView() != nil {
		top = top.parentView()
	}
	seenSurface := false
	var overlays []mediaSurface.Rect
	var visit func(*View)
	visit = func(node *View) {
		if node == nil || node.visibility != Visible {
			return
		}
		if node == s.View {
			seenSurface = true
		} else if seenSurface && viewPaintsOverlayContent(node) {
			if rect, ok := clippedViewBounds(node); ok {
				rect = intersectRect(rect, surfaceRect)
				if rect.Width() > 0 && rect.Height() > 0 {
					overlays = append(overlays, mediaSurface.Rect{
						Left: rect.Left, Top: rect.Top, Right: rect.Right, Bottom: rect.Bottom,
					})
				}
			}
		}
		for _, child := range node.orderedLayerChildren() {
			visit(child)
		}
	}
	visit(top)
	return overlays
}

func viewPaintsOverlayContent(v *View) bool {
	if v == nil {
		return false
	}
	if _, native := v.content.(interface{ isNativeSurfaceContent() }); native {
		return false
	}
	if _, draws := v.content.(Drawer); draws {
		return true
	}
	if v.bg.A != 0 || len(v.backgroundLayers) > 0 || v.borderWidth > 0 || v.boxBorder != nil || len(v.shadows) > 0 {
		return true
	}
	if v.visual != nil && v.visual.styleValid {
		style := v.visual.current
		return style.Fill.A != 0 || style.BorderWidth > 0 || len(style.BackgroundLayers) > 0 || len(style.Shadows) > 0 || style.BoxBorder != nil
	}
	return false
}

func clippedViewBounds(v *View) (Rect, bool) {
	if v == nil || v.root == nil || !v.IsShown() || v.root.HasOverlay() {
		return Rect{}, false
	}
	rect := v.absoluteBounds()
	rootBounds := Rect{Right: v.root.width, Bottom: v.root.height}
	rect = intersectRect(rect, rootBounds)
	for ancestor := v.parentView(); ancestor != nil; ancestor = ancestor.parentView() {
		clip := ancestor.absoluteBounds().Inset(ancestor.padding)
		rect = intersectRect(rect, clip)
	}
	return rect, rect.Width() > 0 && rect.Height() > 0
}

// syncFrame lets layout containers such as ScrollView reposition a native
// surface when an ancestor scroll changes its window coordinates.
func (s *SurfaceView) syncFrame() {
	s.syncSurface()
}

func (s *SurfaceView) mediaRect() (mediaSurface.Rect, bool) {
	if s == nil || s.View == nil || !s.windowVisible {
		return mediaSurface.Rect{}, false
	}
	rect, ok := clippedViewBounds(s.View)
	if !ok {
		return mediaSurface.Rect{}, false
	}
	return mediaSurface.Rect{
		Left: rect.Left, Top: rect.Top,
		Right: rect.Right, Bottom: rect.Bottom,
	}, true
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

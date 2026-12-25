// Package surface defines the media surface contract shared by the public
// media package and concrete View implementations.
package surface

import (
	"image"
	"time"
)

// Rect is a rectangle in Window client DIP coordinates.
type Rect struct {
	Left, Top, Right, Bottom float32
}

// Width returns Right-Left.
func (r Rect) Width() float32 { return r.Right - r.Left }

// Height returns Bottom-Top.
func (r Rect) Height() float32 { return r.Bottom - r.Top }

// SurfaceHandler receives a media surface rectangle and visibility.
type SurfaceHandler interface {
	SurfaceAttached(Surface)
	SurfaceUpdated(Surface, Rect, bool)
	SurfaceDetached(Surface)
}

// SurfaceOverlayHandler is an optional backend extension used by View to keep
// ordinary components visible when they are painted above a native surface.
// Rectangles are absolute window-client DIPs and are discovered automatically
// from the retained view tree; applications never pass overlay rectangles. A
// backend without native region support may ignore this callback.
type SurfaceOverlayHandler interface {
	SetSurfaceOverlays(Surface, []Rect)
}

// Surface is a video display target. view.SurfaceView is the standard
// implementation.
type Surface interface {
	MediaContextID() uint64
	SetSurfaceHandler(SurfaceHandler)
	ClearSurfaceHandler(SurfaceHandler) bool
}

// SurfaceCaptureProvider optionally snapshots a surface.
type SurfaceCaptureProvider interface {
	CaptureSurface() (*image.RGBA, error)
}

// Status is a native media transport snapshot. It is owned by the platform
// host; the public media player converts it to PlaybackStatus.
type Status struct {
	Position time.Duration
	Duration time.Duration
	State    uint8
	Rate     float32
	Width    int
	Height   int
}

// Host is the internal bridge between a media player and one Window. The
// methods are kept off Context so window code can expose only one capability
// to the media package.
type Host interface {
	ID() uint64
	Update(id uint64, kind string, props map[string]any, bounds Rect, visible bool) bool
	Detach(id uint64)
	Ready(id uint64) bool
	Status(id uint64) (Status, bool)
	Capture(id uint64) (*image.RGBA, error)
}

package system

import (
	"image"
	"time"

	"github.com/chuccp/go-view/view"
)

// NativeViewBackend hosts renderer-specific subviews over the Canvas.
type NativeViewBackend interface {
	AttachNativeView(id uint64, kind string, props map[string]any) bool
	UpdateNativeView(id uint64, kind string, props map[string]any, rect view.Rect, visible bool) bool
	DetachNativeView(id uint64)
}

// NativeViewStatusBackend optionally reports whether asynchronous native-view
// setup has completed.
type NativeViewStatusBackend interface {
	NativeViewReady(id uint64) bool
}

// NativeMediaStatus is a platform-neutral media transport snapshot.
type NativeMediaStatus struct {
	Position time.Duration
	Duration time.Duration
	State    uint8
	Rate     float32
	Width    int
	Height   int
}

// NativeVideoStatusBackend optionally reports live native media state.
type NativeVideoStatusBackend interface {
	NativeVideoStatus(id uint64) (NativeMediaStatus, bool)
}

// NativeMediaCaptureBackend optionally captures an attached native media
// surface by native view ID.
type NativeMediaCaptureBackend interface {
	CaptureMedia(id uint64) (*image.RGBA, error)
}

// WindowCaptureBackend copies one client-area rectangle into an RGBA image.
// Bounds are in client DIPs and density converts them to native pixels.
type WindowCaptureBackend interface {
	CaptureWindowRect(bounds view.Rect, density float32) (*image.RGBA, error)
}

// NativeViewRevision reads the numeric _revision property used to detect
// native view updates.
func NativeViewRevision(props map[string]any) uint64 {
	switch value := props["_revision"].(type) {
	case uint64:
		return value
	case uint:
		return uint64(value)
	case int:
		if value > 0 {
			return uint64(value)
		}
	case int64:
		if value > 0 {
			return uint64(value)
		}
	case float64:
		if value > 0 {
			return uint64(value)
		}
	}
	return 0
}

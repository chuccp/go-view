package window

import (
	"errors"
	"image"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

var (
	// ErrCaptureUnsupported reports a backend without live window capture.
	ErrCaptureUnsupported = errors.New("goview: view capture is unsupported by this backend")
	// ErrCaptureUIThread reports a capture requested outside the UI thread.
	ErrCaptureUIThread = errors.New("goview: view capture must run on the UI thread")
)

// CaptureView copies the current on-screen pixels of one attached View into a
// Go image. The View must be visible and wholly inside the client area.
//
// Capture reads the desktop composition result, so native video/WebView
// surfaces are included. The Window must not be covered by another window.
func (w *WindowController) CaptureView(target view.ViewRef) (*image.RGBA, error) {
	if w == nil || w.core == nil || target == nil || target.BaseView() == nil {
		return nil, ErrCaptureUnsupported
	}
	if !w.core.isUIThread() {
		return nil, ErrCaptureUIThread
	}
	if provider, ok := target.(view.SurfaceCaptureProvider); ok {
		return provider.CaptureSurface()
	}
	backend, ok := w.core.native.(system.WindowCaptureBackend)
	if !ok {
		return nil, ErrCaptureUnsupported
	}
	base := target.BaseView()
	bounds := base.BoundsInWindow()
	if !base.IsShown() || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return nil, errors.New("goview: capture target is not visible")
	}
	return backend.CaptureWindowRect(bounds, w.core.densityOrOne())
}

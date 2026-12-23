//go:build windows && (amd64 || arm64)

package win32

import (
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func (w *win32Window) AttachNativeView(id uint64, kind string, props map[string]any) bool {
	if w == nil || w.hwnd == 0 {
		return false
	}
	switch kind {
	case "webview":
		return w.attachWebView2(id, props)
	case "video":
		return w.attachMFVideo(id, props)
	default:
		return false
	}
}

func (w *win32Window) attachWebView2(id uint64, props map[string]any) bool {
	if err := ensureWebView2Environment(); err != nil {
		return false
	}
	webView2SurfacesMu.Lock()
	if existing := webView2Surfaces[id]; existing != nil {
		webView2SurfacesMu.Unlock()
		existing.queueProps(props)
		existing.flushProps()
		return true
	}
	webView2SurfacesMu.Unlock()

	hwnd := createNativeChildWindow(w, 0)
	if hwnd == 0 {
		return false
	}
	surface := &webView2Surface{
		owner:   w,
		id:      id,
		hwnd:    hwnd,
		visible: false,
	}
	surface.queueProps(props)
	webView2SurfacesMu.Lock()
	webView2Surfaces[id] = surface
	webView2SurfacesMu.Unlock()
	attachWebView2Surface(surface)
	return true
}

func (w *win32Window) attachMFVideo(id uint64, props map[string]any) bool {
	videoSurfacesMu.Lock()
	if existing := videoSurfaces[id]; existing != nil {
		videoSurfacesMu.Unlock()
		existing.queueProps(props)
		existing.flushProps()
		return true
	}
	videoSurfacesMu.Unlock()

	hwnd := createNativeChildWindow(w, ssBlackRect)
	if hwnd == 0 {
		return false
	}
	surface := &mfVideoSurface{
		owner:   w,
		id:      id,
		hwnd:    hwnd,
		visible: false,
	}
	surface.queueProps(props)
	if !surface.start() {
		surface.close()
		return false
	}
	videoSurfacesMu.Lock()
	videoSurfaces[id] = surface
	videoSurfacesMu.Unlock()
	return true
}

func (w *win32Window) UpdateNativeView(
	id uint64,
	kind string,
	props map[string]any,
	rect view.Rect,
	visible bool,
) bool {
	if w == nil {
		return false
	}
	switch kind {
	case "webview":
		webView2SurfacesMu.Lock()
		surface := webView2Surfaces[id]
		webView2SurfacesMu.Unlock()
		if surface == nil {
			return w.AttachNativeView(id, kind, props)
		}
		surface.rect = rect
		surface.visible = visible
		surface.queueProps(props)
		surface.applyFrame()
		surface.flushProps()
		return true
	case "video":
		videoSurfacesMu.Lock()
		surface := videoSurfaces[id]
		videoSurfacesMu.Unlock()
		if surface == nil {
			return w.AttachNativeView(id, kind, props)
		}
		surface.rect = rect
		surface.visible = visible
		surface.queueProps(props)
		surface.applyFrame()
		surface.flushProps()
		return true
	default:
		return false
	}
}

func (w *win32Window) NativeViewReady(id uint64) bool {
	webView2SurfacesMu.Lock()
	surface := webView2Surfaces[id]
	webView2SurfacesMu.Unlock()
	if surface != nil && surface.ready.Load() && !surface.destroyed.Load() {
		return true
	}
	videoSurfacesMu.Lock()
	video := videoSurfaces[id]
	videoSurfacesMu.Unlock()
	return video != nil && video.ready.Load() && !video.failed.Load() && !video.destroyed.Load()
}

// NativeVideoStatus reports the live MFPlay transport state for one surface.
func (w *win32Window) NativeVideoStatus(id uint64) (system.NativeMediaStatus, bool) {
	videoSurfacesMu.Lock()
	video := videoSurfaces[id]
	videoSurfacesMu.Unlock()
	if video == nil {
		return system.NativeMediaStatus{}, false
	}
	return video.playbackStatus()
}

func (w *win32Window) DetachNativeView(id uint64) {
	webView2SurfacesMu.Lock()
	surface := webView2Surfaces[id]
	delete(webView2Surfaces, id)
	webView2SurfacesMu.Unlock()
	if surface != nil {
		surface.close()
	}
	videoSurfacesMu.Lock()
	video := videoSurfaces[id]
	delete(videoSurfaces, id)
	videoSurfacesMu.Unlock()
	if video != nil {
		video.close()
	}
}

func destroyWindowNativeViews(w *win32Window) {
	if w == nil {
		return
	}
	webView2SurfacesMu.Lock()
	var surfaces []*webView2Surface
	for id, surface := range webView2Surfaces {
		if surface.owner == w {
			surfaces = append(surfaces, surface)
			delete(webView2Surfaces, id)
		}
	}
	webView2SurfacesMu.Unlock()
	for _, surface := range surfaces {
		surface.close()
	}
	videoSurfacesMu.Lock()
	var videos []*mfVideoSurface
	for id, surface := range videoSurfaces {
		if surface.owner == w {
			videos = append(videos, surface)
			delete(videoSurfaces, id)
		}
	}
	videoSurfacesMu.Unlock()
	for _, surface := range videos {
		surface.close()
	}
}

func createNativeChildWindow(w *win32Window, extraStyle uintptr) uintptr {
	if w == nil || w.hwnd == 0 {
		return 0
	}
	className, err := syscall.UTF16PtrFromString("STATIC")
	if err != nil {
		return 0
	}
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		wsChild|wsClipSiblings|wsClipChildren|extraStyle,
		0, 0, 1, 1,
		w.hwnd,
		0,
		0,
		0,
	)
	return hwnd
}

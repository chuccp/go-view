//go:build windows && (amd64 || arm64)

package win32

import (
	"math"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

func (s *webView2Surface) queueProps(props map[string]any) {
	if s == nil || len(props) == 0 {
		return
	}
	revision := system.NativeViewRevision(props)
	if revision != 0 {
		if revision == s.queuedRevision {
			return
		}
		s.queuedRevision = revision
	}
	s.pending = append(s.pending, cloneWebView2Props(props))
}

func (s *webView2Surface) flushProps() {
	if s == nil || !s.ready.Load() || len(s.pending) == 0 {
		return
	}
	pending := s.pending
	s.pending = nil
	for _, props := range pending {
		s.applyProps(props)
	}
}

func (s *webView2Surface) startController(env uintptr) {
	if s == nil || s.destroyed.Load() {
		return
	}
	handler := newWebView2Handler(func(hr, controller uintptr) {
		if s.destroyed.Load() {
			if controller != 0 {
				comCall(controller, webView2CtlClose)
				releaseCOM(controller)
			}
			return
		}
		if webView2Failed(hr) || controller == 0 {
			s.abort()
			return
		}
		comCall(controller, 1) // keep a reference past the completion callback
		s.setUp(controller)
	})
	hr, _ := comCall(env, webView2EnvCreateController, s.hwnd, handler)
	releaseCOM(handler)
	if webView2Failed(hr) {
		s.abort()
	}
}

func (s *webView2Surface) setUp(controller uintptr) {
	s.controller = controller
	comCall(controller, webView2CtlGetWebView, uintptr(unsafe.Pointer(&s.webview)))
	if s.webview == 0 {
		s.abort()
		return
	}
	comCall(s.webview, webView2GetSettings, uintptr(unsafe.Pointer(&s.settings)))
	if s.settings != 0 {
		comCall(s.settings, webView2SettingsPutScriptEnabled, 1)
		comCall(s.settings, webView2SettingsPutWebMessageEnabled, 1)
		comCall(s.settings, webView2SettingsPutScriptDialogs, 1)
		comCall(s.settings, webView2SettingsPutStatusBar, 0)
		comCall(s.settings, webView2SettingsPutContextMenus, 1)
		comCall(s.settings, webView2SettingsPutZoomControl, 1)
	}
	s.ready.Store(true)
	s.applyFrame()
	s.flushProps()
}

func (s *webView2Surface) applyFrame() {
	if s == nil || s.hwnd == 0 {
		return
	}
	dpi := s.owner.dpi()
	scale := float64(dpi) / 96
	left := int32(math.Round(float64(s.rect.Left) * scale))
	top := int32(math.Round(float64(s.rect.Top) * scale))
	width := int32(math.Round(float64(s.rect.Width()) * scale))
	height := int32(math.Round(float64(s.rect.Height()) * scale))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	flags := uintptr(swpNoZOrder | swpNoActivate)
	procSetWindowPos.Call(
		s.hwnd, 0,
		uintptr(left), uintptr(top),
		uintptr(width), uintptr(height),
		flags,
	)
	ready := s.ready.Load()
	shown := ready && s.visible && width > 0 && height > 0
	if ready && s.controller != 0 {
		bounds := rect{left: 0, top: 0, right: int32(width), bottom: int32(height)}
		comCall(s.controller, webView2CtlPutBounds, uintptr(unsafe.Pointer(&bounds)))
		visibleValue := uintptr(0)
		if shown {
			visibleValue = 1
		}
		comCall(s.controller, webView2CtlPutIsVisible, visibleValue)
	}
	if shown {
		procShowWindow.Call(s.hwnd, swShow)
	} else {
		procShowWindow.Call(s.hwnd, swHide)
	}
}

func (s *webView2Surface) applyProps(props map[string]any) {
	if s == nil || !s.ready.Load() || s.webview == 0 || len(props) == 0 {
		return
	}
	revision := system.NativeViewRevision(props)
	if revision != 0 {
		if revision == s.appliedRevision {
			return
		}
		s.appliedRevision = revision
	}

	if agent, ok := props["user_agent"].(string); ok {
		if s.settings2 == 0 {
			s.settings2 = queryWebView2Interface(s.settings, &iidWebView2Settings2)
		}
		if s.settings2 != 0 {
			ptr, err := syscall.UTF16PtrFromString(agent)
			if err == nil {
				comCall(s.settings2, webView2Settings2PutUserAgent, uintptr(unsafe.Pointer(ptr)))
			}
		}
	}
	if script, ok := props["javascript"].(string); ok && script != "" {
		ptr, err := syscall.UTF16PtrFromString(script)
		if err == nil {
			comCall(s.webview, webView2ExecuteScript, uintptr(unsafe.Pointer(ptr)), 0)
		}
	}
	if markup, ok := props["html"].(string); ok && markup != "" {
		if base, ok := props["base_url"].(string); ok {
			markup = webView2HTMLWithBase(markup, base)
		}
		ptr, err := syscall.UTF16PtrFromString(markup)
		if err == nil {
			comCall(s.webview, webView2NavigateToString, uintptr(unsafe.Pointer(ptr)))
		}
	}
	if address, ok := props["url"].(string); ok && address != "" {
		ptr, err := syscall.UTF16PtrFromString(address)
		if err == nil {
			comCall(s.webview, webView2Navigate, uintptr(unsafe.Pointer(ptr)))
		}
	}
	if command, ok := props["command"].(string); ok {
		switch command {
		case "reload":
			comCall(s.webview, webView2Reload)
		case "back":
			comCall(s.webview, webView2GoBack)
		case "forward":
			comCall(s.webview, webView2GoForward)
		case "stop":
			comCall(s.webview, webView2Stop)
		case "devtools":
			if s.settings != 0 {
				comCall(s.settings, webView2SettingsPutDevTools, 1)
			}
			comCall(s.webview, webView2OpenDevToolsWindow)
		}
	}
}

func (s *webView2Surface) abort() {
	if s == nil || s.destroyed.Load() {
		return
	}
	s.destroyed.Store(true)
	s.ready.Store(false)
	procShowWindow.Call(s.hwnd, swHide)
}

func (s *webView2Surface) close() {
	if s == nil {
		return
	}
	s.destroyed.Store(true)
	s.ready.Store(false)
	if s.controller != 0 {
		comCall(s.controller, webView2CtlPutIsVisible, 0)
		comCall(s.controller, webView2CtlClose)
	}
	if s.settings2 != 0 {
		releaseCOM(s.settings2)
		s.settings2 = 0
	}
	if s.settings != 0 {
		releaseCOM(s.settings)
		s.settings = 0
	}
	if s.webview != 0 {
		releaseCOM(s.webview)
		s.webview = 0
	}
	if s.controller != 0 {
		releaseCOM(s.controller)
		s.controller = 0
	}
	if s.hwnd != 0 {
		procDestroyWindow.Call(s.hwnd)
		s.hwnd = 0
	}
}

//go:build darwin

package cocoa

import (
	"errors"
	"fmt"
	"sync"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	webKitOnce sync.Once
	webKitErr  error
)

func ensureWebKitRuntime() error {
	if err := ensureGraphicsRuntime(); err != nil {
		return err
	}
	webKitOnce.Do(func() {
		_, webKitErr = purego.Dlopen(
			"/System/Library/Frameworks/WebKit.framework/WebKit",
			purego.RTLD_GLOBAL|purego.RTLD_NOW,
		)
		if webKitErr != nil {
			webKitErr = fmt.Errorf("goview: load WebKit: %w", webKitErr)
			return
		}
		if objc.GetClass("WKWebView") == 0 {
			webKitErr = errors.New("goview: WKWebView is unavailable")
		}
	})
	return webKitErr
}

func (w *cocoaWindow) AttachNativeView(id uint64, kind string, props map[string]any) bool {
	if w == nil || w.view == 0 {
		return false
	}
	switch kind {
	case "webview":
		return w.attachWebView(id, props)
	case "video":
		return w.attachVideoView(id, props)
	default:
		return false
	}
}

// attachWebView creates a WKWebView and adds it above the Canvas view.
func (w *cocoaWindow) attachWebView(id uint64, props map[string]any) bool {
	if ensureWebKitRuntime() != nil {
		return false
	}
	if _, ok := w.nativeViews[id]; ok {
		w.applyNativeViewProps(id, props)
		return true
	}

	configuration := objc.ID(objc.GetClass("WKWebViewConfiguration")).
		Send(selector("alloc")).
		Send(selector("init"))
	if configuration == 0 {
		return false
	}
	defer autorelease(configuration)
	if configuration.Send(
		selector("respondsToSelector:"),
		selector("setMediaTypesRequiringUserActionForPlayback:"),
	) != 0 {
		configuration.Send(selector("setMediaTypesRequiringUserActionForPlayback:"), uint64(0))
	}
	if configuration.Send(
		selector("respondsToSelector:"),
		selector("setAllowsAirPlayForMediaPlayback:"),
	) != 0 {
		configuration.Send(selector("setAllowsAirPlayForMediaPlayback:"), true)
	}

	webView := objc.ID(objc.GetClass("WKWebView")).
		Send(selector("alloc")).
		Send(
			selector("initWithFrame:configuration:"),
			makeRect(0, 0, 1, 1),
			configuration,
		)
	if webView == 0 {
		return false
	}
	if w.transparent {
		clear := objc.ID(objc.GetClass("NSColor")).Send(selector("clearColor"))
		webView.Send(selector("setOpaque:"), false)
		webView.Send(selector("setBackgroundColor:"), clear)
		if webView.Send(selector("respondsToSelector:"), selector("setUnderPageBackgroundColor:")) != 0 {
			webView.Send(selector("setUnderPageBackgroundColor:"), clear)
		}
	}
	webView.Send(selector("setHidden:"), true)
	w.view.Send(selector("addSubview:"), webView)
	// The superview retains the WebView for its full attached lifetime.
	autorelease(webView)

	w.nativeViews[id] = webView
	w.nativeViewRevisions[id] = 0
	w.applyNativeViewProps(id, props)
	return true
}

// UpdateNativeView updates frame, visibility and any newly issued command.
func (w *cocoaWindow) UpdateNativeView(
	id uint64,
	kind string,
	props map[string]any,
	rect view.Rect,
	visible bool,
) bool {
	if w == nil {
		return false
	}
	nativeView, ok := w.nativeViews[id]
	if !ok || nativeView == 0 {
		return w.AttachNativeView(id, kind, props)
	}
	width := max(rect.Width(), 0)
	height := max(rect.Height(), 0)
	nativeView.Send(
		selector("setFrame:"),
		makeRect(
			float64(rect.Left),
			float64(rect.Top),
			float64(width),
			float64(height),
		),
	)
	nativeView.Send(selector("setHidden:"), !visible || width <= 0 || height <= 0)
	if kind == "video" {
		w.applyVideoProps(id, props)
	} else {
		w.applyNativeViewProps(id, props)
	}
	return true
}

// NativeViewReady reports whether a native WebView or video view is attached.
func (w *cocoaWindow) NativeViewReady(id uint64) bool {
	if w == nil {
		return false
	}
	_, ok := w.nativeViews[id]
	return ok
}

// DetachNativeView removes a WebView or video view from its superview.
func (w *cocoaWindow) DetachNativeView(id uint64) {
	if w == nil {
		return
	}
	if w.detachVideoView(id) {
		return
	}
	nativeView := w.nativeViews[id]
	delete(w.nativeViews, id)
	delete(w.nativeViewRevisions, id)
	if nativeView != 0 {
		nativeView.Send(selector("removeFromSuperview"))
	}
}

func (w *cocoaWindow) destroyNativeViews() {
	if w == nil || len(w.nativeViews) == 0 {
		return
	}
	ids := make([]uint64, 0, len(w.nativeViews))
	for id := range w.nativeViews {
		ids = append(ids, id)
	}
	for _, id := range ids {
		w.DetachNativeView(id)
	}
}

func (w *cocoaWindow) applyNativeViewProps(id uint64, props map[string]any) {
	webView := w.nativeViews[id]
	if webView == 0 || len(props) == 0 {
		return
	}
	revision := system.NativeViewRevision(props)
	if revision != 0 && revision == w.nativeViewRevisions[id] {
		return
	}
	if revision != 0 {
		w.nativeViewRevisions[id] = revision
	}

	if agent, ok := props["user_agent"].(string); ok {
		value := objc.ID(0)
		if agent != "" {
			value = nsString(agent)
		}
		webView.Send(selector("setCustomUserAgent:"), value)
	}
	if script, ok := props["javascript"].(string); ok && script != "" {
		webView.Send(
			selector("evaluateJavaScript:completionHandler:"),
			nsString(script),
			objc.ID(0),
		)
	}
	if markup, ok := props["html"].(string); ok {
		baseURL := objc.ID(0)
		if base, ok := props["base_url"].(string); ok && base != "" {
			baseURL = objc.ID(objc.GetClass("NSURL")).Send(
				selector("fileURLWithPath:"),
				nsString(base),
			)
		}
		webView.Send(
			selector("loadHTMLString:baseURL:"),
			nsString(markup),
			baseURL,
		)
	}
	if address, ok := props["url"].(string); ok && address != "" {
		url := objc.ID(objc.GetClass("NSURL")).Send(
			selector("URLWithString:"),
			nsString(address),
		)
		if url != 0 {
			request := objc.ID(objc.GetClass("NSURLRequest")).Send(
				selector("requestWithURL:"),
				url,
			)
			if request != 0 {
				webView.Send(selector("loadRequest:"), request)
			}
		}
	}

	command, _ := props["command"].(string)
	switch command {
	case "reload":
		webView.Send(selector("reload"))
	case "back":
		webView.Send(selector("goBack"))
	case "forward":
		webView.Send(selector("goForward"))
	}
}

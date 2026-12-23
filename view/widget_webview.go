package view

import (
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
)

var nextNativeViewID atomic.Uint64

// WebView embeds a native browser component. macOS uses WKWebView and
// Windows uses WebView2; other platforms show an empty themed placeholder.
// Windows creates its controller asynchronously; Ready reports when the page
// surface can accept commands.
type WebView struct {
	*NativeViewBase
}

// NewWebView creates an embedded browser view.
func NewWebView(ctx Context) *WebView {
	base := &NativeViewBase{
		View:          NewView(ctx),
		kind:          "webview",
		nativeID:      nextNativeViewID.Add(1),
		windowVisible: true,
	}
	web := &WebView{NativeViewBase: base}
	base.View.content = web
	web.SetAccessibilityRole(AccessibilityGroup)
	web.SetContentDescription("Web content")
	return web
}

// Ready reports whether the native browser has finished asynchronous setup.
// Windows creates WebView2 asynchronously; macOS and synchronous backends
// report true as soon as they attach.
func (w *WebView) Ready() bool {
	return w != nil && w.NativeViewBase.Ready()
}

// LoadURL navigates to a URL. Absolute local paths are converted to file
// URLs; use LoadFile to make that intent explicit.
func (w *WebView) LoadURL(address string) *WebView {
	if w == nil || strings.TrimSpace(address) == "" {
		return w
	}
	w.update(NativeViewProps{"url": webViewURL(address)})
	return w
}

// LoadFile renders a local file, such as HTML or an image, in the browser.
func (w *WebView) LoadFile(path string) *WebView {
	if w == nil || strings.TrimSpace(path) == "" {
		return w
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return w
	}
	return w.LoadURL(fileURL(absolute))
}

// LoadHTML renders an HTML string.
func (w *WebView) LoadHTML(content string) *WebView {
	return w.loadHTML(content, "")
}

func (w *WebView) loadHTML(content, baseURL string) *WebView {
	if w == nil {
		return nil
	}
	props := NativeViewProps{"html": content}
	if baseURL != "" {
		props["base_url"] = baseURL
	}
	w.update(props)
	return w
}

// Reload reloads the current page.
func (w *WebView) Reload() *WebView {
	if w != nil {
		w.update(NativeViewProps{"command": "reload"})
	}
	return w
}

// GoBack navigates back in the native browser history.
func (w *WebView) GoBack() *WebView {
	if w != nil {
		w.update(NativeViewProps{"command": "back"})
	}
	return w
}

// GoForward navigates forward in the native browser history.
func (w *WebView) GoForward() *WebView {
	if w != nil {
		w.update(NativeViewProps{"command": "forward"})
	}
	return w
}

// EvaluateJavaScript runs script in the page context.
func (w *WebView) EvaluateJavaScript(script string) *WebView {
	if w != nil && script != "" {
		w.update(NativeViewProps{"javascript": script})
	}
	return w
}

// SetUserAgent overrides the browser user agent for subsequent requests. An
// empty string restores the platform default.
func (w *WebView) SetUserAgent(agent string) *WebView {
	if w != nil {
		w.update(NativeViewProps{"user_agent": agent})
	}
	return w
}

func webViewURL(address string) string {
	if filepath.IsAbs(address) || strings.HasPrefix(address, "/") {
		return fileURL(address)
	}
	return address
}

func fileURL(path string) string {
	path = filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

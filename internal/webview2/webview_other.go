//go:build !windows

package webview2

import "unsafe"

// WebView2 is unavailable outside Windows. The public wrapper keeps its API
// source-compatible and reports unavailability through nil controllers.
func New(debug bool) WebView { return nil }

// NewWindow is unavailable outside Windows.
func NewWindow(debug bool, window unsafe.Pointer) WebView { return nil }

// NewWithOptions is unavailable outside Windows.
func NewWithOptions(options WebViewOptions) WebView { return nil }

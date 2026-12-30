// Package webview exposes go-view's Windows WebView2 controller.
//
// The low-level COM binding is maintained inside go-view/internal/webview2;
// applications do not need an external WebView2 Go module. The Microsoft Edge
// WebView2 Runtime is still required on the machine.
package webview

import "github.com/chuccp/go-view/internal/webview2"

type WebView = webview2.WebView
type Hint = webview2.Hint
type WindowOptions = webview2.WindowOptions
type WebViewOptions = webview2.WebViewOptions

const (
	HintNone  = webview2.HintNone
	HintFixed = webview2.HintFixed
	HintMin   = webview2.HintMin
	HintMax   = webview2.HintMax
)

// New creates a WebView2 controller in a new host window.
func New(debug bool) WebView { return webview2.New(debug) }

// NewWithOptions creates a WebView2 controller with explicit options such as
// a user data directory or an existing native window handle.
func NewWithOptions(options WebViewOptions) WebView { return webview2.NewWithOptions(options) }

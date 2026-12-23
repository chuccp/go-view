//go:build windows && !amd64 && !arm64

package win32

// WebView2 is available on amd64 and arm64. Other Windows architectures show
// the themed Canvas placeholder instead.
func destroyWindowNativeViews(*win32Window) {}

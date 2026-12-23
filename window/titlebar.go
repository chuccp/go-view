package window

import "github.com/chuccp/go-view/internal/system"

// TitleBarStyle selects the native window chrome.
type TitleBarStyle uint8

const (
	// TitleBarNative uses the operating system title bar.
	TitleBarNative TitleBarStyle = iota
	// TitleBarHidden hides the title bar and lets the app draw its own.
	// Windows also hides the system window buttons; macOS keeps its traffic
	// lights and reports their insets through TitleBarInsets.
	TitleBarHidden
	// TitleBarFrameless removes the title bar and all native window controls.
	TitleBarFrameless
)

func titleBarOptions(style TitleBarStyle) (hide, frameless bool) {
	switch style {
	case TitleBarHidden:
		return true, false
	case TitleBarFrameless:
		return true, true
	default:
		return false, false
	}
}

func titleBarFromOptions(opts system.Options) TitleBarStyle {
	if opts.Frameless {
		return TitleBarFrameless
	}
	if opts.HideTitleBar {
		return TitleBarHidden
	}
	return TitleBarNative
}

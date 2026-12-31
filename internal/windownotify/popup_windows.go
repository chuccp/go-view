//go:build windows

package windownotify

import (
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/async"
	"golang.org/x/sys/windows"
)

var (
	user32Notification     = syscall.NewLazyDLL("user32.dll")
	procMessageBoxTimeoutW = user32Notification.NewProc("MessageBoxTimeoutW")
)

// needsTopmostNotificationPopup targets Windows 10 and older releases where
// Shell_NotifyIcon tray balloons may be silently suppressed in some desktop
// configurations. Windows 11 keeps the native tray notification only.
func NeedsTopmostNotificationPopup() bool {
	info := windows.RtlGetVersion()
	if info == nil {
		return true
	}
	return info.MajorVersion < 10 || (info.MajorVersion == 10 && info.BuildNumber < 22000)
}

// showTopmostNotificationPopup displays a topmost, self-closing system message
// box from a background goroutine. The UI thread remains responsive and the
// alert is visible even if the main window is minimized or hidden to tray.
// The dialog closes automatically after ten seconds or when the user clicks OK.
func ShowTopmostNotificationPopup(title, body string) {
	caption, err := windows.UTF16PtrFromString("媒体审核 · " + title)
	if err != nil {
		return
	}
	text, err := windows.UTF16PtrFromString(body)
	if err != nil {
		return
	}
	_ = async.Go(func() error {
		if err := procMessageBoxTimeoutW.Find(); err != nil {
			return nil
		}
		const flags = uintptr(0x00000000 | 0x00000040 | 0x00040000 | 0x00010000) // MB_OK | MB_ICONINFORMATION | MB_TOPMOST | MB_SETFOREGROUND
		_, _, _ = procMessageBoxTimeoutW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), flags, 0, 10000)
		return nil
	})
}

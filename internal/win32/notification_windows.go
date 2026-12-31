//go:build windows

package win32

import (
	"errors"
	"unicode/utf16"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	nifInfo             = 0x00000010
	niiFInfo            = 0x00000001
	niiFNoSound         = 0x00000010
	ninBalloonUserClick = 0x0405
)

// flashTaskbarButton draws attention the same way QQ does for a received
// message: the taskbar button (and caption when not minimized) flashes until
// the user brings this application to the foreground.
func flashTaskbarButton(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	info := flashInfo{
		size: uint32(unsafe.Sizeof(flashInfo{})),
		hwnd: hwnd,
		// FLASHW_ALL | FLASHW_TIMERNOFG: keep flashing until the window is
		// activated, rather than briefly flashing a fixed number of times.
		flags: flashwAll | flashwTimerNoForeground,
	}
	_, _, _ = procFlashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
}

// ShowNotification presents a Windows notification-area balloon using the
// application's existing tray icon. The icon is installed by go-view when the
// root window is created with WithTray.
func (p *Platform) ShowNotification(options system.NotificationOptions) error {
	if p == nil || p.trayHwnd == 0 || p.tray == nil || !p.trayAdded {
		return errors.New("goview: system notification requires a tray icon")
	}
	if !p.IsUIThread() {
		return errors.New("goview: system notification must run on the UI thread")
	}
	var data notifyIconData
	data.cbSize = uint32(unsafe.Sizeof(data))
	data.hWnd = p.trayHwnd
	data.uID = 1
	data.uFlags = nifInfo
	data.uTimeout = 8000
	data.dwInfoFlags = niiFInfo
	if options.Silent {
		data.dwInfoFlags |= niiFNoSound
	}
	title := options.Title
	if options.Subtitle != "" {
		title += " · " + options.Subtitle
	}
	copy(trim16(data.szInfoTitle[:]), utf16.Encode([]rune(title)))
	copy(trim16(data.szInfo[:]), utf16.Encode([]rune(options.Body)))
	if ret, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&data))); ret == 0 {
		return errors.New("goview: Windows rejected the notification")
	}
	flashTaskbarButton(p.trayHwnd)
	p.notificationMu.Lock()
	p.notificationLastID = options.ID
	p.notificationMu.Unlock()
	return nil
}

func trim16(buffer []uint16) []uint16 { return buffer[:len(buffer)-1] }

func (p *Platform) CloseNotification(id string) error {
	if p == nil {
		return nil
	}
	p.notificationMu.Lock()
	defer p.notificationMu.Unlock()
	if id == p.notificationLastID {
		p.notificationLastID = ""
	}
	return nil
}

func (p *Platform) ClearNotifications() error {
	if p == nil {
		return nil
	}
	p.notificationMu.Lock()
	p.notificationLastID = ""
	p.notificationMu.Unlock()
	return nil
}

func (p *Platform) SetNotificationClickHandler(handler func(id string)) bool {
	if p == nil {
		return false
	}
	p.notificationMu.Lock()
	p.notificationClick = handler
	p.notificationMu.Unlock()
	return true
}

func (p *Platform) dispatchNotificationClick() {
	p.notificationMu.Lock()
	handler, id := p.notificationClick, p.notificationLastID
	p.notificationMu.Unlock()
	if handler != nil && id != "" {
		handler(id)
	}
}

//go:build windows && (amd64 || arm64)

package win32

import (
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

func (p *Platform) SetMenu(items []system.MenuItem, handler func(int)) {
	if p == nil {
		return
	}
	p.menu = append([]system.MenuItem(nil), items...)
	p.menuHandler = handler
	if p.accelTable != 0 {
		procDestroyAcceleratorTable.Call(p.accelTable)
		p.accelTable = 0
	}
	if accelerators := buildWin32Accelerators(items); len(accelerators) > 0 {
		table, _, _ := procCreateAcceleratorTableW.Call(
			uintptr(unsafe.Pointer(&accelerators[0])),
			uintptr(len(accelerators)),
		)
		p.accelTable = table
	}
	win32RegistryMu.RLock()
	handles := make([]uintptr, 0, len(win32Registry))
	for hwnd, window := range win32Registry {
		if window != nil && window.menuless {
			continue
		}
		handles = append(handles, hwnd)
	}
	win32RegistryMu.RUnlock()
	for _, hwnd := range handles {
		p.applyMenu(hwnd)
	}
}

// SetTray installs or removes the notification-area icon.
func (p *Platform) SetTray(tray *system.Tray, handler func(int)) {
	if p == nil {
		return
	}
	if tray == nil {
		p.removeTray()
		p.tray = nil
		p.trayHandler = nil
		return
	}
	copied := *tray
	copied.Items = append([]system.MenuItem(nil), tray.Items...)
	p.tray = &copied
	p.trayHandler = handler
	if p.trayHwnd != 0 {
		p.updateTray()
	}
}

func (p *Platform) installTrayFor(hwnd uintptr) {
	if p == nil || hwnd == 0 || p.tray == nil || p.trayAdded {
		return
	}
	p.trayHwnd = hwnd
	p.updateTray()
}

func (p *Platform) updateTray() {
	if p == nil || p.trayHwnd == 0 || p.tray == nil {
		return
	}
	var data notifyIconData
	data.cbSize = uint32(unsafe.Sizeof(data))
	data.hWnd = p.trayHwnd
	data.uID = 1
	data.uFlags = nifMessage | nifIcon | nifTip
	data.uCallbackMessage = wmAppTray
	icon, _, _ := procLoadIconW.Call(0, idiApplication)
	data.hIcon = icon
	tip := utf16.Encode([]rune(p.tray.Tooltip))
	for i := 0; i < len(tip) && i < len(data.szTip)-1; i++ {
		data.szTip[i] = tip[i]
	}
	action := uintptr(nimAdd)
	if p.trayAdded {
		action = nimModify
	}
	if ret, _, _ := procShellNotifyIconW.Call(action, uintptr(unsafe.Pointer(&data))); ret != 0 {
		p.trayAdded = true
	}
}

func (p *Platform) removeTray() {
	if p == nil || p.trayHwnd == 0 || !p.trayAdded {
		return
	}
	var data notifyIconData
	data.cbSize = uint32(unsafe.Sizeof(data))
	data.hWnd = p.trayHwnd
	data.uID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
	p.trayAdded = false
}

func (p *Platform) handleTrayMessage(hwnd uintptr, event uint32) {
	if p != nil && event == ninBalloonUserClick {
		p.dispatchNotificationClick()
		return
	}
	if p == nil || p.tray == nil || p.trayHandler == nil || hwnd == 0 {
		return
	}
	const (
		wmLButtonUp   = 0x0202
		wmRButtonUp   = 0x0205
		wmContextMenu = 0x007B
	)
	if event != wmLButtonUp && event != wmRButtonUp && event != wmContextMenu {
		return
	}
	menu := buildWin32PopupMenu(p.tray.Items)
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	var cursor point
	if ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor))); ret == 0 {
		return
	}
	procSetForegroundWindow.Call(hwnd)
	command, _, _ := procTrackPopupMenu.Call(
		menu,
		// Anchor the popup to the cursor's bottom-right edge and keep it inside
		// the desktop work area. Without this, a tray icon near the taskbar
		// corner can open its menu partly off-screen, hiding lower items such
		// as 退出程序 behind the screen edge.
		tpmRightButton|tpmReturnCmd|tpmRightAlign|tpmBottomAlign|tpmWorkArea,
		uintptr(int32(cursor.x)),
		uintptr(int32(cursor.y)),
		0,
		hwnd,
		0,
	)
	if command != 0 {
		p.trayHandler(int(command))
	}
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
}

func (p *Platform) applyMenu(hwnd uintptr) {
	if p == nil || hwnd == 0 {
		return
	}
	if window := lookupWin32Window(hwnd); window != nil && window.menuless {
		return
	}
	handle := buildWin32Menu(p.menu)
	if handle == 0 {
		return
	}
	old := p.menuHandles[hwnd]
	procSetMenuW.Call(hwnd, handle)
	procDrawMenuBar.Call(hwnd)
	p.menuHandles[hwnd] = handle
	if old != 0 && old != handle {
		procDestroyMenu.Call(old)
	}
}

func buildWin32Menu(items []system.MenuItem) uintptr {
	return buildWin32MenuWithKind(items, false)
}

// Tray and context menus must be real popup menus. A menu bar created with
// CreateMenu can be tracked by Win32 but renders as an empty sliver on some
// Windows versions (notably with Chinese labels); CreatePopupMenu gives the
// popup its normal sizing and text metrics.
func buildWin32PopupMenu(items []system.MenuItem) uintptr {
	return buildWin32MenuWithKind(items, true)
}

func buildWin32MenuWithKind(items []system.MenuItem, popup bool) uintptr {
	var menu uintptr
	if popup {
		menu, _, _ = procCreatePopupMenu.Call()
	} else {
		menu, _, _ = procCreateMenu.Call()
	}
	if menu == 0 {
		return 0
	}
	for _, item := range items {
		if item.Hidden {
			continue
		}
		if item.Separator {
			procAppendMenuW.Call(menu, mfSeparator, 0, 0)
			continue
		}
		if len(item.Children) > 0 {
			submenu, _, _ := procCreatePopupMenu.Call()
			if submenu == 0 {
				continue
			}
			for _, child := range item.Children {
				appendWin32MenuItem(submenu, child)
			}
			label, _ := syscall.UTF16PtrFromString(item.Label)
			procAppendMenuW.Call(menu, mfPopup, submenu, uintptr(unsafe.Pointer(label)))
			continue
		}
		appendWin32MenuItem(menu, item)
	}
	return menu
}

func appendWin32MenuItem(menu uintptr, item system.MenuItem) {
	if item.Separator {
		procAppendMenuW.Call(menu, mfSeparator, 0, 0)
		return
	}
	if item.Hidden {
		return
	}
	if len(item.Children) > 0 {
		submenu, _, _ := procCreatePopupMenu.Call()
		if submenu == 0 {
			return
		}
		for _, child := range item.Children {
			appendWin32MenuItem(submenu, child)
		}
		label, _ := syscall.UTF16PtrFromString(item.Label)
		procAppendMenuW.Call(menu, mfPopup, submenu, uintptr(unsafe.Pointer(label)))
		return
	}
	flags := uint32(mfString)
	if item.Disabled {
		flags |= mfGrayed
	}
	if item.Checked {
		flags |= mfChecked
	}
	if item.Type == system.MenuItemRadio {
		flags |= mfRadioCheck
	}
	labelText := item.Label
	if shortcut := win32ShortcutLabel(item.Shortcut); shortcut != "" {
		labelText += "\t" + shortcut
	}
	label, _ := syscall.UTF16PtrFromString(labelText)
	procAppendMenuW.Call(menu, uintptr(flags), uintptr(item.ID), uintptr(unsafe.Pointer(label)))
}

func buildWin32Accelerators(items []system.MenuItem) []accel {
	var result []accel
	var walk func([]system.MenuItem)
	walk = func(items []system.MenuItem) {
		for _, item := range items {
			if len(item.Children) > 0 {
				walk(item.Children)
				continue
			}
			if item.ID == 0 || item.Disabled || item.Shortcut.Key == "" {
				continue
			}
			if item.Hidden {
				continue
			}
			key, ok := win32VirtualKey(item.Shortcut.Key)
			if !ok {
				continue
			}
			flags := uint16(fVirtKey)
			if item.Shortcut.Ctrl || item.Shortcut.Command {
				flags |= fControl
			}
			if item.Shortcut.Shift {
				flags |= fShift
			}
			if item.Shortcut.Alt {
				flags |= fAlt
			}
			result = append(result, accel{fVirt: flags, key: key, cmd: uint16(item.ID)})
		}
	}
	walk(items)
	return result
}

func win32VirtualKey(key string) (uint16, bool) {
	key = strings.TrimSpace(key)
	if key == "" {
		return 0, false
	}
	upper := strings.ToUpper(key)
	if runes := []rune(upper); len(runes) == 1 {
		value := runes[0]
		if value >= 'A' && value <= 'Z' || value >= '0' && value <= '9' {
			return uint16(value), true
		}
		switch value {
		case ';':
			return 0xBA, true
		case '=':
			return 0xBB, true
		case ',':
			return 0xBC, true
		case '-':
			return 0xBD, true
		case '.':
			return 0xBE, true
		case '/':
			return 0xBF, true
		case '`':
			return 0xC0, true
		case '[':
			return 0xDB, true
		case '\\':
			return 0xDC, true
		case ']':
			return 0xDD, true
		case '\'':
			return 0xDE, true
		}
		return 0, false
	}
	switch strings.ToLower(key) {
	case "backspace":
		return 0x08, true
	case "tab":
		return 0x09, true
	case "enter":
		return 0x0D, true
	case "escape":
		return 0x1B, true
	case "space":
		return 0x20, true
	case "pageup":
		return 0x21, true
	case "pagedown":
		return 0x22, true
	case "end":
		return 0x23, true
	case "home":
		return 0x24, true
	case "left":
		return 0x25, true
	case "up":
		return 0x26, true
	case "right":
		return 0x27, true
	case "down":
		return 0x28, true
	case "insert":
		return 0x2D, true
	case "delete":
		return 0x2E, true
	}
	if strings.HasPrefix(strings.ToLower(key), "f") {
		var number int
		digits := key[1:]
		if digits == "" {
			return 0, false
		}
		for _, r := range digits {
			if r < '0' || r > '9' {
				return 0, false
			}
			number = number*10 + int(r-'0')
			if number > 24 {
				return 0, false
			}
		}
		if number >= 1 {
			return uint16(0x70 + number - 1), true
		}
	}
	return 0, false
}

func win32ShortcutLabel(shortcut system.Shortcut) string {
	if shortcut.Key == "" {
		return ""
	}
	parts := make([]string, 0, 4)
	if shortcut.Ctrl || shortcut.Command {
		parts = append(parts, "Ctrl")
	}
	if shortcut.Shift {
		parts = append(parts, "Shift")
	}
	if shortcut.Alt {
		parts = append(parts, "Alt")
	}
	parts = append(parts, shortcutKeyLabel(shortcut.Key))
	return strings.Join(parts, "+")
}

func shortcutKeyLabel(key string) string {
	switch strings.ToLower(key) {
	case "enter":
		return "Enter"
	case "tab":
		return "Tab"
	case "escape":
		return "Esc"
	case "space":
		return "Space"
	case "backspace":
		return "Backspace"
	case "delete":
		return "Del"
	case "insert":
		return "Ins"
	case "pageup":
		return "PgUp"
	case "pagedown":
		return "PgDn"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "up":
		return "Up"
	case "down":
		return "Down"
	case "left":
		return "Left"
	case "right":
		return "Right"
	}
	return strings.ToUpper(key)
}

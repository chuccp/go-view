//go:build windows

package win32

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/chuccp/go-view/internal/system"
)

const (
	wmHotKey = 0x0312

	modAlt     = 0x0001
	modControl = 0x0002
	modShift   = 0x0004
	modWin     = 0x0008
)

type shortcutRegistration struct {
	id      int
	key     string
	handler func()
}

var (
	_ system.GlobalShortcutBackend = (*Platform)(nil)

	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
)

// RegisterGlobalShortcut registers a system-wide Win32 hotkey.
func (p *Platform) RegisterGlobalShortcut(
	shortcut system.Shortcut,
	handler func(),
) (system.GlobalShortcutHandle, error) {
	if p == nil {
		return nil, errors.New("goview: nil Win32 platform")
	}
	hwnd := p.hotkeyWindow()
	if hwnd == 0 {
		return nil, errors.New("goview: global shortcut requires an open window")
	}
	keyCode, ok := globalShortcutKey(shortcut.Key)
	if !ok {
		return nil, fmt.Errorf("goview: unsupported Windows shortcut key %q", shortcut.Key)
	}
	modifiers := uint32(0)
	if shortcut.Ctrl {
		modifiers |= modControl
	}
	if shortcut.Shift {
		modifiers |= modShift
	}
	if shortcut.Alt {
		modifiers |= modAlt
	}
	if shortcut.Command {
		modifiers |= modWin
	}
	key := fmt.Sprintf("%d:%d", modifiers, keyCode)
	p.shortcutMu.Lock()
	if p.shortcuts == nil {
		p.shortcuts = make(map[string]shortcutRegistration)
	}
	if _, exists := p.shortcuts[key]; exists {
		p.shortcutMu.Unlock()
		return nil, errors.New("goview: global shortcut already registered")
	}
	if p.nextShortcutID == 0 {
		p.nextShortcutID = 0x9000
	}
	id := p.nextShortcutID
	p.nextShortcutID++
	p.shortcuts[key] = shortcutRegistration{id: id, key: key, handler: handler}
	p.shortcutHwnd = hwnd
	p.shortcutMu.Unlock()
	if result, _, _ := procRegisterHotKey.Call(hwnd, uintptr(id), uintptr(modifiers), uintptr(keyCode)); result == 0 {
		p.shortcutMu.Lock()
		delete(p.shortcuts, key)
		p.shortcutMu.Unlock()
		return nil, errors.New("goview: RegisterHotKey failed")
	}
	var once sync.Once
	return win32ShortcutHandle(func() {
		once.Do(func() {
			p.shortcutMu.Lock()
			delete(p.shortcuts, key)
			p.shortcutMu.Unlock()
			procUnregisterHotKey.Call(hwnd, uintptr(id))
		})
	}), nil
}

func (p *Platform) hotkeyWindow() uintptr {
	win32RegistryMu.RLock()
	defer win32RegistryMu.RUnlock()
	if p != nil && p.activeHwnd != 0 {
		if _, exists := win32Registry[p.activeHwnd]; exists {
			return p.activeHwnd
		}
	}
	for hwnd := range win32Registry {
		return hwnd
	}
	return 0
}

func (p *Platform) dispatchGlobalShortcut(id uint32) {
	p.shortcutMu.Lock()
	var handler func()
	for _, registration := range p.shortcuts {
		if registration.id == int(id) {
			handler = registration.handler
			break
		}
	}
	p.shortcutMu.Unlock()
	if handler != nil {
		handler()
	}
}

func (p *Platform) clearGlobalShortcuts() {
	if p == nil {
		return
	}
	p.shortcutMu.Lock()
	registrations := p.shortcuts
	hwnd := p.shortcutHwnd
	p.shortcuts = nil
	p.shortcutHwnd = 0
	p.shortcutMu.Unlock()
	for _, registration := range registrations {
		procUnregisterHotKey.Call(hwnd, uintptr(registration.id))
	}
}

type win32ShortcutHandle func()

func (h win32ShortcutHandle) Close() error {
	h()
	return nil
}

func globalShortcutKey(key string) (uint16, bool) {
	key = strings.ToUpper(strings.TrimSpace(key))
	if len(key) == 1 {
		r := key[0]
		switch {
		case r >= 'A' && r <= 'Z':
			return uint16(r), true
		case r >= '0' && r <= '9':
			return uint16(r), true
		}
	}
	if len(key) >= 2 && len(key) <= 3 && key[0] == 'F' {
		number := 0
		for _, r := range key[1:] {
			if r < '0' || r > '9' {
				return 0, false
			}
			number = number*10 + int(r-'0')
		}
		if number >= 1 && number <= 24 {
			return uint16(0x70 + number - 1), true
		}
	}
	switch key {
	case "SPACE":
		return 0x20, true
	case "TAB":
		return 0x09, true
	case "ENTER":
		return 0x0D, true
	case "ESCAPE":
		return 0x1B, true
	}
	return 0, false
}

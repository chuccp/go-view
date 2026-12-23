//go:build linux

package x11

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/chuccp/go-view/internal/system"
)

const (
	lockMask = 1 << 1
	mod2Mask = 1 << 4
	mod4Mask = 1 << 6

	grabModeAsync = 1
)

type x11Grab struct {
	keycode   int32
	modifiers uint32
}

type x11Shortcut struct {
	keycode   byte
	modifiers uint32
	handler   func()
	grabs     []x11Grab
}

var _ system.GlobalShortcutBackend = (*Platform)(nil)

// RegisterGlobalShortcut grabs a key combination on the X11 root window.
func (p *Platform) RegisterGlobalShortcut(
	shortcut system.Shortcut,
	handler func(),
) (system.GlobalShortcutHandle, error) {
	if p == nil || p.display == 0 {
		return nil, errors.New("goview: nil X11 platform")
	}
	keyName := strings.ToLower(strings.TrimSpace(shortcut.Key))
	if len(shortcut.Key) > 1 && (shortcut.Key[0] == 'F' || shortcut.Key[0] == 'f') {
		keyName = strings.ToUpper(shortcut.Key)
	}
	keysym := xStringToKeysym(keyName)
	if keysym == 0 {
		return nil, fmt.Errorf("goview: unsupported X11 shortcut key %q", shortcut.Key)
	}
	keycode := xKeysymToKeycode(p.display, keysym)
	if keycode == 0 {
		return nil, fmt.Errorf("goview: no X11 keycode for %q", shortcut.Key)
	}
	modifiers := uint32(0)
	if shortcut.Ctrl {
		modifiers |= controlMask
	}
	if shortcut.Shift {
		modifiers |= shiftMask
	}
	if shortcut.Alt {
		modifiers |= mod1Mask
	}
	if shortcut.Command {
		modifiers |= mod4Mask
	}
	mapKey := fmt.Sprintf("%d:%d", modifiers, keycode)
	p.shortcutMu.Lock()
	if p.shortcuts == nil {
		p.shortcuts = make(map[string]x11Shortcut)
	}
	if _, exists := p.shortcuts[mapKey]; exists {
		p.shortcutMu.Unlock()
		return nil, errors.New("goview: global shortcut already registered")
	}
	variants := []uint32{
		modifiers,
		modifiers | lockMask,
		modifiers | mod2Mask,
		modifiers | lockMask | mod2Mask,
	}
	registration := x11Shortcut{
		keycode:   keycode,
		modifiers: modifiers,
		handler:   handler,
	}
	for _, variant := range variants {
		registration.grabs = append(registration.grabs, x11Grab{
			keycode: int32(keycode), modifiers: variant,
		})
		xGrabKey(
			p.display,
			int32(keycode),
			variant,
			p.root,
			1,
			grabModeAsync,
			grabModeAsync,
		)
	}
	p.shortcuts[mapKey] = registration
	p.shortcutMu.Unlock()
	xSync(p.display, 0)
	var once sync.Once
	return x11ShortcutHandle(func() {
		once.Do(func() {
			p.shortcutMu.Lock()
			delete(p.shortcuts, mapKey)
			p.shortcutMu.Unlock()
			for _, grab := range registration.grabs {
				xUngrabKey(p.display, grab.keycode, grab.modifiers, p.root)
			}
			xFlush(p.display)
		})
	}), nil
}

func (p *Platform) handleGlobalShortcut(keycode uint32, state uint32) {
	if p == nil {
		return
	}
	modifiers := state & (shiftMask | controlMask | mod1Mask | mod4Mask)
	p.shortcutMu.Lock()
	var handler func()
	for _, shortcut := range p.shortcuts {
		if uint32(shortcut.keycode) == keycode && shortcut.modifiers == modifiers {
			handler = shortcut.handler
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
	shortcuts := p.shortcuts
	p.shortcuts = nil
	p.shortcutMu.Unlock()
	for _, shortcut := range shortcuts {
		for _, grab := range shortcut.grabs {
			xUngrabKey(p.display, grab.keycode, grab.modifiers, p.root)
		}
	}
	if p.display != 0 {
		xFlush(p.display)
	}
}

type x11ShortcutHandle func()

func (h x11ShortcutHandle) Close() error {
	h()
	return nil
}

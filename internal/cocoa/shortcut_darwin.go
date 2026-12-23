//go:build darwin

package cocoa

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego"
)

const (
	eventClassKeyboard     uint32 = 0x6b657962 // 'keyb'
	eventHotKeyPressed     uint32 = 5
	eventParamDirectObject uint32 = 0x2d2d2d2d // '----'
	typeEventHotKeyID      uint32 = 0x686b6964 // 'hkid'
	globalShortcutSign     uint32 = 0x474f5549 // 'GOUI'

	cmdKey     uint32 = 1 << 8
	shiftKey   uint32 = 1 << 9
	optionKey  uint32 = 1 << 11
	controlKey uint32 = 1 << 12
)

type eventTypeSpec struct {
	eventClass uint32
	eventKind  uint32
}

type eventHotKeyID struct {
	signature uint32
	id        uint32
}

var (
	_ system.GlobalShortcutBackend = (*Platform)(nil)

	carbonOnce sync.Once
	carbonErr  error

	getApplicationEventTarget func() uintptr
	installEventHandler       func(uintptr, uintptr, uintptr, uintptr, uintptr, *uintptr) int32
	removeEventHandler        func(uintptr) int32
	registerEventHotKey       func(uint32, uint32, eventHotKeyID, uintptr, uint32, *uintptr) int32
	unregisterEventHotKey     func(uintptr) int32
	getEventParameter         func(uintptr, uint32, uint32, *uint32, uintptr, *uintptr, unsafe.Pointer) int32

	nextGlobalShortcutID atomic.Uint32
)

func ensureCarbonRuntime() error {
	carbonOnce.Do(func() {
		carbon, err := purego.Dlopen(
			"/System/Library/Frameworks/Carbon.framework/Carbon",
			purego.RTLD_NOW|purego.RTLD_GLOBAL,
		)
		if err != nil {
			carbonErr = err
			return
		}
		register := func(target any, name string) {
			if carbonErr != nil {
				return
			}
			symbol, err := purego.Dlsym(carbon, name)
			if err != nil {
				carbonErr = err
				return
			}
			purego.RegisterFunc(target, symbol)
		}
		register(&getApplicationEventTarget, "GetApplicationEventTarget")
		register(&installEventHandler, "InstallEventHandler")
		register(&removeEventHandler, "RemoveEventHandler")
		register(&registerEventHotKey, "RegisterEventHotKey")
		register(&unregisterEventHotKey, "UnregisterEventHotKey")
		register(&getEventParameter, "GetEventParameter")
	})
	return carbonErr
}

// RegisterGlobalShortcut registers a Carbon EventHotKey.
func (p *Platform) RegisterGlobalShortcut(
	shortcut system.Shortcut,
	handler func(),
) (system.GlobalShortcutHandle, error) {
	if p == nil {
		return nil, errors.New("goview: nil Cocoa platform")
	}
	if err := ensureCarbonRuntime(); err != nil {
		return nil, err
	}
	keyCode, ok := carbonKeyCode(shortcut.Key)
	if !ok {
		return nil, fmt.Errorf("goview: unsupported macOS shortcut key %q", shortcut.Key)
	}
	modifiers := uint32(0)
	if shortcut.Command {
		modifiers |= cmdKey
	}
	if shortcut.Shift {
		modifiers |= shiftKey
	}
	if shortcut.Alt {
		modifiers |= optionKey
	}
	if shortcut.Ctrl {
		modifiers |= controlKey
	}
	if err := p.ensureShortcutEventHandler(); err != nil {
		return nil, err
	}
	id := eventHotKeyID{signature: globalShortcutSign, id: nextGlobalShortcutID.Add(1)}
	var ref uintptr
	if status := registerEventHotKey(
		keyCode,
		modifiers,
		id,
		getApplicationEventTarget(),
		0,
		&ref,
	); status != 0 {
		return nil, fmt.Errorf("goview: RegisterEventHotKey failed (%d)", status)
	}
	p.shortcutsMu.Lock()
	if p.shortcuts == nil {
		p.shortcuts = make(map[uint32]func())
		p.hotkeys = make(map[uint32]uintptr)
	}
	p.shortcuts[id.id] = handler
	p.hotkeys[id.id] = ref
	p.shortcutsMu.Unlock()
	var once sync.Once
	return shortcutHandleFunc(func() error {
		once.Do(func() {
			p.shortcutsMu.Lock()
			delete(p.shortcuts, id.id)
			delete(p.hotkeys, id.id)
			p.shortcutsMu.Unlock()
			unregisterEventHotKey(ref)
		})
		return nil
	}), nil
}

func (p *Platform) ensureShortcutEventHandler() error {
	p.shortcutsMu.Lock()
	defer p.shortcutsMu.Unlock()
	if p.eventHandler != 0 {
		return nil
	}
	var eventType eventTypeSpec
	eventType.eventClass = eventClassKeyboard
	eventType.eventKind = eventHotKeyPressed
	callback := purego.NewCallback(func(_, eventRef, _ uintptr) int32 {
		var id eventHotKeyID
		status := getEventParameter(
			eventRef,
			eventParamDirectObject,
			typeEventHotKeyID,
			nil,
			uintptr(8),
			nil,
			unsafe.Pointer(&id),
		)
		if status != 0 {
			return -9874 // eventNotHandledErr
		}
		p.shortcutsMu.Lock()
		handler := p.shortcuts[id.id]
		p.shortcutsMu.Unlock()
		if handler == nil {
			return -9874
		}
		handler()
		return 0 // noErr
	})
	if status := installEventHandler(
		getApplicationEventTarget(),
		callback,
		1,
		uintptr(unsafe.Pointer(&eventType)),
		0,
		&p.eventHandler,
	); status != 0 {
		p.eventHandler = 0
		return fmt.Errorf("goview: InstallEventHandler failed (%d)", status)
	}
	return nil
}

func (p *Platform) clearGlobalShortcuts() {
	if p == nil {
		return
	}
	p.shortcutsMu.Lock()
	hotkeys := slices.Collect(maps.Values(p.hotkeys))
	p.hotkeys = nil
	p.shortcuts = nil
	handler := p.eventHandler
	p.eventHandler = 0
	p.shortcutsMu.Unlock()
	for _, ref := range hotkeys {
		unregisterEventHotKey(ref)
	}
	if handler != 0 {
		removeEventHandler(handler)
	}
}

type shortcutHandleFunc func() error

func (f shortcutHandleFunc) Close() error {
	if f == nil {
		return nil
	}
	return f()
}

func carbonKeyCode(key string) (uint32, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	codes := map[string]uint32{
		"a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7,
		"c": 8, "v": 9, "b": 11, "q": 12, "w": 13, "e": 14, "r": 15,
		"y": 16, "t": 17, "1": 18, "2": 19, "3": 20, "4": 21, "6": 22,
		"5": 23, "=": 24, "9": 25, "7": 26, "-": 27, "8": 28, "0": 29,
		"]": 30, "o": 31, "u": 32, "[": 33, "i": 34, "p": 35, "l": 37,
		"j": 38, "'": 39, "k": 40, ";": 41, "\\": 42, ",": 43, "/": 44,
		"n": 45, "m": 46, ".": 47, "tab": 48, "space": 49, "delete": 51,
		"escape": 53, "enter": 36,
		"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97,
		"f7": 98, "f8": 100, "f9": 101, "f10": 109, "f11": 103, "f12": 111,
	}
	code, ok := codes[key]
	return code, ok
}

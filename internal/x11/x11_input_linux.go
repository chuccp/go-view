//go:build linux

package x11

import (
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func (w *x11Window) handleKeyDown(event unsafe.Pointer) {
	keyEvent := (*xKeyEvent)(event)
	keySym := xLookupKeysym(event, 0)
	code, runeValue := mapKeySym(keySym)
	shift := keyEvent.State&shiftMask != 0
	ctrl := keyEvent.State&controlMask != 0
	alt := keyEvent.State&mod1Mask != 0
	var buffer [32]byte
	var ignored uintptr
	length := xLookupString(event, &buffer[0], int32(len(buffer)), &ignored, nil)
	if length > 0 {
		if value, size := decodeFirstRune(buffer[:length]); size > 0 {
			runeValue = value
		}
	}
	w.host.KeyDown(code, runeValue, shift, ctrl, alt)
	if !ctrl && !alt && length > 0 && printableText(buffer[:length]) {
		w.host.TextInputString(string(buffer[:length]))
	}
}

func printableText(data []byte) bool {
	r, size := decodeFirstRune(data)
	return size > 0 && r >= 0x20 && r != 0x7f
}

func (w *x11Window) handleKeyUp(event unsafe.Pointer) {
	keyEvent := (*xKeyEvent)(event)
	keySym := xLookupKeysym(event, 0)
	code, runeValue := mapKeySym(keySym)
	w.host.KeyUp(
		code,
		runeValue,
		keyEvent.State&shiftMask != 0,
		keyEvent.State&controlMask != 0,
		keyEvent.State&mod1Mask != 0,
	)
}

func mapKeySym(sym uintptr) (view.KeyCode, rune) {
	switch sym {
	case 0xff08:
		return view.KeyBackspace, 0
	case 0xff09:
		return view.KeyTab, 0
	case 0xff0d:
		return view.KeyEnter, 0
	case 0xff1b:
		return view.KeyEscape, 0
	case 0x20:
		return view.KeySpace, ' '
	case 0xff55:
		return view.KeyPageUp, 0
	case 0xff56:
		return view.KeyPageDown, 0
	case 0xff57:
		return view.KeyEnd, 0
	case 0xff50:
		return view.KeyHome, 0
	case 0xff51:
		return view.KeyLeft, 0
	case 0xff52:
		return view.KeyUp, 0
	case 0xff53:
		return view.KeyRight, 0
	case 0xff54:
		return view.KeyDown, 0
	case 0xffff:
		return view.KeyDelete, 0
	}
	if sym >= 0x61 && sym <= 0x7a {
		value := rune(sym)
		switch value {
		case 'a':
			return view.KeyA, value
		case 'c':
			return view.KeyC, value
		case 'v':
			return view.KeyV, value
		case 'x':
			return view.KeyX, value
		default:
			return 0, value
		}
	}
	return 0, rune(sym)
}

func decodeFirstRune(data []byte) (rune, int) {
	for i := 1; i <= len(data) && i <= 4; i++ {
		runes := []rune(string(data[:i]))
		if len(runes) == 1 && runes[0] != '\uFFFD' {
			return runes[0], i
		}
	}
	return 0, 0
}

func lookup(handle uintptr) *x11Window {
	registryMu.RLock()
	window := registry[handle]
	registryMu.RUnlock()
	return window
}

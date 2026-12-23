//go:build windows

package win32

import (
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procGetClipboardData = user32.NewProc("GetClipboardData")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalSize       = kernel32.NewProc("GlobalSize")
)

var _ system.Clipboard = (*Platform)(nil)

// clipboardWindow returns a live application window to act as the clipboard
// owner. EmptyClipboard requires a window owner for SetClipboardData to work.
func clipboardWindow() uintptr {
	win32RegistryMu.RLock()
	defer win32RegistryMu.RUnlock()
	for hwnd := range win32Registry {
		return hwnd
	}
	return 0
}

// clipboardPointer converts an address returned by GlobalLock. The memory is
// owned by the clipboard and stays valid until the clipboard is closed.
func clipboardPointer(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func openClipboard(owner uintptr) bool {
	for attempt := 0; attempt < 5; attempt++ {
		ret, _, err := procOpenClipboard.Call(owner)
		if ret != 0 {
			return true
		}
		if err != syscall.ERROR_ACCESS_DENIED {
			return false
		}
		// Clipboard history and other apps can briefly hold the clipboard.
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

// GetClipboardText returns the current CF_UNICODETEXT clipboard content.
func (p *Platform) GetClipboardText() (string, bool) {
	if p == nil {
		return "", false
	}
	owner := clipboardWindow()
	if owner == 0 || !openClipboard(owner) {
		return "", false
	}
	defer procCloseClipboard.Call()

	handle, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if handle == 0 {
		return "", false
	}
	ptr, _, _ := procGlobalLock.Call(handle)
	if ptr == 0 {
		return "", false
	}
	defer procGlobalUnlock.Call(handle)

	size, _, _ := procGlobalSize.Call(handle)
	if size < 2 {
		return "", true
	}
	chars := unsafe.Slice((*uint16)(clipboardPointer(ptr)), int(size/2))
	end := 0
	for end < len(chars) && chars[end] != 0 {
		end++
	}
	return string(utf16.Decode(chars[:end])), true
}

// SetClipboardText replaces the CF_UNICODETEXT clipboard content.
func (p *Platform) SetClipboardText(text string) bool {
	if p == nil {
		return false
	}
	utf, err := syscall.UTF16FromString(text)
	if err != nil {
		return false
	}
	owner := clipboardWindow()
	if owner == 0 || !openClipboard(owner) {
		return false
	}
	defer procCloseClipboard.Call()

	if ret, _, _ := procEmptyClipboard.Call(); ret == 0 {
		return false
	}
	size := uintptr(len(utf) * 2)
	handle, _, _ := procGlobalAlloc.Call(gmemMoveable, size)
	if handle == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(handle)
	if ptr == 0 {
		procGlobalFree.Call(handle)
		return false
	}
	copy(unsafe.Slice((*uint16)(clipboardPointer(ptr)), len(utf)), utf)
	procGlobalUnlock.Call(handle)

	if ret, _, _ := procSetClipboardData.Call(cfUnicodeText, handle); ret == 0 {
		procGlobalFree.Call(handle)
		return false
	}
	// The system owns the global memory after a successful SetClipboardData.
	return true
}

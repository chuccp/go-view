//go:build windows

package win32

import (
	"syscall"
	"unsafe"
)

const (
	hkcuPersonalize = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	hkeyCurrentUser = 0x80000001
	keyRead         = 0x20019
	regDWORD        = 4
)

var (
	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueEx = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")
)

// SystemDarkMode reports the current Windows apps dark-mode preference.
func (p *Platform) SystemDarkMode() bool {
	return systemDarkMode()
}

func systemDarkMode() bool {
	path, err := syscall.UTF16PtrFromString(hkcuPersonalize)
	if err != nil {
		return false
	}
	var key uintptr
	ret, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(path)),
		0,
		keyRead,
		uintptr(unsafe.Pointer(&key)),
	)
	if ret != 0 {
		return false
	}
	defer procRegCloseKey.Call(key)

	name, err := syscall.UTF16PtrFromString("AppsUseLightTheme")
	if err != nil {
		return false
	}
	var valueType uint32
	var value uint32
	size := uint32(unsafe.Sizeof(value))
	ret, _, _ = procRegQueryValueEx.Call(
		key,
		uintptr(unsafe.Pointer(name)),
		0,
		uintptr(unsafe.Pointer(&valueType)),
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&size)),
	)
	if ret != 0 || valueType != regDWORD || size < 4 {
		return false
	}
	return value == 0
}

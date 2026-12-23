//go:build darwin

package cocoa

import (
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/cstrings"
	"github.com/ebitengine/purego/objc"
)

func sendString(value string) uintptr {
	bytes := append([]byte(value), 0)
	result := sendID(
		objc.ID(objc.GetClass("NSString")),
		"stringWithUTF8String:",
		uintptr(unsafe.Pointer(&bytes[0])),
	)
	runtime.KeepAlive(bytes)
	return result
}

func nsErrorDescription(value uintptr) string {
	if value == 0 {
		return "unknown error"
	}
	description := sendObject(value, "localizedDescription")
	if description == 0 {
		return "unknown error"
	}
	return cstrings.NSStringToString(objc.ID(description))
}

func withMetalPool(fn func()) {
	if metalPoolPush == 0 || metalPoolPop == 0 {
		fn()
		return
	}
	// Autorelease pools are thread-local. purego calls into the C runtime via
	// runtime.cgocall, so the goroutine may migrate between push and pop; keep
	// the whole pool lifetime on one OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(metalPoolPush)
	if pool != 0 {
		defer purego.SyscallN(metalPoolPop, pool)
	}
	fn()
}

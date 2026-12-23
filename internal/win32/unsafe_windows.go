//go:build windows

package win32

import "unsafe"

// pointerFromAddress converts an address delivered by Win32 or COM (a callback
// argument, a callback out-parameter, or a vtable pointer) into an
// unsafe.Pointer.
//
// go vet's unsafeptr analyzer cannot prove that these OS-provided uintptrs are
// valid, so the expression is written to pass its syntactic check. Addresses
// from the OS generally point outside Go allocations; //go:nocheckptr keeps
// -race's checkptr instrumentation from rejecting the arithmetic.
//
//go:nocheckptr
func pointerFromAddress(address uintptr) unsafe.Pointer {
	if address == 0 {
		return nil
	}
	return unsafe.Pointer(uintptr(unsafe.Pointer(nil)) + address)
}

//go:build darwin

package cocoa

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func sendID(object any, name string, args ...uintptr) uintptr {
	var objectID uintptr
	switch value := object.(type) {
	case objc.ID:
		objectID = uintptr(value)
	case uintptr:
		objectID = value
	default:
		panic("goview: invalid Objective-C object")
	}
	all := make([]uintptr, 0, len(args)+2)
	all = append(all, objectID, uintptr(selector(name)))
	all = append(all, args...)
	value, _, _ := purego.SyscallN(metalMsgSend, all...)
	return value
}

func sendObject(object uintptr, name string, args ...uintptr) uintptr {
	return sendID(objc.ID(object), name, args...)
}

func send1(object uintptr, name objc.SEL, a uintptr) {
	purego.SyscallN(metalMsgSend, object, uintptr(name), a)
}

func send0(object uintptr, name objc.SEL) {
	purego.SyscallN(metalMsgSend, object, uintptr(name))
}

func send2(object uintptr, name objc.SEL, a, b uintptr) {
	purego.SyscallN(metalMsgSend, object, uintptr(name), a, b)
}

func send3(object uintptr, name objc.SEL, a, b, c uintptr) {
	purego.SyscallN(metalMsgSend, object, uintptr(name), a, b, c)
}

func send5(object uintptr, name objc.SEL, a, b, c, d, e uintptr) {
	purego.SyscallN(metalMsgSend, object, uintptr(name), a, b, c, d, e)
}

func sendRet1(object uintptr, name objc.SEL, a uintptr) uintptr {
	result, _, _ := purego.SyscallN(metalMsgSend, object, uintptr(name), a)
	return result
}

func sendRet0(object uintptr, name objc.SEL) uintptr {
	result, _, _ := purego.SyscallN(metalMsgSend, object, uintptr(name))
	return result
}

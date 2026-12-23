//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

const nsDragOperationCopy uint64 = 1

func registerDraggedTypes(view objc.ID) {
	types := objc.ID(objc.GetClass("NSMutableArray")).Send(
		selector("arrayWithCapacity:"),
		uint64(4),
	)
	for _, name := range []string{
		"public.file-url",
		"public.utf8-plain-text",
		"public.html",
		"public.png",
	} {
		types.Send(selector("addObject:"), nsString(name))
	}
	if view.Send(selector("respondsToSelector:"), selector("registerForDraggedTypes:")) != 0 {
		view.Send(selector("registerForDraggedTypes:"), types)
	}
}

func dragEntered(view objc.ID, _ objc.SEL, sender objc.ID) uint64 {
	window := lookup(viewHandle(view))
	if window == nil || window.host == nil || sender == 0 {
		return 0
	}
	host, ok := window.host.(system.DragDropHost)
	if !ok {
		return 0
	}
	data := draggingData(sender)
	x, y := draggingPoint(view, sender)
	if host.DragEnter(data, x, y) {
		return nsDragOperationCopy
	}
	return 0
}

func dragUpdated(view objc.ID, _ objc.SEL, sender objc.ID) uint64 {
	window := lookup(viewHandle(view))
	if window == nil || window.host == nil || sender == 0 {
		return 0
	}
	host, ok := window.host.(system.DragDropHost)
	if !ok {
		return 0
	}
	data := draggingData(sender)
	x, y := draggingPoint(view, sender)
	if host.DragOver(data, x, y) {
		return nsDragOperationCopy
	}
	return 0
}

func dragExited(view objc.ID, _ objc.SEL, _ objc.ID) {
	window := lookup(viewHandle(view))
	if window != nil && window.host != nil {
		if host, ok := window.host.(system.DragDropHost); ok {
			host.DragLeave()
		}
	}
}

func dragPrepare(objc.ID, objc.SEL, objc.ID) bool { return true }

func dragPerform(view objc.ID, _ objc.SEL, sender objc.ID) bool {
	window := lookup(viewHandle(view))
	if window == nil || window.host == nil || sender == 0 {
		return false
	}
	host, ok := window.host.(system.DragDropHost)
	if !ok {
		return false
	}
	data := draggingData(sender)
	x, y := draggingPoint(view, sender)
	return host.Drop(data, x, y)
}

func dragConclude(objc.ID, objc.SEL, objc.ID) {}

func draggingData(sender objc.ID) system.ClipboardData {
	pasteboard := sender.Send(selector("draggingPasteboard"))
	if pasteboard == 0 {
		return system.ClipboardData{}
	}
	data, _ := readPasteboardData(pasteboard, nil)
	return data
}

func draggingPoint(view, sender objc.ID) (float32, float32) {
	location := objc.Send[nsPoint](sender, selector("draggingLocation"))
	local := objc.Send[nsPoint](
		view,
		selector("convertPoint:fromView:"),
		location,
		objc.ID(0),
	)
	return float32(local.X), float32(local.Y)
}

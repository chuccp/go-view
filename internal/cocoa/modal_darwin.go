//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

var _ system.ModalWindowBackend = (*cocoaWindow)(nil)

// SetWindowModal presents the child as an AppKit sheet attached to parent.
func (w *cocoaWindow) SetWindowModal(parent system.Window, modal bool) bool {
	if w == nil || w.window == 0 {
		return false
	}
	parentWindow, ok := parent.(*cocoaWindow)
	if !ok || parentWindow == nil || parentWindow.window == 0 {
		return false
	}
	if modal {
		block := objc.NewBlock(func(objc.Block, int64) {})
		parentWindow.window.Send(
			selector("beginSheet:completionHandler:"),
			w.window,
			block,
		)
		// AppKit copies the completion handler for the sheet lifetime.
		block.Release()
		return true
	}
	parentWindow.window.Send(selector("endSheet:"), w.window)
	return true
}

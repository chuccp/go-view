//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

type viewState struct {
	trackingArea objc.ID
	marked       string
	selected     nsRange
}

var viewStates = make(map[uintptr]*viewState)
var accessibilityNodes = make(map[uint64]view.AccessibilityNode)
var accessibilityParents = make(map[uint64]objc.ID)

func stateFor(handle uintptr) *viewState {
	state := viewStates[handle]
	if state == nil {
		state = &viewState{selected: makeRange(0, 0)}
		viewStates[handle] = state
	}
	return state
}

func viewHandle(view objc.ID) uintptr {
	return objc.Send[uintptr](view, selector("handle"))
}

func viewMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selector("isFlipped"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: selector("acceptsFirstResponder"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: selector("acceptsFirstMouse:"), Fn: func(objc.ID, objc.SEL, objc.ID) bool { return true }},
		{Cmd: selector("drawRect:"), Fn: viewDrawRect},
		{Cmd: selector("updateTrackingAreas"), Fn: viewUpdateTrackingAreas},
		{Cmd: selector("cursorUpdate:"), Fn: viewCursorUpdate},
		{Cmd: selector("mouseMoved:"), Fn: viewMouseMoved},
		{Cmd: selector("mouseDragged:"), Fn: viewMouseMoved},
		{Cmd: selector("rightMouseDragged:"), Fn: viewMouseMoved},
		{Cmd: selector("otherMouseDragged:"), Fn: viewMouseMoved},
		{Cmd: selector("mouseExited:"), Fn: viewMouseExited},
		{Cmd: selector("mouseDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewMouseButton(self, event, true, view.MouseLeft)
		}},
		{Cmd: selector("rightMouseDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewMouseButton(self, event, true, view.MouseRight)
		}},
		{Cmd: selector("otherMouseDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewMouseButton(self, event, true, view.MouseMiddle)
		}},
		{Cmd: selector("mouseUp:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewMouseButton(self, event, false, view.MouseLeft)
		}},
		{Cmd: selector("rightMouseUp:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewMouseButton(self, event, false, view.MouseRight)
		}},
		{Cmd: selector("otherMouseUp:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewMouseButton(self, event, false, view.MouseMiddle)
		}},
		{Cmd: selector("scrollWheel:"), Fn: viewScrollWheel},
		{Cmd: selector("keyDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewKey(self, event, true)
		}},
		{Cmd: selector("keyUp:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			viewKey(self, event, false)
		}},
		{Cmd: selector("performKeyEquivalent:"), Fn: viewPerformKeyEquivalent},
		{Cmd: selector("viewDidChangeEffectiveAppearance"), Fn: viewAppearanceChanged},
		{Cmd: selector("isAccessibilityElement"), Fn: func(objc.ID, objc.SEL) bool { return false }},
		{Cmd: selector("accessibilityRole"), Fn: viewAccessibilityRole},
		{Cmd: selector("accessibilityChildren"), Fn: viewAccessibilityChildren},
		{Cmd: selector("insertText:replacementRange:"), Fn: viewInsertText},
		{Cmd: selector("setMarkedText:selectedRange:replacementRange:"), Fn: viewSetMarkedText},
		{Cmd: selector("unmarkText"), Fn: viewUnmarkText},
		{Cmd: selector("selectedRange"), Fn: viewSelectedRange},
		{Cmd: selector("markedRange"), Fn: viewMarkedRange},
		{Cmd: selector("hasMarkedText"), Fn: viewHasMarkedText},
		{Cmd: selector("attributedSubstringForProposedRange:actualRange:"), Fn: viewAttributedSubstring},
		{Cmd: selector("validAttributesForMarkedText"), Fn: viewValidAttributes},
		{Cmd: selector("firstRectForCharacterRange:actualRange:"), Fn: viewCaretRect},
		{Cmd: selector("characterIndexForPoint:"), Fn: viewCharacterIndexForPoint},
		{Cmd: selector("doCommandBySelector:"), Fn: func(objc.ID, objc.SEL, objc.SEL) {}},
		{Cmd: selector("goUIInvalidate:"), Fn: viewInvalidate},
		{Cmd: selector("goUIWake:"), Fn: viewWake},
		{Cmd: selector("goUIFrame:"), Fn: viewFrame},
		{Cmd: selector("goUITransparentHitTest:"), Fn: viewTransparentHitTest},
		{Cmd: selector("draggingEntered:"), Fn: dragEntered},
		{Cmd: selector("draggingUpdated:"), Fn: dragUpdated},
		{Cmd: selector("draggingExited:"), Fn: dragExited},
		{Cmd: selector("prepareForDragOperation:"), Fn: dragPrepare},
		{Cmd: selector("performDragOperation:"), Fn: dragPerform},
		{Cmd: selector("concludeDragOperation:"), Fn: dragConclude},
	}
}

func windowMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selector("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: selector("canBecomeMainWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
	}
}

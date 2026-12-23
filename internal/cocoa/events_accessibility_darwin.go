//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

func accessibilityElementMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selector("isAccessibilityElement"), Fn: func(objc.ID, objc.SEL) bool { return true }},
		{Cmd: selector("accessibilityRole"), Fn: accessibilityElementRole},
		{Cmd: selector("accessibilityLabel"), Fn: accessibilityElementLabel},
		{Cmd: selector("accessibilityValue"), Fn: accessibilityElementValue},
		{Cmd: selector("accessibilityHelp"), Fn: accessibilityElementHelp},
		{Cmd: selector("accessibilityFrame"), Fn: accessibilityElementFrame},
		{Cmd: selector("accessibilityParent"), Fn: accessibilityElementParent},
		{Cmd: selector("accessibilityPerformPress"), Fn: accessibilityElementPress},
		{Cmd: selector("accessibilityFocused"), Fn: accessibilityElementFocused},
		{Cmd: selector("setAccessibilityFocused:"), Fn: accessibilityElementSetFocused},
	}
}

func accessibilityHandle(element objc.ID) uint64 {
	return objc.Send[uint64](element, selector("handle"))
}

func viewAccessibilityRole(objc.ID, objc.SEL) objc.ID {
	return nsString("AXGroup")
}

func viewAccessibilityChildren(view objc.ID, _ objc.SEL) objc.ID {
	window := lookup(viewHandle(view))
	if window == nil || window.host == nil {
		return 0
	}
	provider, ok := window.host.(system.AccessibilityProvider)
	if !ok {
		return 0
	}
	nodes := provider.AccessibilityTree()
	array := objc.ID(objc.GetClass("NSMutableArray")).Send(selector("arrayWithCapacity:"), uint64(len(nodes)))
	for _, node := range nodes {
		accessibilityNodes[node.ID] = node
		accessibilityParents[node.ID] = view
		element := objc.ID(accessibilityClass).
			Send(selector("alloc")).
			Send(selector("init"))
		element.Send(selector("setHandle:"), node.ID)
		array.Send(selector("addObject:"), element)
		autorelease(element)
	}
	return array
}

func accessibilityNode(element objc.ID) (view.AccessibilityNode, bool) {
	node, ok := accessibilityNodes[accessibilityHandle(element)]
	return node, ok
}

func accessibilityElementRole(element objc.ID, _ objc.SEL) objc.ID {
	node, ok := accessibilityNode(element)
	if !ok {
		return nsString("AXGroup")
	}
	role := "AXGroup"
	switch node.Role {
	case view.AccessibilityButton:
		role = "AXButton"
	case view.AccessibilityStaticText:
		role = "AXStaticText"
	case view.AccessibilityTextField:
		role = "AXTextField"
	case view.AccessibilityCheckBox:
		role = "AXCheckBox"
	case view.AccessibilityRadioButton:
		role = "AXRadioButton"
	case view.AccessibilityImage:
		role = "AXImage"
	case view.AccessibilityPopupButton:
		role = "AXPopUpButton"
	}
	return nsString(role)
}

func accessibilityElementLabel(element objc.ID, _ objc.SEL) objc.ID {
	node, _ := accessibilityNode(element)
	return nsString(node.Label)
}

func accessibilityElementValue(element objc.ID, _ objc.SEL) objc.ID {
	node, _ := accessibilityNode(element)
	if node.Checkable {
		return objc.ID(objc.GetClass("NSNumber")).Send(selector("numberWithBool:"), node.Checked)
	}
	return nsString(node.Value)
}

func accessibilityElementHelp(element objc.ID, _ objc.SEL) objc.ID {
	node, _ := accessibilityNode(element)
	return nsString(node.Help)
}

func accessibilityElementFrame(element objc.ID, _ objc.SEL) nsRect {
	node, ok := accessibilityNode(element)
	parent := accessibilityParents[node.ID]
	if !ok || parent == 0 {
		return makeRect(0, 0, 0, 0)
	}
	viewRect := makeRect(
		float64(node.Frame.Left),
		float64(node.Frame.Top),
		float64(node.Frame.Right-node.Frame.Left),
		float64(node.Frame.Bottom-node.Frame.Top),
	)
	windowRect := objc.Send[nsRect](parent, selector("convertRect:toView:"), viewRect, objc.ID(0))
	window := parent.Send(selector("window"))
	if window == 0 {
		return windowRect
	}
	return objc.Send[nsRect](window, selector("convertRectToScreen:"), windowRect)
}

func accessibilityElementParent(element objc.ID, _ objc.SEL) objc.ID {
	return accessibilityParents[accessibilityHandle(element)]
}

func accessibilityElementPress(element objc.ID, _ objc.SEL) bool {
	node, _ := accessibilityNode(element)
	parent := accessibilityParents[node.ID]
	window := lookup(viewHandle(parent))
	if window == nil || window.host == nil {
		return false
	}
	if provider, ok := window.host.(system.AccessibilityProvider); ok {
		return provider.PerformAccessibilityAction(node.ID, "press")
	}
	return false
}

func accessibilityElementFocused(element objc.ID, _ objc.SEL) bool {
	node, _ := accessibilityNode(element)
	return node.Focused
}

func accessibilityElementSetFocused(element objc.ID, _ objc.SEL, focused bool) {
	if !focused {
		return
	}
	node, _ := accessibilityNode(element)
	parent := accessibilityParents[node.ID]
	window := lookup(viewHandle(parent))
	if window == nil || window.host == nil {
		return
	}
	if provider, ok := window.host.(system.AccessibilityProvider); ok {
		provider.PerformAccessibilityAction(node.ID, "focus")
	}
}

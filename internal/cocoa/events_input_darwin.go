//go:build darwin

package cocoa

import (
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

func viewDrawRect(view objc.ID, _ objc.SEL, dirty nsRect) {
	window := lookup(viewHandle(view))
	if window == nil || window.host == nil {
		return
	}
	if window.metal != nil {
		width, height, scale := window.Metrics()
		metalDebug("viewDrawRect metal size=%vx%v scale=%v", width, height, scale)
		window.metal.resize(width, height, scale)
		if builder, ok := window.host.(system.SceneHost); ok && window.metalScene != nil {
			if window.measureCanvas == nil ||
				window.measureDensity != scale ||
				window.measureCanvas.measure == nil {
				if window.measureCanvas != nil {
					window.measureCanvas.dispose()
				}
				window.measureCanvas = newSceneMeasureCanvas(scale, !window.transparent)
				window.measureDensity = scale
			}
			if window.measureCanvas != nil && window.measureCanvas.measure != nil {
				scene := builder.BuildFrame(window.measureCanvas)
				if scene != nil {
					window.metalScene.publish(scene)
					window.markTransparentHitMaskDirty()
					return
				}
			}
		}
		window.metal.Render(window.host)
		window.markTransparentHitMaskDirty()
		return
	}
	graphics := objc.ID(objc.GetClass("NSGraphicsContext")).Send(selector("currentContext"))
	if graphics == 0 {
		return
	}
	context := objc.Send[uintptr](graphics, selector("CGContext"))
	if context == 0 {
		return
	}
	if window.transparent {
		cgContextClearRect(context, cgRect{
			Origin: cgPoint{X: dirty.Origin.X, Y: dirty.Origin.Y},
			Size: cgSize{
				Width:  dirty.Size.Width,
				Height: dirty.Size.Height,
			},
		})
	}
	invoke(window.handle, func(window *cocoaWindow) {
		window.host.Paint(canvas{context: context, transparent: window.transparent})
		window.markTransparentHitMaskDirty()
	})
}

func viewTransparentHitTest(view objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(viewHandle(view), func(window *cocoaWindow) {
		window.updateTransparentHitTest()
	})
}

func viewUpdateTrackingAreas(view objc.ID, _ objc.SEL) {
	view.SendSuper(selector("updateTrackingAreas"))
	state := stateFor(viewHandle(view))
	if state.trackingArea != 0 {
		view.Send(selector("removeTrackingArea:"), state.trackingArea)
		state.trackingArea = 0
	}
	options := uint64(nsTrackingMouseEnteredAndExited |
		nsTrackingMouseMoved |
		nsTrackingCursorUpdate |
		nsTrackingActiveInKeyWindow |
		nsTrackingInVisibleRect)
	state.trackingArea = objc.ID(objc.GetClass("NSTrackingArea")).
		Send(selector("alloc")).
		Send(
			selector("initWithRect:options:owner:userInfo:"),
			makeRect(0, 0, 0, 0),
			options,
			view,
			objc.ID(0),
		)
	view.Send(selector("addTrackingArea:"), state.trackingArea)
	autorelease(state.trackingArea)
}

func eventPoint(view, event objc.ID) nsPoint {
	point := objc.Send[nsPoint](event, selector("locationInWindow"))
	return objc.Send[nsPoint](
		view,
		selector("convertPoint:fromView:"),
		point,
		objc.ID(0),
	)
}

func viewMouseMoved(view objc.ID, _ objc.SEL, event objc.ID) {
	point := eventPoint(view, event)
	invoke(viewHandle(view), func(window *cocoaWindow) {
		window.host.MouseMove(float32(point.X), float32(point.Y))
	})
}

func viewCursorUpdate(view objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(viewHandle(view), func(window *cocoaWindow) {
		window.applyCursor()
	})
}

func viewMouseExited(view objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(viewHandle(view), func(window *cocoaWindow) {
		window.host.MouseLeave()
	})
}

func viewMouseButton(view objc.ID, event objc.ID, down bool, button view.MouseButton) {
	point := eventPoint(view, event)
	invoke(viewHandle(view), func(window *cocoaWindow) {
		if down {
			window.host.MouseDown(float32(point.X), float32(point.Y), button)
			return
		}
		window.host.MouseUp(float32(point.X), float32(point.Y), button)
	})
}

func viewScrollWheel(view objc.ID, _ objc.SEL, event objc.ID) {
	point := eventPoint(view, event)
	dx := objc.Send[float64](event, selector("scrollingDeltaX"))
	dy := -objc.Send[float64](event, selector("scrollingDeltaY"))
	if !objc.Send[bool](event, selector("hasPreciseScrollingDeltas")) {
		dy = -dy
	}
	invoke(viewHandle(view), func(window *cocoaWindow) {
		window.host.MouseWheel(float32(point.X), float32(point.Y), float32(dx), float32(dy))
	})
}

var macKeyCodes = map[uint16]view.KeyCode{
	51:  view.KeyBackspace,
	48:  view.KeyTab,
	36:  view.KeyEnter,
	76:  view.KeyEnter,
	53:  view.KeyEscape,
	49:  view.KeySpace,
	116: view.KeyPageUp,
	121: view.KeyPageDown,
	119: view.KeyEnd,
	115: view.KeyHome,
	123: view.KeyLeft,
	126: view.KeyUp,
	124: view.KeyRight,
	125: view.KeyDown,
	117: view.KeyDelete,
	0:   view.KeyA,
	6:   view.KeyZ,
	8:   view.KeyC,
	9:   view.KeyV,
	7:   view.KeyX,
	16:  view.KeyY,
}

func keyNeedsInterpretation(code uint16) bool {
	switch code {
	case 36, 48, 51, 53, 115, 116, 117, 119, 121, 123, 124, 125, 126:
		return true
	default:
		return false
	}
}

func viewKey(view objc.ID, event objc.ID, down bool) {
	handle := viewHandle(view)
	modifiers := objc.Send[uint64](event, selector("modifierFlags"))
	shift := modifiers&nsEventModifierShift != 0
	ctrl := modifiers&(nsEventModifierControl|nsEventModifierCommand) != 0
	alt := modifiers&nsEventModifierOption != 0
	keyCode := objc.Send[uint16](event, selector("keyCode"))
	code, mapped := macKeyCodes[keyCode]
	if !mapped {
		code = 0
	}
	characters := stringFromID(event.Send(selector("characters")))
	runeValue := rune(0)
	for _, value := range characters {
		runeValue = value
		break
	}

	invoke(handle, func(window *cocoaWindow) {
		if down {
			window.host.KeyDown(code, runeValue, shift, ctrl, alt)
			return
		}
		window.host.KeyUp(code, runeValue, shift, ctrl, alt)
	})

	if !down {
		return
	}
	state := stateFor(handle)
	if state.marked == "" && (ctrl || keyNeedsInterpretation(keyCode) || characters == "") {
		return
	}
	events := objc.ID(objc.GetClass("NSArray")).
		Send(selector("arrayWithObject:"), event)
	view.Send(selector("interpretKeyEvents:"), events)
}

func viewPerformKeyEquivalent(view objc.ID, _ objc.SEL, event objc.ID) bool {
	modifiers := objc.Send[uint64](event, selector("modifierFlags"))
	keyCode := objc.Send[uint16](event, selector("keyCode"))
	if modifiers&nsEventModifierCommand == 0 {
		return false
	}
	switch keyCode {
	case 0, 7, 8, 9:
		viewKey(view, event, true)
		return true
	default:
		return false
	}
}

func viewAppearanceChanged(view objc.ID, _ objc.SEL) {
	invoke(viewHandle(view), func(window *cocoaWindow) {
		window.host.SystemThemeChanged(systemDarkMode())
	})
}

func viewInsertText(view objc.ID, _ objc.SEL, value objc.ID, _ nsRange) {
	text := inputText(value)
	if text == "" {
		return
	}
	state := stateFor(viewHandle(view))
	state.marked = ""
	state.selected = makeRange(uint64(len([]rune(text))), 0)
	invoke(viewHandle(view), func(window *cocoaWindow) {
		window.host.TextInputString(text)
	})
}

func viewSetMarkedText(view objc.ID, _ objc.SEL, value objc.ID, selected, _ nsRange) {
	text := inputText(value)
	handle := viewHandle(view)
	state := stateFor(handle)
	state.marked = text
	state.selected = selected
	prefixRunes := []rune(text)
	if selected.Location < uint64(len(prefixRunes)) {
		prefixRunes = prefixRunes[:selected.Location]
	}
	cursor := len(prefixRunes)
	invoke(handle, func(window *cocoaWindow) {
		window.host.Composition(text, cursor)
	})
}

func viewUnmarkText(view objc.ID, _ objc.SEL) {
	handle := viewHandle(view)
	stateFor(handle).marked = ""
	invoke(handle, func(window *cocoaWindow) {
		window.host.Composition("", 0)
	})
}

func viewSelectedRange(view objc.ID, _ objc.SEL) nsRange {
	return stateFor(viewHandle(view)).selected
}

func viewMarkedRange(view objc.ID, _ objc.SEL) nsRange {
	state := stateFor(viewHandle(view))
	if state.marked == "" {
		return makeRange(nsNotFound, 0)
	}
	return makeRange(0, uint64(len([]rune(state.marked))))
}

func viewHasMarkedText(view objc.ID, _ objc.SEL) bool {
	return stateFor(viewHandle(view)).marked != ""
}

func viewAttributedSubstring(objc.ID, objc.SEL, nsRange, unsafe.Pointer) objc.ID {
	return 0
}

func viewValidAttributes(objc.ID, objc.SEL) objc.ID {
	return objc.ID(objc.GetClass("NSArray")).Send(selector("array"))
}

func viewCaretRect(view objc.ID, _ objc.SEL, characterRange nsRange, actualRange unsafe.Pointer) nsRect {
	handle := viewHandle(view)
	window := lookup(handle)
	if window == nil {
		return makeRect(0, 0, 0, 0)
	}
	provider, ok := window.host.(interface {
		CaretRect() (float32, float32, float32, float32, bool)
	})
	if !ok {
		return makeRect(0, 0, 0, 0)
	}
	x, y, width, height, ok := provider.CaretRect()
	if !ok {
		return makeRect(0, 0, 0, 0)
	}
	if actualRange != nil {
		*(*nsRange)(actualRange) = characterRange
	}
	viewRect := makeRect(float64(x), float64(y), max(float64(width), 1), max(float64(height), 1))
	windowRect := objc.Send[nsRect](view, selector("convertRect:toView:"), viewRect, objc.ID(0))
	return objc.Send[nsRect](window.window, selector("convertRectToScreen:"), windowRect)
}

func viewCharacterIndexForPoint(objc.ID, objc.SEL, nsPoint) uint64 {
	return 0
}

func inputText(value objc.ID) string {
	if value == 0 {
		return ""
	}
	attributedClass := objc.GetClass("NSAttributedString")
	if attributedClass != 0 && value.Send(selector("isKindOfClass:"), attributedClass) != 0 {
		value = value.Send(selector("string"))
	}
	return stringFromID(value)
}

func viewInvalidate(view objc.ID, _ objc.SEL, _ objc.ID) {
	view.Send(selector("setNeedsDisplay:"), true)
}

func viewWake(view objc.ID, _ objc.SEL, _ objc.ID) {
	view.Send(selector("setNeedsDisplay:"), true)
}

func viewFrame(view objc.ID, _ objc.SEL, _ objc.ID) {
	runViewFrame(view)
}

func runViewFrame(objc.ID) {
	runSharedDisplayFrame()
}

func runSharedDisplayFrame() {
	sharedDisplayDriver.Lock()
	link := sharedDisplayDriver.link
	sharedDisplayDriver.Unlock()
	if link != nil {
		link.pending.Store(false)
	}
	for _, handle := range sharedDisplayDriver.handles() {
		invoke(handle, func(window *cocoaWindow) {
			if provider, ok := window.host.(system.FrameHost); ok {
				provider.DisplayFrame()
			}
			if window.view != 0 {
				window.view.Send(selector("setNeedsDisplay:"), true)
			}
		})
	}
}

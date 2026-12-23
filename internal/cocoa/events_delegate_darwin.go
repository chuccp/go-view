//go:build darwin

package cocoa

import (
	"maps"
	"slices"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/cstrings"
	"github.com/ebitengine/purego/objc"
)

func windowDelegateMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selector("windowDidResize:"), Fn: windowDidResize},
		{Cmd: selector("windowDidChangeBackingProperties:"), Fn: windowDidResize},
		{Cmd: selector("windowDidMove:"), Fn: windowDidMove},
		{Cmd: selector("windowDidBecomeKey:"), Fn: windowDidBecomeKey},
		{Cmd: selector("windowDidResignKey:"), Fn: windowDidResignKey},
		{Cmd: selector("windowDidMiniaturize:"), Fn: windowDidMiniaturize},
		{Cmd: selector("windowDidDeminiaturize:"), Fn: windowDidDeminiaturize},
		{Cmd: selector("windowDidEnterFullScreen:"), Fn: windowDidEnterFullScreen},
		{Cmd: selector("windowDidExitFullScreen:"), Fn: windowDidExitFullScreen},
		{Cmd: selector("windowShouldClose:"), Fn: windowShouldClose},
	}
}

func windowDidMove(delegate objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(delegateHandle(delegate), func(window *cocoaWindow) {
		if window == nil || window.host == nil {
			return
		}
		if mover, ok := window.host.(system.WindowMoveHost); ok {
			x, y, _, _ := window.WindowBounds()
			mover.Moved(x, y)
		}
	})
}

func delegateHandle(delegate objc.ID) uintptr {
	return objc.Send[uintptr](delegate, selector("handle"))
}

func windowDidResize(delegate objc.ID, _ objc.SEL, _ objc.ID) {
	window := lookup(delegateHandle(delegate))
	if window == nil || window.host == nil {
		return
	}
	bounds := objc.Send[nsRect](window.view, selector("bounds"))
	scale := objc.Send[float64](window.window, selector("backingScaleFactor"))
	if bounds.Size.Width > 0 && bounds.Size.Height > 0 {
		window.host.Resize(
			float32(bounds.Size.Width),
			float32(bounds.Size.Height),
			float32(max(scale, 1)),
		)
		window.notifyWindowState()
	}
}

func windowDidBecomeKey(delegate objc.ID, _ objc.SEL, _ objc.ID) {
	window := lookup(delegateHandle(delegate))
	if window == nil || window.host == nil {
		return
	}
	window.window.Send(selector("makeFirstResponder:"), window.view)
	window.host.Activate(true)
}

func windowDidResignKey(delegate objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(delegateHandle(delegate), func(window *cocoaWindow) {
		window.host.Activate(false)
	})
}

func windowDidMiniaturize(delegate objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(delegateHandle(delegate), func(window *cocoaWindow) {
		window.host.Visible(false)
		window.notifyWindowState()
	})
}

func windowDidDeminiaturize(delegate objc.ID, _ objc.SEL, notification objc.ID) {
	invoke(delegateHandle(delegate), func(window *cocoaWindow) {
		window.host.Visible(true)
		window.notifyWindowState()
	})
	windowDidResize(delegate, 0, notification)
}

func windowDidEnterFullScreen(delegate objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(delegateHandle(delegate), func(window *cocoaWindow) {
		window.notifyWindowState()
	})
}

func windowDidExitFullScreen(delegate objc.ID, _ objc.SEL, _ objc.ID) {
	invoke(delegateHandle(delegate), func(window *cocoaWindow) {
		window.notifyWindowState()
	})
}

func windowShouldClose(delegate objc.ID, _ objc.SEL, _ objc.ID) bool {
	invoke(delegateHandle(delegate), func(window *cocoaWindow) {
		window.host.CloseRequested()
	})
	return false
}

func applicationDelegateMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selector("showAbout:"), Fn: showAbout},
		{Cmd: selector("closeKeyWindow:"), Fn: closeKeyWindow},
		{Cmd: selector("quitGoUI:"), Fn: quitGoUI},
		{Cmd: selector("menuAction:"), Fn: menuAction},
		{Cmd: selector("contextMenuAction:"), Fn: contextMenuAction},
		{Cmd: selector("trayAction:"), Fn: trayAction},
		{Cmd: selector("stopGoUI:"), Fn: stopGoUI},
		{Cmd: selector("applicationShouldTerminate:"), Fn: applicationShouldTerminate},
	}
}

func trayAction(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if sender == 0 || trayHandler == nil {
		return
	}
	id := objc.Send[int64](sender, selector("tag"))
	if id > 0 {
		trayHandler(int(id))
	}
}

func menuAction(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if sender == 0 || customMenuHandler == nil {
		return
	}
	id := objc.Send[int64](sender, selector("tag"))
	if id > 0 {
		customMenuHandler(int(id))
	}
}

func contextMenuAction(_ objc.ID, _ objc.SEL, sender objc.ID) {
	if sender == 0 || contextMenuHandler == nil {
		return
	}
	id := objc.Send[int64](sender, selector("tag"))
	contextMenuHandler(int(id))
}

func stopGoUI(_ objc.ID, _ objc.SEL, _ objc.ID) {
	app := application()
	app.Send(selector("stop:"), objc.ID(0))
	event := objc.ID(objc.GetClass("NSEvent")).Send(
		selector("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		uint64(15),
		nsPoint{},
		uint64(0),
		float64(0),
		int64(0),
		objc.ID(0),
		int16(0),
		int64(0),
		int64(0),
	)
	if event != 0 {
		app.Send(selector("postEvent:atStart:"), event, true)
	}
}

func showAbout(_ objc.ID, _ objc.SEL, _ objc.ID) {
	appName := "go-view"
	processInfo := objc.ID(objc.GetClass("NSProcessInfo")).Send(selector("processInfo"))
	if name := processInfo.Send(selector("processName")); name != 0 {
		appName = stringFromID(name)
	}
	alert := objc.ID(objc.GetClass("NSAlert")).Send(selector("new"))
	alert.Send(selector("setMessageText:"), nsString(appName))
	alert.Send(
		selector("setInformativeText:"),
		nsString("Android-style desktop UI built with Go and native AppKit."),
	)
	alert.Send(selector("addButtonWithTitle:"), nsString("OK"))
	alert.Send(selector("runModal"))
	autorelease(alert)
}

func closeKeyWindow(_ objc.ID, _ objc.SEL, _ objc.ID) {
	keyWindow := application().Send(selector("keyWindow"))
	if keyWindow == 0 {
		return
	}
	for _, window := range windowSnapshot() {
		if window.window == keyWindow {
			invoke(window.handle, func(window *cocoaWindow) {
				window.host.CloseRequested()
			})
			return
		}
	}
}

func quitGoUI(_ objc.ID, _ objc.SEL, _ objc.ID) {
	windows := windowSnapshot()
	if len(windows) == 0 {
		application().Send(selector("terminate:"), objc.ID(0))
		return
	}
	for _, window := range windows {
		invoke(window.handle, func(window *cocoaWindow) {
			window.host.CloseRequested()
		})
	}
}

func applicationShouldTerminate(_ objc.ID, _ objc.SEL, _ objc.ID) uint {
	windows := windowSnapshot()
	if len(windows) == 0 {
		return nsTerminateNow
	}
	for _, window := range windows {
		invoke(window.handle, func(window *cocoaWindow) {
			window.host.CloseRequested()
		})
	}
	return nsTerminateCancel
}

func windowSnapshot() []*cocoaWindow {
	registryMu.RLock()
	defer registryMu.RUnlock()
	windows := make([]*cocoaWindow, 0, len(registry))
	return slices.AppendSeq(windows, maps.Values(registry))
}

func systemDarkMode() bool {
	if ensureAppKitRuntime() != nil {
		return false
	}
	appearance := application().Send(selector("effectiveAppearance"))
	if appearance == 0 {
		return false
	}
	name := appearance.Send(selector("name"))
	return cstrings.NSStringToString(name) == "NSAppearanceNameDarkAqua"
}

//go:build linux

package x11

import (
	"maps"
	"slices"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func (p *Platform) handleEvent(anyEvent *xAnyEvent) {
	if anyEvent == nil {
		return
	}
	if p != nil && anyEvent.Window == p.root {
		if anyEvent.Type == keyPress {
			event := (*xKeyEvent)(unsafe.Pointer(anyEvent))
			p.handleGlobalShortcut(event.Button, event.State)
		}
		return
	}
	window := lookup(uintptr(anyEvent.Window))
	if window == nil {
		return
	}
	switch anyEvent.Type {
	case expose:
		event := (*xExposeEvent)(unsafe.Pointer(anyEvent))
		if event.Count == 0 {
			window.dirty.Store(true)
		}
	case configureNotify:
		event := (*xConfigureEvent)(unsafe.Pointer(anyEvent))
		oldX, oldY := window.x, window.y
		window.x, window.y = int(event.X), int(event.Y)
		window.width, window.height = float32(event.Width), float32(event.Height)
		window.host.Resize(float32(event.Width), float32(event.Height), 1)
		if oldX != window.x || oldY != window.y {
			if mover, ok := window.host.(system.WindowMoveHost); ok {
				mover.Moved(window.x, window.y)
			}
		}
		window.dirty.Store(true)
	case mapNotify:
		window.visible = true
		window.host.Visible(true)
	case unmapNotify:
		window.visible = false
		window.host.Visible(false)
	case focusIn:
		window.active = true
		window.host.Activate(true)
	case focusOut:
		window.active = false
		window.host.Activate(false)
	case leaveNotify:
		window.host.MouseLeave()
	case motionNotify:
		event := (*xButtonEvent)(unsafe.Pointer(anyEvent))
		window.host.MouseMove(float32(event.X), float32(event.Y))
	case buttonPress, buttonRelease:
		event := (*xButtonEvent)(unsafe.Pointer(anyEvent))
		if anyEvent.Type == buttonPress && (event.Button == 4 || event.Button == 5) {
			dy := float32(1)
			if event.Button == 4 {
				dy = -1
			}
			window.host.MouseWheel(float32(event.X), float32(event.Y), 0, dy)
			break
		}
		button := view.MouseLeft
		if event.Button == 2 {
			button = view.MouseMiddle
		} else if event.Button == 3 {
			button = view.MouseRight
		}
		if anyEvent.Type == buttonPress {
			window.host.MouseDown(float32(event.X), float32(event.Y), button)
		} else {
			window.host.MouseUp(float32(event.X), float32(event.Y), button)
		}
	case keyPress, keyRelease:
		event := (*xKeyEvent)(unsafe.Pointer(anyEvent))
		if anyEvent.Type == keyPress {
			window.handleKeyDown(unsafe.Pointer(event))
		} else {
			window.handleKeyUp(unsafe.Pointer(event))
		}
	case clientMessage:
		event := (*xClientMessageEvent)(unsafe.Pointer(anyEvent))
		if p != nil && uintptr(event.Data[0]) == p.deleteAtom {
			window.host.CloseRequested()
		}
	case destroyNotify:
		window.destroyed()
	}
}

func (p *Platform) paintDirty() {
	registryMu.RLock()
	windows := slices.AppendSeq(make([]*x11Window, 0, len(registry)), maps.Values(registry))
	registryMu.RUnlock()
	for _, window := range windows {
		if window.dirty.Swap(false) {
			window.paint()
		}
	}
}

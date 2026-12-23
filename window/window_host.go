package window

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"sync"

	"github.com/chuccp/go-view/device"
	"github.com/chuccp/go-view/internal/system"
	publicsystem "github.com/chuccp/go-view/system"
	"github.com/chuccp/go-view/view"
)

var errNoResources = errors.New("goview: no resources configured; use UI.ResDir or UI.ResFS")

// windowHost is the application-wide state shared by all windows.
type windowHost struct {
	ctx                context.Context
	app                Application
	appContext         *ApplicationContext
	resources          *view.Resources
	theme              *view.Theme
	themeSet           bool
	lightTheme         *view.Theme
	darkTheme          *view.Theme
	themeStyleLight    string
	themeStyleDark     string
	themeMode          ThemeMode
	themeModeSet       bool
	locale             string
	title              string
	platform           system.Backend
	debugMode          bool
	onPanic            func(recovered any)
	dependencies       *DependencyRegistry
	workers            *workerManager
	devices            *device.Manager
	screens            *publicsystem.ScreenManager
	notifications      *publicsystem.NotificationManager
	shell              *publicsystem.ShellManager
	power              *publicsystem.PowerManager
	shortcuts          *publicsystem.GlobalShortcutManager
	clipboardMgr       *publicsystem.ClipboardManager
	adapters           *AdapterRegistry
	windowStateStore   WindowStateStore
	windowStates       map[string]WindowStateData
	windowStatesLoaded bool
	root               *windowCore
	roots              []*windowCore
	active             *windowCore
	menu               *Menu
	menuCommands       map[int]MenuAction
	trayCommands       map[int]MenuAction
	registry           map[string]func() Window

	navMu    sync.Mutex
	navQueue []navigationRequest
	pumping  bool
	closing  bool
}

func (h *windowHost) quit() {
	if h != nil && h.platform != nil {
		h.platform.Quit()
	}
}

func (h *windowHost) addRoot(root *windowCore) {
	if h == nil || root == nil {
		return
	}
	h.roots = append(h.roots, root)
	if h.root == nil || h.root.destroyed {
		h.root = root
	}
}

func (h *windowHost) removeRoot(root *windowCore) {
	if h == nil || root == nil {
		return
	}
	for i, candidate := range h.roots {
		if candidate == root {
			h.roots = append(h.roots[:i], h.roots[i+1:]...)
			break
		}
	}
	if h.root == root {
		h.root = nil
	}
	if len(h.roots) > 0 {
		if h.root == nil || h.root.destroyed || h.root.finishing {
			h.root = h.roots[0]
		}
		return
	}
	h.root = nil
	h.navMu.Lock()
	h.closing = true
	h.navQueue = nil
	h.navMu.Unlock()
	h.quit()
}

func (h *windowHost) scheduler() *windowCore {
	if h == nil {
		return nil
	}
	if h.root != nil && !h.root.destroyed && !h.root.finishing {
		return h.root
	}
	for _, root := range h.roots {
		if root != nil && !root.destroyed && !root.finishing {
			h.root = root
			return root
		}
	}
	return nil
}

func (h *windowHost) rootSnapshot() []*windowCore {
	if h == nil {
		return nil
	}
	return append([]*windowCore(nil), h.roots...)
}

func (h *windowHost) clipboard() system.Clipboard {
	if h == nil || h.platform == nil {
		return nil
	}
	clipboard, _ := h.platform.(system.Clipboard)
	return clipboard
}

func (c *windowCore) clipboard() system.Clipboard {
	if c == nil {
		return nil
	}
	if c.appHost != nil {
		return c.appHost.clipboard()
	}
	return nil
}

func (h *windowHost) reportPanic(recovered any) {
	if h == nil {
		return
	}
	if h.onPanic != nil {
		h.onPanic(recovered)
		return
	}
	fmt.Fprintf(os.Stderr, "goview: panic: %v\n%s", recovered, debug.Stack())
	if h.platform != nil {
		h.platform.Quit()
	}
}

func (h *windowHost) setActive(window *windowCore) {
	if h == nil {
		return
	}
	if window != nil && (window.destroyed || window.finishing) {
		return
	}
	h.active = window
}

func (h *windowHost) applicationContext() *ApplicationContext {
	if h == nil {
		return nil
	}
	if h.appContext == nil {
		h.appContext = &ApplicationContext{
			host:    h,
			Context: h.context(),
		}
	}
	return h.appContext
}

func (h *windowHost) context() context.Context {
	if h == nil || h.ctx == nil {
		return context.Background()
	}
	return h.ctx
}

func (h *windowHost) applicationContextFor(ctx context.Context) *ApplicationContext {
	if h == nil {
		return nil
	}
	return &ApplicationContext{host: h, Context: ctx}
}

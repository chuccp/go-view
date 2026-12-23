//go:build darwin

package cocoa

import (
	"errors"
	"sync"
	"sync/atomic"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

var (
	registryMu sync.RWMutex
	registry   = make(map[uintptr]*cocoaWindow)
	nextHandle atomic.Uint64
)

// Platform owns the Cocoa application and its main run loop.
type Platform struct {
	closed        bool
	running       bool
	quitRequested bool
	powerHandler  func(system.PowerEvent)
	powerTokens   []objc.ID
	shortcutsMu   sync.Mutex
	shortcuts     map[uint32]func()
	hotkeys       map[uint32]uintptr
	eventHandler  uintptr
}

type cocoaWindow struct {
	handle              uintptr
	host                system.Host
	window              objc.ID
	view                objc.ID
	delegate            objc.ID
	nativeViews         map[uint64]objc.ID
	nativeViewRevisions map[uint64]uint64
	nativeVideoPlayers  map[uint64]objc.ID
	nativeVideoSources  map[uint64]string
	windowStateHandler  func(system.WindowState)
	lastWindowState     system.WindowState
	windowStateKnown    bool
	resizable           bool
	hiddenTitleBar      bool
	cursorShape         system.CursorShape
	metal               *metalRenderer
	metalScene          *metalSceneLoop
	measureCanvas       *sceneMeasureCanvas
	measureDensity      float32
	transparent         bool
	ignoreMouse         bool
	mouseIgnored        bool
	hitMask             *bitmapCanvas
	hitMaskDirty        bool
	hitTimer            objc.ID
}

// RendererInfo reports the current CoreGraphics-backed renderer.
func (w *cocoaWindow) RendererInfo() system.RendererInfo {
	if w != nil && w.metal != nil {
		return system.RendererInfo{Backend: "AppKit Metal", Accelerated: true}
	}
	return system.RendererInfo{Backend: "AppKit CoreGraphics"}
}

var (
	_ system.Backend                  = (*Platform)(nil)
	_ system.Window                   = (*cocoaWindow)(nil)
	_ system.TransparentWindowBackend = (*Platform)(nil)
	_ system.SystemThemeProvider      = (*Platform)(nil)
	_ system.Clipboard                = (*Platform)(nil)
	_ system.MenuBackend              = (*Platform)(nil)
	_ system.TrayBackend              = (*Platform)(nil)
	_ system.AccessibilityAnnouncer   = (*Platform)(nil)
	_ system.CaretProvider            = (*cocoaWindow)(nil)
	_ system.CursorSetter             = (*cocoaWindow)(nil)
	_ system.RectInvalidator          = (*cocoaWindow)(nil)
	_ system.NativeViewBackend        = (*cocoaWindow)(nil)
)

// SupportsTransparentWindows reports AppKit per-pixel alpha support.
// HasNativeWindowMenu reports that AppKit already installs the Window menu.
func (p *Platform) HasNativeWindowMenu() bool { return true }

func (p *Platform) SupportsTransparentWindows() bool {
	return p != nil
}

// New initializes NSApplication and its menu. It must run on the process main
// thread, which also becomes the Cocoa run-loop thread.
func New() (system.Backend, error) {
	if err := ensureAppKitRuntime(); err != nil {
		return nil, err
	}
	if !isMainThread() {
		return nil, errors.New("goview: the Cocoa backend must start on the main thread")
	}
	return &Platform{}, nil
}

// CreateWindow creates a hidden AppKit window. The Window layer shows it after
// OnCreate has finished.
func (p *Platform) CreateWindow(host system.Host, opts system.Options) (system.Window, error) {
	if p == nil || host == nil {
		return nil, errors.New("goview: invalid Cocoa window")
	}
	if err := ensureAppKitRuntime(); err != nil {
		return nil, err
	}
	handle := uintptr(nextHandle.Add(1))
	hiddenTitleBar := opts.HideTitleBar && !opts.Frameless
	windowID, err := newCocoaWindow(opts)
	if err != nil {
		return nil, err
	}
	view, err := newCocoaContentView(handle, opts)
	if err != nil {
		windowID.Send(selector("release"))
		return nil, err
	}
	delegate, err := newCocoaWindowDelegate(handle, view, windowID)
	if err != nil {
		return nil, err
	}

	window := &cocoaWindow{
		handle:              handle,
		host:                host,
		window:              windowID,
		view:                view,
		delegate:            delegate,
		nativeViews:         make(map[uint64]objc.ID),
		nativeViewRevisions: make(map[uint64]uint64),
		nativeVideoPlayers:  make(map[uint64]objc.ID),
		nativeVideoSources:  make(map[uint64]string),
		resizable:           opts.Resizable,
		hiddenTitleBar:      hiddenTitleBar,
		transparent:         opts.Transparent,
		hitMaskDirty:        opts.Transparent,
	}
	scale := objc.Send[float64](windowID, selector("backingScaleFactor"))
	metalRenderer, metalErr := tryMetalRenderer(view, opts.Width, opts.Height, scale, opts.Transparent)
	if metalErr != nil && rendererPreference() == "gpu" {
		window.Destroy()
		return nil, metalErr
	}
	window.metal = metalRenderer
	if metalRenderer != nil {
		window.metalScene = newMetalSceneLoop(window, metalRenderer)
		window.metalScene.start()
	}
	if opts.MinWidth > 0 || opts.MinHeight > 0 {
		window.SetMinimumSize(opts.MinWidth, opts.MinHeight)
	}
	if opts.MaxWidth > 0 || opts.MaxHeight > 0 {
		window.SetMaximumSize(opts.MaxWidth, opts.MaxHeight)
	}
	registryMu.Lock()
	registry[handle] = window
	registryMu.Unlock()

	if parent, ok := opts.Parent.(*cocoaWindow); ok {
		parentFrame := objc.Send[nsRect](parent.window, selector("frame"))
		if opts.CenterParent {
			frame := objc.Send[nsRect](windowID, selector("frame"))
			windowID.Send(
				selector("setFrameOrigin:"),
				nsPoint{
					X: parentFrame.Origin.X + (parentFrame.Size.Width-frame.Size.Width)/2,
					Y: parentFrame.Origin.Y + (parentFrame.Size.Height-frame.Size.Height)/2,
				},
			)
		} else if opts.Cascade {
			windowID.Send(
				selector("setFrameOrigin:"),
				nsPoint{X: parentFrame.Origin.X + 24, Y: parentFrame.Origin.Y - 24},
			)
		} else {
			windowID.Send(selector("center"))
		}
	} else {
		windowID.Send(selector("center"))
	}
	if window.transparent {
		window.startTransparentTracking()
	}
	return window, nil
}

func newCocoaWindow(opts system.Options) (objc.ID, error) {
	style := nsWindowStyleTitled | nsWindowStyleClosable | nsWindowStyleMiniaturizable
	if opts.Resizable {
		style |= nsWindowStyleResizable
	}
	if opts.HideTitleBar || opts.Frameless {
		style |= nsWindowStyleFullSizeContentView
	}
	if opts.Frameless {
		style &^= nsWindowStyleTitled | nsWindowStyleClosable | nsWindowStyleMiniaturizable
	}
	windowID := objc.ID(windowClass).
		Send(selector("alloc")).
		Send(
			selector("initWithContentRect:styleMask:backing:defer:"),
			makeRect(0, 0, float64(opts.Width), float64(opts.Height)),
			style,
			nsBackingStoreBuffered,
			false,
		)
	if windowID == 0 {
		return 0, errors.New("goview: failed to create NSWindow")
	}
	windowID.Send(selector("setReleasedWhenClosed:"), false)
	windowID.Send(selector("setTitle:"), nsString(opts.Title))
	windowID.Send(selector("setTabbingMode:"), nsTabbingModeDisallowed)
	windowID.Send(selector("setAcceptsMouseMovedEvents:"), true)
	if opts.Transparent {
		windowID.Send(selector("setOpaque:"), false)
		windowID.Send(
			selector("setBackgroundColor:"),
			objc.ID(objc.GetClass("NSColor")).Send(selector("clearColor")),
		)
		windowID.Send(selector("setHasShadow:"), false)
	}
	if opts.HideTitleBar || opts.Frameless {
		windowID.Send(selector("setTitlebarAppearsTransparent:"), true)
		windowID.Send(selector("setTitleVisibility:"), nsWindowTitleHidden)
	}
	if opts.Frameless {
		for button := uintptr(0); button < 3; button++ {
			standard := windowID.Send(selector("standardWindowButton:"), button)
			if standard != 0 {
				standard.Send(selector("setHidden:"), true)
			}
		}
	}
	return windowID, nil
}

func newCocoaContentView(handle uintptr, opts system.Options) (objc.ID, error) {
	view := objc.ID(viewClass).
		Send(selector("alloc")).
		Send(
			selector("initWithFrame:"),
			makeRect(0, 0, float64(opts.Width), float64(opts.Height)),
		)
	if view == 0 {
		return 0, errors.New("goview: failed to create NSView")
	}
	retain(view)
	view.Send(selector("setHandle:"), handle)
	registerDraggedTypes(view)
	return view, nil
}

func newCocoaWindowDelegate(handle uintptr, view, windowID objc.ID) (objc.ID, error) {
	windowID.Send(selector("setContentView:"), view)
	windowID.Send(selector("setInitialFirstResponder:"), view)
	delegate := objc.ID(windowDelegateClass).
		Send(selector("alloc")).
		Send(selector("init"))
	if delegate == 0 {
		autorelease(view)
		windowID.Send(selector("release"))
		return 0, errors.New("goview: failed to create NSWindow delegate")
	}
	retain(delegate)
	delegate.Send(selector("setHandle:"), handle)
	windowID.Send(selector("setDelegate:"), delegate)
	return delegate, nil
}

func (p *Platform) Run() error {
	if p == nil {
		return errors.New("goview: nil Cocoa platform")
	}
	if err := ensureAppKitRuntime(); err != nil {
		return err
	}
	p.running = true
	defer func() { p.running = false }()
	if p.quitRequested {
		return nil
	}
	application().Send(selector("run"))
	return nil
}

func (p *Platform) Quit() {
	if p == nil {
		return
	}
	if !p.running {
		p.quitRequested = true
	}
	performOnMainThread(applicationDelegate, "stopGoUI:")
}

func (p *Platform) Close() {
	if p != nil {
		p.clearPowerObservers()
		p.clearGlobalShortcuts()
		p.closed = true
	}
}

func (p *Platform) IsUIThread() bool {
	return isMainThread()
}

func (p *Platform) SystemDarkMode() bool {
	return systemDarkMode()
}

func (p *Platform) GetClipboardText() (string, bool) {
	if err := ensureAppKitRuntime(); err != nil {
		return "", false
	}
	pasteboard := objc.ID(objc.GetClass("NSPasteboard")).Send(selector("generalPasteboard"))
	value := pasteboard.Send(
		selector("stringForType:"),
		nsString("public.utf8-plain-text"),
	)
	if value == 0 {
		return "", false
	}
	return stringFromID(value), true
}

func (p *Platform) SetClipboardText(text string) bool {
	if err := ensureAppKitRuntime(); err != nil {
		return false
	}
	pasteboard := objc.ID(objc.GetClass("NSPasteboard")).Send(selector("generalPasteboard"))
	pasteboard.Send(selector("clearContents"))
	return objc.Send[bool](
		pasteboard,
		selector("setString:forType:"),
		nsString(text),
		nsString("public.utf8-plain-text"),
	)
}

// SetMenu installs the application menu bar and its command handler.
func (p *Platform) SetMenu(items []system.MenuItem, handler func(id int)) {
	SetMenu(items, handler)
}

// SetTray installs or removes the system tray/status item.
func (p *Platform) SetTray(tray *system.Tray, handler func(id int)) {
	SetTray(tray, handler)
}

// Announce posts a VoiceOver announcement to the key window.
func (p *Platform) Announce(text string, priority view.AccessibilityAnnouncementPriority) bool {
	if p == nil || text == "" || postAccessibility == nil {
		return false
	}
	window := windowSnapshot()
	target := objc.ID(0)
	for _, candidate := range window {
		if candidate.window != 0 && candidate.view != 0 &&
			candidate.window.Send(selector("isKeyWindow")) != 0 {
			target = candidate.view
			break
		}
	}
	if target == 0 && len(window) > 0 && window[0].view != 0 {
		target = window[0].view
	}
	if target == 0 {
		target = application()
	}
	userInfo := objc.ID(objc.GetClass("NSMutableDictionary")).Send(selector("dictionary"))
	userInfo.Send(
		selector("setObject:forKey:"),
		nsString(text),
		nsString("NSAccessibilityAnnouncementKey"),
	)
	priorityValue := int64(1)
	if priority == view.AccessibilityAnnouncementAssertive {
		priorityValue = 2
	}
	userInfo.Send(
		selector("setObject:forKey:"),
		objc.ID(objc.GetClass("NSNumber")).Send(selector("numberWithInteger:"), priorityValue),
		nsString("NSAccessibilityPriorityKey"),
	)
	postAccessibility(
		target,
		nsString("NSAccessibilityAnnouncementRequestedNotification"),
		userInfo,
	)
	return true
}

func (w *cocoaWindow) Show() {
	if w == nil || w.window == 0 {
		return
	}
	w.makeKeyAndShow()
}

func (w *cocoaWindow) makeKeyAndShow() {
	activateApplication()
	w.window.Send(selector("makeKeyAndOrderFront:"), objc.ID(0))
	w.window.Send(selector("orderFrontRegardless"))
	w.window.Send(selector("makeFirstResponder:"), w.view)
}

func activateApplication() {
	app := application()
	if current := objc.ID(objc.GetClass("NSRunningApplication")).Send(
		selector("currentApplication"),
	); current != 0 {
		// NSApplicationActivateAllWindows | NSApplicationActivateIgnoringOtherApps
		current.Send(selector("activateWithOptions:"), uint64(3))
	}
	app.Send(selector("activateIgnoringOtherApps:"), true)
}

// ShowInactive orders the window to the front without activating the app.
func (w *cocoaWindow) ShowInactive() {
	if w == nil || w.window == 0 {
		return
	}
	w.window.Send(selector("orderFrontRegardless"))
}

func (w *cocoaWindow) Hide() {
	if w != nil && w.window != 0 {
		w.window.Send(selector("orderOut:"), objc.ID(0))
	}
}

func (w *cocoaWindow) Focus() {
	if w == nil || w.window == 0 {
		return
	}
	w.makeKeyAndShow()
}

func (w *cocoaWindow) SetTitle(title string) {
	if w != nil && w.window != 0 {
		w.window.Send(selector("setTitle:"), nsString(title))
	}
}

func (w *cocoaWindow) SetSize(width, height int) {
	if w != nil && w.window != 0 && width > 0 && height > 0 {
		w.window.Send(
			selector("setContentSize:"),
			nsSize{Width: float64(width), Height: float64(height)},
		)
	}
}

func (w *cocoaWindow) SetPosition(x, y int) {
	if w == nil || w.window == 0 {
		return
	}
	screens := objc.ID(objc.GetClass("NSScreen")).Send(selector("screens"))
	primary := screens.Send(selector("firstObject"))
	if primary == 0 {
		return
	}
	screenFrame := objc.Send[nsRect](primary, selector("frame"))
	frame := objc.Send[nsRect](w.window, selector("frame"))
	w.window.Send(
		selector("setFrameOrigin:"),
		nsPoint{
			X: float64(x),
			Y: screenFrame.Origin.Y + screenFrame.Size.Height - float64(y) - frame.Size.Height,
		},
	)
}

func (w *cocoaWindow) Invalidate() {
	if w == nil || w.view == 0 {
		return
	}
	if isMainThread() {
		w.view.Send(selector("setNeedsDisplay:"), true)
		return
	}
	performOnMainThread(w.view, "goUIInvalidate:")
}

// InvalidateRect marks one DIP rectangle for repaint.
func (w *cocoaWindow) InvalidateRect(region view.Rect) {
	if w == nil || w.view == 0 || region.Right <= region.Left || region.Bottom <= region.Top {
		return
	}
	if !isMainThread() {
		w.Invalidate()
		return
	}
	w.view.Send(
		selector("setNeedsDisplayInRect:"),
		makeRect(
			float64(region.Left),
			float64(region.Top),
			float64(region.Right-region.Left),
			float64(region.Bottom-region.Top),
		),
	)
}

func (w *cocoaWindow) Wake() {
	if w == nil || w.view == 0 {
		return
	}
	performOnMainThread(w.view, "goUIWake:")
}

// SetAnimationActive starts or stops display-refresh frame callbacks.
func (w *cocoaWindow) SetAnimationActive(active bool) {
	if w == nil || w.view == 0 {
		return
	}
	sharedDisplayDriver.setActive(w.handle, active)
}

func (w *cocoaWindow) Destroy() {
	if w == nil {
		return
	}
	w.stopTransparentTracking()
	sharedDisplayDriver.setActive(w.handle, false)
	if w.metalScene != nil {
		w.metalScene.close()
		w.metalScene = nil
	}
	if w.measureCanvas != nil {
		w.measureCanvas.dispose()
		w.measureCanvas = nil
	}
	if w.metal != nil {
		w.metal.release()
		w.metal = nil
	}
	w.destroyNativeViews()
	registryMu.Lock()
	delete(registry, w.handle)
	registryMu.Unlock()
	delete(viewStates, w.handle)
	if w.window != 0 {
		w.window.Send(selector("setDelegate:"), objc.ID(0))
		w.window.Send(selector("setContentView:"), objc.ID(0))
		w.window.Send(selector("orderOut:"), objc.ID(0))
		w.window.Send(selector("close"))
	}
	autorelease(w.view)
	autorelease(w.delegate)
	autorelease(w.window)
	w.view = 0
	w.delegate = 0
	w.window = 0
}

func (w *cocoaWindow) Metrics() (width, height, density float32) {
	if w == nil || w.view == 0 {
		return 0, 0, 1
	}
	bounds := objc.Send[nsRect](w.view, selector("bounds"))
	density = float32(objc.Send[float64](w.window, selector("backingScaleFactor")))
	if density <= 0 {
		density = 1
	}
	return float32(bounds.Size.Width), float32(bounds.Size.Height), density
}

func (w *cocoaWindow) CaretRect() (x, y, width, height float32, ok bool) {
	if w == nil || w.host == nil {
		return 0, 0, 0, 0, false
	}
	provider, ok := w.host.(system.CaretProvider)
	if !ok {
		return 0, 0, 0, 0, false
	}
	return provider.CaretRect()
}

func lookup(handle uintptr) *cocoaWindow {
	registryMu.RLock()
	window := registry[handle]
	registryMu.RUnlock()
	return window
}

func invoke(handle uintptr, fn func(*cocoaWindow)) {
	window := lookup(handle)
	if window == nil || window.host == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			window.host.ReportPanic(recovered)
		}
	}()
	fn(window)
}

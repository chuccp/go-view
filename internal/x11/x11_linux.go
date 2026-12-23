//go:build linux

// Package x11 implements the experimental pure Go Linux window backend.
package x11

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego"
)

const (
	keyPressMask         = 1 << 0
	keyReleaseMask       = 1 << 1
	buttonPressMask      = 1 << 2
	buttonReleaseMask    = 1 << 3
	enterWindowMask      = 1 << 4
	leaveWindowMask      = 1 << 5
	pointerMotionMask    = 1 << 6
	exposureMask         = 1 << 15
	visibilityChangeMask = 1 << 16
	structureNotifyMask  = 1 << 17
	focusChangeMask      = 1 << 21
	eventMask            = keyPressMask | keyReleaseMask | buttonPressMask |
		buttonReleaseMask | enterWindowMask | leaveWindowMask | pointerMotionMask |
		exposureMask | visibilityChangeMask | structureNotifyMask | focusChangeMask

	keyPress        = 2
	keyRelease      = 3
	buttonPress     = 4
	buttonRelease   = 5
	motionNotify    = 6
	focusIn         = 9
	focusOut        = 10
	leaveNotify     = 11
	expose          = 12
	destroyNotify   = 17
	unmapNotify     = 18
	mapNotify       = 19
	configureNotify = 22
	clientMessage   = 33

	shiftMask   = 1 << 0
	controlMask = 1 << 2
	mod1Mask    = 1 << 3
	zPixmap     = 2
)

type xAnyEvent struct {
	Type      int32
	_         int32
	Serial    uintptr
	SendEvent int32
	_         int32
	Display   uintptr
	Window    uintptr
}

type xButtonEvent struct {
	xAnyEvent
	Root       uintptr
	Subwindow  uintptr
	Time       uintptr
	X, Y       int32
	XRoot      int32
	YRoot      int32
	State      uint32
	Button     uint32
	SameScreen int32
}

type xKeyEvent struct {
	xButtonEvent
}

type xExposeEvent struct {
	xAnyEvent
	X, Y          int32
	Width, Height int32
	Count         int32
}

type xConfigureEvent struct {
	xAnyEvent
	X, Y          int32
	Width, Height int32
	BorderWidth   int32
	Above         uintptr
	Override      int32
}

type xClientMessageEvent struct {
	xAnyEvent
	MessageType uintptr
	Format      int32
	_           int32
	Data        [5]int64
}

type xImage struct {
	Width          int32
	Height         int32
	XOffset        int32
	Format         int32
	Data           unsafe.Pointer
	ByteOrder      int32
	BitmapUnit     int32
	BitmapBitOrder int32
	BitmapPad      int32
	Depth          int32
	BytesPerLine   int32
	BitsPerPixel   int32
	RedMask        uintptr
	GreenMask      uintptr
	BlueMask       uintptr
	OpaqueData     unsafe.Pointer
	Funcs          [6]uintptr
}

var (
	xOpenDisplay         func(string) uintptr
	xCloseDisplay        func(uintptr) int32
	xDefaultScreen       func(uintptr) int32
	xRootWindow          func(uintptr, int32) uintptr
	xDefaultVisual       func(uintptr, int32) uintptr
	xDefaultDepth        func(uintptr, int32) int32
	xDisplayWidth        func(uintptr, int32) int32
	xDisplayHeight       func(uintptr, int32) int32
	xCreateSimpleWindow  func(uintptr, uintptr, int32, int32, uint32, uint32, uint32, uintptr, uintptr) uintptr
	xDestroyWindow       func(uintptr, uintptr) int32
	xCreateFontCursor    func(uintptr, uint32) uintptr
	xDefineCursor        func(uintptr, uintptr, uintptr) int32
	xFreeCursor          func(uintptr, uintptr) int32
	xMapRaised           func(uintptr, uintptr) int32
	xUnmapWindow         func(uintptr, uintptr) int32
	xMoveWindow          func(uintptr, uintptr, int32, int32) int32
	xResizeWindow        func(uintptr, uintptr, uint32, uint32) int32
	xStoreName           func(uintptr, uintptr, string) int32
	xSelectInput         func(uintptr, uintptr, uint32) int32
	xCreateGC            func(uintptr, uintptr, uintptr, uintptr) uintptr
	xFreeGC              func(uintptr, uintptr) int32
	xCreateImage         func(uintptr, uintptr, uint32, int32, int32, unsafe.Pointer, uint32, uint32, int32, int32) uintptr
	xDestroyImage        func(uintptr) int32
	xPutImage            func(uintptr, uintptr, uintptr, uintptr, int32, int32, int32, int32, uint32, uint32) int32
	xFlush               func(uintptr) int32
	xSync                func(uintptr, int32) int32
	xPending             func(uintptr) int32
	xNextEvent           func(uintptr, unsafe.Pointer) int32
	xInternAtom          func(uintptr, string, int32) uintptr
	xSetWMProtocols      func(uintptr, uintptr, *uintptr, int32) int32
	xSetInputFocus       func(uintptr, uintptr, int32, uintptr) int32
	xSetTransientForHint func(uintptr, uintptr, uintptr) int32
	xLookupKeysym        func(unsafe.Pointer, int32) uintptr
	xLookupString        func(unsafe.Pointer, *byte, int32, *uintptr, unsafe.Pointer) int32
	xBell                func(uintptr, int32) int32
	xStringToKeysym      func(string) uintptr
	xKeysymToKeycode     func(uintptr, uintptr) byte
	xGrabKey             func(uintptr, int32, uint32, uintptr, int32, int32, int32) int32
	xUngrabKey           func(uintptr, int32, uint32, uintptr) int32
	malloc               func(uintptr) unsafe.Pointer

	registryMu sync.RWMutex
	registry   = make(map[uintptr]*x11Window)
	nextHandle atomic.Uint64
)

// Platform owns one X11 Display and its polling event loop.
type Platform struct {
	display       uintptr
	screen        int32
	root          uintptr
	visual        uintptr
	depth         int32
	gc            uintptr
	deleteAtom    uintptr
	threadID      int
	running       bool
	quitRequested atomic.Bool
	powerMu       sync.Mutex
	inhibitors    map[int]*exec.Cmd
	nextInhibitor int
	shortcutMu    sync.Mutex
	shortcuts     map[string]x11Shortcut
}

type x11Window struct {
	handle    uintptr
	xid       uintptr
	host      system.Host
	backend   *Platform
	width     float32
	height    float32
	x, y      int
	title     string
	dirty     atomic.Bool
	paintMu   sync.Mutex
	visible   bool
	active    bool
	resizable bool
	cursors   [12]uintptr
}

// RendererInfo reports the current software Canvas renderer.
func (w *x11Window) RendererInfo() system.RendererInfo {
	return system.RendererInfo{Backend: "X11 software Canvas"}
}

var (
	_ system.Backend              = (*Platform)(nil)
	_ system.Window               = (*x11Window)(nil)
	_ system.CursorSetter         = (*x11Window)(nil)
	_ system.WindowBoundsProvider = (*x11Window)(nil)
)

func loadX11() error {
	lib, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("goview: load libX11: %w", err)
	}
	libc, err := purego.Dlopen("libc.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("goview: load libc: %w", err)
	}
	purego.RegisterLibFunc(&malloc, libc, "malloc")
	register := func(target any, name string) {
		if err != nil {
			return
		}
		err = registerFunc(target, lib, name)
	}
	register(&xOpenDisplay, "XOpenDisplay")
	register(&xCloseDisplay, "XCloseDisplay")
	register(&xDefaultScreen, "XDefaultScreen")
	register(&xRootWindow, "XRootWindow")
	register(&xDefaultVisual, "XDefaultVisual")
	register(&xDefaultDepth, "XDefaultDepth")
	register(&xDisplayWidth, "XDisplayWidth")
	register(&xDisplayHeight, "XDisplayHeight")
	register(&xCreateSimpleWindow, "XCreateSimpleWindow")
	register(&xDestroyWindow, "XDestroyWindow")
	register(&xCreateFontCursor, "XCreateFontCursor")
	register(&xDefineCursor, "XDefineCursor")
	register(&xFreeCursor, "XFreeCursor")
	register(&xMapRaised, "XMapRaised")
	register(&xUnmapWindow, "XUnmapWindow")
	register(&xMoveWindow, "XMoveWindow")
	register(&xResizeWindow, "XResizeWindow")
	register(&xStoreName, "XStoreName")
	register(&xSelectInput, "XSelectInput")
	register(&xCreateGC, "XCreateGC")
	register(&xFreeGC, "XFreeGC")
	register(&xCreateImage, "XCreateImage")
	register(&xDestroyImage, "XDestroyImage")
	register(&xPutImage, "XPutImage")
	register(&xFlush, "XFlush")
	register(&xSync, "XSync")
	register(&xPending, "XPending")
	register(&xNextEvent, "XNextEvent")
	register(&xInternAtom, "XInternAtom")
	register(&xSetWMProtocols, "XSetWMProtocols")
	register(&xSetInputFocus, "XSetInputFocus")
	register(&xSetTransientForHint, "XSetTransientForHint")
	register(&xLookupKeysym, "XLookupKeysym")
	register(&xLookupString, "XLookupString")
	register(&xBell, "XBell")
	register(&xStringToKeysym, "XStringToKeysym")
	register(&xKeysymToKeycode, "XKeysymToKeycode")
	register(&xGrabKey, "XGrabKey")
	register(&xUngrabKey, "XUngrabKey")
	return err
}

func registerFunc(target any, lib uintptr, name string) error {
	symbol, err := purego.Dlsym(lib, name)
	if err != nil {
		return err
	}
	purego.RegisterFunc(target, symbol)
	return nil
}

// New opens the X display and initializes the application window GC.
func New() (system.Backend, error) {
	if err := loadX11(); err != nil {
		return nil, err
	}
	display := xOpenDisplay("")
	if display == 0 {
		return nil, errors.New("goview: cannot open X11 display; use Headless() for display-free execution")
	}
	screen := xDefaultScreen(display)
	root := xRootWindow(display, screen)
	visual := xDefaultVisual(display, screen)
	depth := xDefaultDepth(display, screen)
	gc := xCreateGC(display, root, 0, 0)
	if gc == 0 {
		xCloseDisplay(display)
		return nil, errors.New("goview: XCreateGC failed")
	}
	deleteAtom := xInternAtom(display, "WM_DELETE_WINDOW", 0)
	return &Platform{
		display:    display,
		screen:     screen,
		root:       root,
		visual:     visual,
		depth:      depth,
		gc:         gc,
		deleteAtom: deleteAtom,
		threadID:   syscall.Gettid(),
	}, nil
}

// CreateWindow creates a hidden X11 window.
func (p *Platform) CreateWindow(host system.Host, opts system.Options) (system.Window, error) {
	if p == nil || host == nil || p.display == 0 {
		return nil, errors.New("goview: invalid X11 window")
	}
	handle := uintptr(nextHandle.Add(1))
	width := int32(opts.Width)
	height := int32(opts.Height)
	if width <= 0 || height <= 0 {
		return nil, errors.New("goview: invalid X11 window size")
	}
	x := (xDisplayWidth(p.display, p.screen) - width) / 2
	y := (xDisplayHeight(p.display, p.screen) - height) / 2
	var parentXID uintptr
	if parent, ok := opts.Parent.(*x11Window); ok && parent != nil {
		parentXID = parent.xid
		if opts.CenterParent {
			x = int32(parent.x) + int32((parent.width-float32(width))/2)
			y = int32(parent.y) + int32((parent.height-float32(height))/2)
		} else if opts.Cascade {
			x, y = int32(parent.x+24), int32(parent.y+24)
		}
	}
	xid := xCreateSimpleWindow(
		p.display, p.root,
		x, y, uint32(width), uint32(height),
		0, 0, 0,
	)
	if xid == 0 {
		return nil, errors.New("goview: XCreateSimpleWindow failed")
	}
	window := &x11Window{
		handle:    handle,
		xid:       xid,
		host:      host,
		backend:   p,
		width:     float32(width),
		height:    float32(height),
		x:         int(x),
		y:         int(y),
		title:     opts.Title,
		resizable: opts.Resizable,
	}
	xSelectInput(p.display, xid, eventMask)
	xStoreName(p.display, xid, opts.Title)
	if deleteAtom := p.deleteAtom; deleteAtom != 0 {
		xSetWMProtocols(p.display, xid, &deleteAtom, 1)
	}
	if parentXID != 0 {
		xSetTransientForHint(p.display, xid, parentXID)
	}
	registryMu.Lock()
	registry[handle] = window
	registryMu.Unlock()
	xSync(p.display, 0)
	return window, nil
}

// Run polls X11 while the application is running.
func (p *Platform) Run() error {
	if p == nil || p.display == 0 {
		return errors.New("goview: nil X11 platform")
	}
	p.running = true
	for p.running && !p.quitRequested.Load() {
		for xPending(p.display) > 0 {
			var event [192]byte
			xNextEvent(p.display, unsafe.Pointer(&event[0]))
			p.handleEvent((*xAnyEvent)(unsafe.Pointer(&event[0])))
		}
		p.paintDirty()
		time.Sleep(8 * time.Millisecond)
	}
	p.running = false
	return nil
}

// Quit stops the polling loop.
func (p *Platform) Quit() {
	if p != nil {
		p.quitRequested.Store(true)
	}
}

// Close releases the GC and display.
func (p *Platform) Close() {
	if p == nil || p.display == 0 {
		return
	}
	p.releaseInhibitors()
	p.clearGlobalShortcuts()
	if p.gc != 0 {
		xFreeGC(p.display, p.gc)
		p.gc = 0
	}
	xCloseDisplay(p.display)
	p.display = 0
}

func (p *Platform) IsUIThread() bool {
	return p != nil && syscall.Gettid() == p.threadID
}

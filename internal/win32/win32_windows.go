//go:build windows

package win32

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	wmNull           = 0x0000
	wmActivate       = 0x0006
	wmClose          = 0x0010
	wmPaint          = 0x000F
	wmEraseBkgnd     = 0x0014
	wmShowWindow     = 0x0018
	wmDestroy        = 0x0002
	wmMove           = 0x0003
	wmSize           = 0x0005
	wmMouseMove      = 0x0200
	wmSetCursor      = 0x0020
	wmLButtonDn      = 0x0201
	wmLButtonUp      = 0x0202
	wmRButtonDn      = 0x0204
	wmRButtonUp      = 0x0205
	wmMButtonDn      = 0x0207
	wmMButtonUp      = 0x0208
	wmMouseLeave     = 0x02A3
	wmMouseWheel     = 0x020A
	wmMouseFirst     = 0x0200
	wmMouseLast      = 0x020E
	wmKeyDown        = 0x0100
	wmKeyUp          = 0x0101
	wmChar           = 0x0102
	wmCommand        = 0x0111
	wmSettingChg     = 0x001A
	wmThemeChg       = 0x031A
	wmDpiChanged     = 0x02E0
	wmEnterSizeMove  = 0x0231
	wmExitSizeMove   = 0x0232
	wmApp            = 0x8000
	wmAppWake        = wmApp + 1
	wmAppPost        = wmApp + 2
	wmAppTray        = wmApp + 3
	wmAppFrame       = wmApp + 4
	wmAppRenderReset = wmApp + 5
)

const (
	wsOverlappedWindow       = 0x00CF0000
	wsCaption                = 0x00C00000
	wsThickFrame             = 0x00040000
	wsMaximizeBox            = 0x00010000
	wsClipChildren           = 0x02000000
	wsPopup                  = 0x80000000
	wmNCCalcSize             = 0x0083
	wmNCHitTest              = 0x0084
	wmNCLButtonDown          = 0x00A1
	htClient                 = 1
	htCaption                = 2
	htLeft                   = 10
	htRight                  = 11
	htTop                    = 12
	htTopLeft                = 13
	htTopRight               = 14
	htBottom                 = 15
	htBottomLeft             = 16
	htBottomRight            = 17
	csHRedraw                = 0x0002
	csVRedraw                = 0x0001
	cwUsedDefault      int32 = -2147483648
	swShow                   = 5
	swShowNoActivate         = 4
	swHide                   = 0
	swpNoZOrder              = 0x0004
	swpNoActivate            = 0x0010
	swpNoMove                = 0x0002
	swpNoSize                = 0x0001
	idcArrow                 = 32512
	idcIBeam                 = 32513
	idcWait                  = 32514
	idcCross                 = 32515
	idcSizeNWSE              = 32642
	idcSizeNESW              = 32643
	idcSizeWE                = 32644
	idcSizeNS                = 32645
	idcSizeAll               = 32646
	idcNo                    = 32648
	idcHand                  = 32649
	idcHelp                  = 32651
	idiApplication           = 32512
	waInactive               = 0
	sizeMinimized            = 1
	tmeLeave                 = 0x00000002
	vkShift                  = 0x10
	vkControl                = 0x11
	vkMenu                   = 0x12
	dibRGBColors             = 0
	biRGB                    = 0
	mfString                 = 0x0000
	mfPopup                  = 0x0010
	mfSeparator              = 0x0800
	mfGrayed                 = 0x0001
	mfChecked                = 0x0008
	mfRadioCheck             = 0x0200
	fVirtKey                 = 0x01
	fShift                   = 0x04
	fControl                 = 0x08
	fAlt                     = 0x10
	nimAdd                   = 0x00000000
	nimModify                = 0x00000001
	nimDelete                = 0x00000002
	nifMessage               = 0x00000001
	nifIcon                  = 0x00000002
	nifTip                   = 0x00000004
	tpmRightButton           = 0x0002
	tpmReturnCmd             = 0x0100
	tpmRightAlign            = 0x0008
	tpmBottomAlign           = 0x0020
	tpmWorkArea              = 0x10000
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procRegisterClassExW          = user32.NewProc("RegisterClassExW")
	procCreateWindowExW           = user32.NewProc("CreateWindowExW")
	procDefWindowProcW            = user32.NewProc("DefWindowProcW")
	procDestroyWindow             = user32.NewProc("DestroyWindow")
	procShowWindow                = user32.NewProc("ShowWindow")
	procUpdateWindow              = user32.NewProc("UpdateWindow")
	procSetWindowTextW            = user32.NewProc("SetWindowTextW")
	procGetClientRect             = user32.NewProc("GetClientRect")
	procGetWindowRect             = user32.NewProc("GetWindowRect")
	procAdjustWindowRectEx        = user32.NewProc("AdjustWindowRectEx")
	procAdjustWindowRectExForDpi  = user32.NewProc("AdjustWindowRectExForDpi")
	procGetMessageW               = user32.NewProc("GetMessageW")
	procPeekMessageW              = user32.NewProc("PeekMessageW")
	procTranslateMessage          = user32.NewProc("TranslateMessage")
	procDispatchMessageW          = user32.NewProc("DispatchMessageW")
	procPostQuitMessage           = user32.NewProc("PostQuitMessage")
	procPostMessageW              = user32.NewProc("PostMessageW")
	procInvalidateRect            = user32.NewProc("InvalidateRect")
	procValidateRect              = user32.NewProc("ValidateRect")
	procBeginPaint                = user32.NewProc("BeginPaint")
	procEndPaint                  = user32.NewProc("EndPaint")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procSetFocus                  = user32.NewProc("SetFocus")
	procSetCapture                = user32.NewProc("SetCapture")
	procReleaseCapture            = user32.NewProc("ReleaseCapture")
	procScreenToClient            = user32.NewProc("ScreenToClient")
	procLoadCursorW               = user32.NewProc("LoadCursorW")
	procLoadIconW                 = user32.NewProc("LoadIconW")
	procGetDpiForWindow           = user32.NewProc("GetDpiForWindow")
	procGetDpiForSystem           = user32.NewProc("GetDpiForSystem")
	procSetProcessDPIAware        = user32.NewProc("SetProcessDPIAware")
	procSetProcessDpiAwarenessCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetKeyState               = user32.NewProc("GetKeyState")
	procGetKeyboardState          = user32.NewProc("GetKeyboardState")
	procMapVirtualKeyW            = user32.NewProc("MapVirtualKeyW")
	procToUnicode                 = user32.NewProc("ToUnicode")
	procTrackMouseEvent           = user32.NewProc("TrackMouseEvent")
	procSetWindowPos              = user32.NewProc("SetWindowPos")
	procIsIconic                  = user32.NewProc("IsIconic")
	procIsWindowVisible           = user32.NewProc("IsWindowVisible")
	procGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadId        = kernel32.NewProc("GetCurrentThreadId")
	procCreateMenu                = user32.NewProc("CreateMenu")
	procCreatePopupMenu           = user32.NewProc("CreatePopupMenu")
	procAppendMenuW               = user32.NewProc("AppendMenuW")
	procSetMenuW                  = user32.NewProc("SetMenu")
	procDrawMenuBar               = user32.NewProc("DrawMenuBar")
	procDestroyMenu               = user32.NewProc("DestroyMenu")
	procCreateAcceleratorTableW   = user32.NewProc("CreateAcceleratorTableW")
	procDestroyAcceleratorTable   = user32.NewProc("DestroyAcceleratorTable")
	procTranslateAcceleratorW     = user32.NewProc("TranslateAcceleratorW")
	procShellNotifyIconW          = shell32.NewProc("Shell_NotifyIconW")
	procGetCursorPos              = user32.NewProc("GetCursorPos")
	procTrackPopupMenu            = user32.NewProc("TrackPopupMenu")
	procClientToScreen            = user32.NewProc("ClientToScreen")
	procCreateBitmap              = gdi32.NewProc("CreateBitmap")
	procCreateIconIndirect        = user32.NewProc("CreateIconIndirect")
	procDestroyIcon               = user32.NewProc("DestroyIcon")
	procSendMessageW              = user32.NewProc("SendMessageW")
)

type point struct {
	x, y int32
}

type rect struct {
	left, top, right, bottom int32
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type msgT struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	pt       point
	lPrivate uint32
}

type accel struct {
	fVirt uint16
	key   uint16
	cmd   uint16
}

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeout         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type trackMouseEventT struct {
	cbSize      uint32
	dwFlags     uint32
	hwndTrack   uintptr
	dwHoverTime uint32
}

var (
	win32ClassOnce sync.Once
	win32ClassErr  error
	win32Class     = "GoUIWindowClass"
	win32Proc      = syscall.NewCallback(win32WndProc)

	win32RegistryMu sync.RWMutex
	win32Registry   = make(map[uintptr]*win32Window)
)

// Platform owns the Win32 message loop for one application.
type Platform struct {
	threadID           uint32
	closed             bool
	running            bool
	quitRequested      bool
	menu               []system.MenuItem
	menuHandler        func(int)
	menuHandles        map[uintptr]uintptr
	accelTable         uintptr
	tray               *system.Tray
	trayHandler        func(int)
	trayHwnd           uintptr
	trayAdded          bool
	powerHandler       func(system.PowerEvent)
	powerMu            sync.Mutex
	awakeSystem        int
	awakeDisplay       int
	shortcutMu         sync.Mutex
	shortcuts          map[string]shortcutRegistration
	activeHwnd         uintptr
	shortcutHwnd       uintptr
	nextShortcutID     int
	notificationMu     sync.Mutex
	notificationLastID string
	notificationClick  func(string)
}

var (
	_ system.MenuBackend         = (*Platform)(nil)
	_ system.TrayBackend         = (*Platform)(nil)
	_ system.NotificationBackend = (*Platform)(nil)
)

type win32Window struct {
	hwnd         uintptr
	host         system.Host
	backend      *Platform
	resizable    bool
	captionless  bool
	lastDPI      float32
	tracking     bool
	mouseCapture bool
	canvas       windowCanvas

	fullscreen         bool
	savedPlacement     windowPlacement
	savedStyle         uintptr
	savedExStyle       uintptr
	minWidth           int
	minHeight          int
	maxWidth           int
	maxHeight          int
	opacity            float32
	opacityBits        atomic.Uint32
	ignoreMouse        bool
	transparent        bool
	transparentGPU     bool
	layered            bool
	menuless           bool
	iconless           bool
	windowStateHandler func(system.WindowState)
	lastWindowState    system.WindowState
	windowStateKnown   bool
	iconSmall          uintptr
	iconLarge          uintptr
	cursorShape        system.CursorShape
	animationActive    atomic.Bool
	framePending       atomic.Bool
	sceneRenderer      *sceneRenderLoop
	measureCanvas      *sceneMeasureCanvas
	measureDensity     float32
}

var _ system.RectInvalidator = (*win32Window)(nil)
var _ system.RendererProvider = (*win32Window)(nil)
var _ system.RenderTelemetryProvider = (*win32Window)(nil)
var _ system.TransparentWindowBackend = (*Platform)(nil)

// SupportsTransparentWindows reports per-pixel alpha support via layered
// windows and a Direct2D DC render target.
func (p *Platform) SupportsTransparentWindows() bool { return true }

func (w *win32Window) RendererInfo() system.RendererInfo {
	if w != nil && w.sceneRenderer != nil {
		renderer, _ := w.sceneRenderer.info()
		backend := renderer.backend
		if backend == "" {
			backend = "Win32 Scene"
		}
		return system.RendererInfo{Backend: backend, Accelerated: renderer.accelerated}
	}
	if w == nil || w.canvas == nil {
		return system.RendererInfo{Backend: "Win32"}
	}
	info := w.canvas.renderer()
	return system.RendererInfo{Backend: info.backend, Accelerated: info.accelerated}
}

func (w *win32Window) LastRenderTelemetry() system.RenderTelemetry {
	if w == nil || w.sceneRenderer == nil {
		return system.RenderTelemetry{}
	}
	return w.sceneRenderer.telemetrySnapshot()
}

// New initializes DPI awareness and registers the window class. It must run
// on the thread that will own the message loop.
func New() (system.Backend, error) {
	setDPIAwareness()
	if err := registerWindowClass(); err != nil {
		return nil, err
	}
	id, _, _ := procGetCurrentThreadId.Call()
	return &Platform{threadID: uint32(id), menuHandles: make(map[uintptr]uintptr)}, nil
}

func setDPIAwareness() {
	if err := procSetProcessDpiAwarenessCtx.Find(); err == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is (HANDLE)-4.
		procSetProcessDpiAwarenessCtx.Call(^uintptr(3))
		return
	}
	if err := procSetProcessDPIAware.Find(); err == nil {
		procSetProcessDPIAware.Call()
	}
}

func registerWindowClass() error {
	win32ClassOnce.Do(func() {
		instance, _, _ := procGetModuleHandleW.Call(0)
		cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
		icon, _, _ := procLoadIconW.Call(0, idiApplication)
		className, err := syscall.UTF16PtrFromString(win32Class)
		if err != nil {
			win32ClassErr = err
			return
		}
		wc := wndClassExW{
			style:         csHRedraw | csVRedraw,
			lpfnWndProc:   win32Proc,
			hInstance:     instance,
			hIcon:         icon,
			hCursor:       cursor,
			hbrBackground: 0,
			lpszClassName: className,
			hIconSm:       icon,
		}
		wc.cbSize = uint32(unsafe.Sizeof(wc))
		ret, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if ret == 0 {
			if errno, ok := callErr.(syscall.Errno); ok && errno != 0 {
				win32ClassErr = fmt.Errorf("goview: RegisterClassExW: %w", errno)
			} else {
				win32ClassErr = errors.New("goview: RegisterClassExW failed")
			}
		}
	})
	return win32ClassErr
}

// CreateWindow creates a hidden top-level window and registers it for message
// routing. The caller shows it after OnCreate.
func (p *Platform) CreateWindow(host system.Host, opts system.Options) (system.Window, error) {
	dpi := systemDPI()
	var parentWindow *win32Window
	owner := uintptr(0)
	if parent, ok := opts.Parent.(*win32Window); ok {
		parentWindow = parent
		dpi = parent.dpi()
		if opts.Modal || opts.Utility {
			owner = parent.hwnd
		}
	}
	clientW := int32(math.Round(float64(opts.Width) * float64(dpi) / 96))
	clientH := int32(math.Round(float64(opts.Height) * float64(dpi) / 96))
	if clientW < 1 {
		clientW = 1
	}
	if clientH < 1 {
		clientH = 1
	}
	captionless := opts.HideTitleBar || opts.Frameless
	style := windowStyle(opts.Resizable, captionless)
	if opts.Popup {
		style = wsPopup | wsClipChildren
		if opts.Shadow {
			style |= wsThickFrame
		}
	}
	var exStyle uint32
	if opts.Utility {
		exStyle |= wsExToolWindow
	}
	rendererMode, _ := configuredRendererMode(os.Getenv("GOUI_RENDERER"))
	transparentGPU := false
	if opts.Transparent {
		switch rendererMode {
		case "gpu":
			if !dcompositionAvailable() {
				return nil, errors.New("goview: DirectComposition renderer is unavailable")
			}
			transparentGPU = true
		case "auto":
			transparentGPU = dcompositionAvailable()
		}
	}
	if opts.Transparent {
		if transparentGPU {
			exStyle |= wsExNoRedirectionBitmap
		} else {
			if err := loadD2DRuntime(); err != nil {
				return nil, fmt.Errorf("goview: transparent window requires Direct2D: %w", err)
			}
			exStyle |= wsExLayered
		}
	}
	outerW, outerH := adjustedWindowSize(clientW, clientH, style, exStyle, uint32(dpi))
	title, err := syscall.UTF16PtrFromString(opts.Title)
	if err != nil {
		return nil, err
	}
	className, err := syscall.UTF16PtrFromString(win32Class)
	if err != nil {
		return nil, err
	}
	instance, _, _ := procGetModuleHandleW.Call(0)
	x, y := cwUsedDefault, cwUsedDefault
	if parentWindow != nil && opts.CenterParent {
		var pr rect
		if ret, _, _ := procGetWindowRect.Call(parentWindow.hwnd, uintptr(unsafe.Pointer(&pr))); ret != 0 {
			x = pr.left + int32((pr.right-pr.left-outerW)/2)
			y = pr.top + int32((pr.bottom-pr.top-outerH)/2)
		}
	} else if parentWindow != nil && opts.Cascade {
		var pr rect
		if ret, _, _ := procGetWindowRect.Call(parentWindow.hwnd, uintptr(unsafe.Pointer(&pr))); ret != 0 {
			offset := int32(math.Round(24 * float64(dpi) / 96))
			x = pr.left + offset
			y = pr.top + offset
		}
	}
	hwnd, _, callErr := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		uintptr(style),
		uintptr(x),
		uintptr(y),
		uintptr(outerW),
		uintptr(outerH),
		0, 0, instance, owner,
	)
	if hwnd == 0 {
		if errno, ok := callErr.(syscall.Errno); ok && errno != 0 {
			return nil, fmt.Errorf("goview: CreateWindowExW: %w", errno)
		}
		return nil, errors.New("goview: CreateWindowExW failed")
	}
	w := &win32Window{
		hwnd:           hwnd,
		host:           host,
		backend:        p,
		resizable:      opts.Resizable,
		captionless:    captionless,
		minWidth:       opts.MinWidth,
		minHeight:      opts.MinHeight,
		maxWidth:       opts.MaxWidth,
		maxHeight:      opts.MaxHeight,
		lastDPI:        dpi,
		opacity:        1,
		transparent:    opts.Transparent,
		transparentGPU: transparentGPU,
		layered:        opts.Transparent && !transparentGPU,
		menuless:       opts.NoMenu,
		iconless:       opts.NoIcon,
	}
	w.opacityBits.Store(math.Float32bits(1))
	if w.iconless {
		procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, 0)
		procSendMessageW.Call(hwnd, wmSetIcon, iconBig, 0)
	}
	if opts.Shadow || !opts.Popup {
		enableSystemShadow(hwnd)
	}
	acceptDroppedFiles(hwnd, true)
	registerSessionNotification(hwnd)
	win32RegistryMu.Lock()
	win32Registry[hwnd] = w
	win32RegistryMu.Unlock()
	if _, ok := host.(system.SceneHost); ok && !opts.ImmediatePaint {
		w.sceneRenderer = newSceneRenderLoop(w)
		w.sceneRenderer.start()
	} else if os.Getenv("GOUI_FRAME_STATS") != "" {
		fmt.Fprintf(os.Stderr, "goview: host %T does not implement SceneHost\n", host)
	}
	if !w.menuless {
		p.applyMenu(hwnd)
	}
	p.installTrayFor(hwnd)
	return w, nil
}

// SetMenu installs the native menu bar on all windows managed by the backend.
func windowStyle(resizable, captionless bool) uint32 {
	style := uint32(wsOverlappedWindow | wsClipChildren)
	if captionless {
		style &^= wsCaption
	}
	if !resizable {
		style &^= wsThickFrame | wsMaximizeBox
	}
	return style
}

func adjustedWindowSize(clientW, clientH int32, style, exStyle uint32, dpi uint32) (int32, int32) {
	r := rect{left: 0, top: 0, right: clientW, bottom: clientH}
	if err := procAdjustWindowRectExForDpi.Find(); err == nil {
		procAdjustWindowRectExForDpi.Call(
			uintptr(unsafe.Pointer(&r)),
			uintptr(style),
			0,
			uintptr(exStyle),
			uintptr(dpi),
		)
	} else {
		procAdjustWindowRectEx.Call(
			uintptr(unsafe.Pointer(&r)),
			uintptr(style),
			0,
			uintptr(exStyle),
		)
	}
	return r.right - r.left, r.bottom - r.top
}

func (p *Platform) Run() error {
	p.running = true
	defer func() { p.running = false }()
	if p.quitRequested {
		return nil
	}
	var msg msgT
	for {
		ret, _, callErr := procGetMessageW.Call(
			uintptr(unsafe.Pointer(&msg)), 0, 0, 0,
		)
		if int32(ret) == -1 {
			if errno, ok := callErr.(syscall.Errno); ok && errno != 0 {
				return fmt.Errorf("goview: GetMessageW: %w", errno)
			}
			return errors.New("goview: GetMessageW failed")
		}
		if ret == 0 {
			return nil
		}
		if p.accelTable != 0 {
			if handled, _, _ := procTranslateAcceleratorW.Call(
				msg.hwnd,
				p.accelTable,
				uintptr(unsafe.Pointer(&msg)),
			); handled != 0 {
				continue
			}
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (p *Platform) Quit() {
	if !p.running {
		p.quitRequested = true
		return
	}
	procPostQuitMessage.Call(0)
}

func (p *Platform) Close() {
	p.removeTray()
	p.clearGlobalShortcuts()
	if p != nil {
		p.powerMu.Lock()
		p.powerHandler = nil
		p.awakeSystem = 0
		p.awakeDisplay = 0
		updateExecutionState(0, 0)
		p.powerMu.Unlock()
	}
	if p != nil && p.accelTable != 0 {
		procDestroyAcceleratorTable.Call(p.accelTable)
		p.accelTable = 0
	}
	p.closed = true
}

func (p *Platform) IsUIThread() bool {
	id, _, _ := procGetCurrentThreadId.Call()
	return uint32(id) == p.threadID
}

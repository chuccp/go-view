//go:build windows && (amd64 || arm64)

package win32

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

// WebView2 interface and vtable indices, from WebView2.h. The controller
// hosts a WebView2 child window inside a plain STATIC child of the go-view
// window, so the web view is composed by Windows above the D2D canvas.
const (
	webView2EnvCreateController = 3 // ICoreWebView2Environment

	wsChild        = 0x40000000
	wsClipSiblings = 0x04000000

	webView2CtlPutIsVisible = 4 // ICoreWebView2Controller
	webView2CtlPutBounds    = 6
	webView2CtlMoveFocus    = 12
	webView2CtlClose        = 24
	webView2CtlGetWebView   = 25

	webView2GetSettings        = 3 // ICoreWebView2
	webView2Navigate           = 5
	webView2NavigateToString   = 6
	webView2ExecuteScript      = 29
	webView2Reload             = 31
	webView2GoBack             = 40
	webView2GoForward          = 41
	webView2Stop               = 43
	webView2OpenDevToolsWindow = 51

	webView2SettingsPutScriptEnabled            = 4 // ICoreWebView2Settings
	webView2SettingsPutWebMessageEnabled        = 6
	webView2SettingsPutScriptDialogs            = 8
	webView2SettingsPutStatusBar                = 10
	webView2SettingsPutDevTools                 = 12
	webView2SettingsPutContextMenus             = 14
	webView2SettingsPutZoomControl              = 18
	webView2Settings2PutUserAgent               = 22 // ICoreWebView2Settings2
	webView2Settings2IID                        = "ee9a0f68-f46c-4e32-ac23-ef8cac224d2a"
	webView2CoinitApartmentThreaded      uint32 = 0x2
)

type webView2GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var iidWebView2Settings2 = parseWebView2GUID(webView2Settings2IID)

func parseWebView2GUID(s string) webView2GUID {
	hex := func(s string) uint64 {
		var v uint64
		for _, c := range s {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= uint64(c - '0')
			case c >= 'a' && c <= 'f':
				v |= uint64(c-'a') + 10
			case c >= 'A' && c <= 'F':
				v |= uint64(c-'A') + 10
			}
		}
		return v
	}
	g := webView2GUID{Data1: uint32(hex(s[0:8])), Data2: uint16(hex(s[9:13])), Data3: uint16(hex(s[14:18]))}
	g.Data4[0], g.Data4[1] = byte(hex(s[19:21])), byte(hex(s[21:23]))
	for i := 0; i < 6; i++ {
		g.Data4[2+i] = byte(hex(s[24+2*i : 26+2*i]))
	}
	return g
}

func queryWebView2Interface(object uintptr, iid *webView2GUID) uintptr {
	if object == 0 {
		return 0
	}
	var out uintptr
	if hr, _ := comCall(object, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))); webView2Failed(hr) {
		return 0
	}
	return out
}

func webView2Failed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

func webView2Error(what string, hr uintptr) error {
	return fmt.Errorf("goview: %s failed (HRESULT %#08x)", what, uint32(hr))
}

// A WebView2 completion handler is a COM object with one Invoke method
// besides IUnknown. One vtable is shared; each object routes Invoke to its
// Go function until COM releases it.
type webView2Handler struct {
	vtbl   *[4]uintptr
	refs   int32
	invoke func(uintptr, uintptr)
}

var (
	webView2HandlerVtbl [4]uintptr
	webView2HandlersMu  sync.Mutex
	webView2Handlers    = map[uintptr]*webView2Handler{}
)

func init() {
	webView2HandlerVtbl = [4]uintptr{
		syscall.NewCallback(func(this, _, out uintptr) uintptr {
			if out != 0 {
				*(*uintptr)(pointerFromAddress(out)) = this
			}
			webView2HandlerAddRef(this)
			return 0
		}),
		syscall.NewCallback(func(this uintptr) uintptr {
			return uintptr(webView2HandlerAddRef(this))
		}),
		syscall.NewCallback(func(this uintptr) uintptr {
			return uintptr(webView2HandlerAddRef(this, -1))
		}),
		syscall.NewCallback(func(this, a, b uintptr) uintptr {
			webView2HandlersMu.Lock()
			handler := webView2Handlers[this]
			webView2HandlersMu.Unlock()
			if handler != nil && handler.invoke != nil {
				handler.invoke(a, b)
			}
			return 0
		}),
	}
}

func webView2HandlerAddRef(this uintptr, deltas ...int32) int32 {
	delta := int32(1)
	if len(deltas) > 0 {
		delta = deltas[0]
	}
	webView2HandlersMu.Lock()
	defer webView2HandlersMu.Unlock()
	handler := webView2Handlers[this]
	if handler == nil {
		return 0
	}
	handler.refs += delta
	if handler.refs <= 0 {
		delete(webView2Handlers, this)
		return 0
	}
	return handler.refs
}

func newWebView2Handler(invoke func(uintptr, uintptr)) uintptr {
	handler := &webView2Handler{vtbl: &webView2HandlerVtbl, refs: 1, invoke: invoke}
	ptr := uintptr(unsafe.Pointer(handler))
	webView2HandlersMu.Lock()
	webView2Handlers[ptr] = handler
	webView2HandlersMu.Unlock()
	return ptr
}

var (
	nativeViewCOMOnce sync.Once
	nativeViewCOMErr  error
)

func ensureNativeViewCOM() error {
	nativeViewCOMOnce.Do(func() {
		hr, _, _ := procCoInitializeEx.Call(0, uintptr(webView2CoinitApartmentThreaded))
		if webView2Failed(hr) {
			nativeViewCOMErr = webView2Error("CoInitializeEx (native views need a single-threaded apartment)", hr)
		}
	})
	return nativeViewCOMErr
}

// webView2Environment holds the process-wide WebView2 environment. Creating
// it is asynchronous; surfaces wait in pending and are started on the UI
// thread when it is ready.
type webView2EnvironmentState struct {
	mu      sync.Mutex
	started bool
	ready   bool
	failed  bool
	env     uintptr
	err     error
	pending []*webView2Surface
}

var webView2Env webView2EnvironmentState

type webView2Surface struct {
	owner *win32Window
	id    uint64
	hwnd  uintptr

	controller uintptr
	webview    uintptr
	settings   uintptr
	settings2  uintptr

	rect    view.Rect
	visible bool
	ready   atomic.Bool

	queuedRevision  uint64
	appliedRevision uint64
	pending         []map[string]any
	destroyed       atomic.Bool
}

var (
	webView2SurfacesMu sync.Mutex
	webView2Surfaces   = map[uint64]*webView2Surface{}
)

func ensureWebView2Environment() error {
	state := &webView2Env
	state.mu.Lock()
	if state.failed {
		err := state.err
		state.mu.Unlock()
		return err
	}
	if state.ready || state.started {
		state.mu.Unlock()
		return nil
	}
	state.started = true
	state.mu.Unlock()

	if err := ensureNativeViewCOM(); err != nil {
		webView2EnvironmentFailed(err)
		return err
	}
	var lastErr error
	if loader := webView2Loader(); loader != "" {
		if err := startWebView2Environment(loader, "", false); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	dir, fixed, err := webView2Runtime()
	if err != nil {
		if lastErr != nil {
			err = fmt.Errorf("%v; %w", lastErr, err)
		}
		webView2EnvironmentFailed(err)
		return err
	}
	if err := startWebView2Environment("", webView2ClientDLLPath(dir), fixed); err != nil {
		webView2EnvironmentFailed(err)
		return err
	}
	return nil
}

func startWebView2Environment(loader, client string, fixed bool) error {
	if err := ensureNativeViewCOM(); err != nil {
		return err
	}
	dir := webView2UserDataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("goview: create WebView2 user data directory: %w", err)
	}
	dirPtr, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	handler := newWebView2Handler(func(hr, env uintptr) {
		if webView2Failed(hr) || env == 0 {
			webView2EnvironmentFailed(webView2Error("CreateCoreWebView2Environment", hr))
			return
		}
		comCall(env, 1) // AddRef: the completion owns the reference
		webView2EnvironmentReady(env)
	})

	var hr uintptr
	if loader != "" {
		proc := syscall.NewLazyDLL(loader).NewProc("CreateCoreWebView2EnvironmentWithOptions")
		if err := proc.Find(); err != nil {
			releaseCOM(handler)
			return fmt.Errorf("goview: WebView2Loader.dll: %w", err)
		}
		hr, _, _ = proc.Call(uintptr(unsafe.Pointer(dirPtr)), 0, handler)
	} else {
		proc := syscall.NewLazyDLL(client).NewProc("CreateWebViewEnvironmentWithOptionsInternal")
		if err := proc.Find(); err != nil {
			releaseCOM(handler)
			return fmt.Errorf("goview: WebView2 runtime client: %w", err)
		}
		runtimeType := uintptr(0)
		if fixed {
			runtimeType = 1
		}
		hr, _, _ = proc.Call(1, runtimeType, uintptr(unsafe.Pointer(dirPtr)), 0, handler)
	}
	releaseCOM(handler)
	if webView2Failed(hr) {
		return webView2Error("CreateCoreWebView2Environment", hr)
	}
	return nil
}

func webView2EnvironmentReady(env uintptr) {
	state := &webView2Env
	state.mu.Lock()
	state.ready = true
	state.env = env
	pending := state.pending
	state.pending = nil
	state.mu.Unlock()
	for _, surface := range pending {
		surface.startController(env)
	}
}

func webView2EnvironmentFailed(err error) {
	state := &webView2Env
	state.mu.Lock()
	if !state.failed {
		state.failed = true
		state.err = err
	}
	pending := state.pending
	state.pending = nil
	state.mu.Unlock()
	for _, surface := range pending {
		surface.abort()
	}
}

func attachWebView2Surface(surface *webView2Surface) {
	state := &webView2Env
	state.mu.Lock()
	if state.failed {
		state.mu.Unlock()
		surface.abort()
		return
	}
	if state.ready {
		env := state.env
		state.mu.Unlock()
		surface.startController(env)
		return
	}
	state.pending = append(state.pending, surface)
	state.mu.Unlock()
}

func webView2UserDataDir() string {
	for _, key := range []string{"GOUI_WEBVIEW2_USER_DATA", "WEBVIEW2_USER_DATA_FOLDER"} {
		if dir := os.Getenv(key); dir != "" {
			if absolute, err := filepath.Abs(dir); err == nil {
				return absolute
			}
			return dir
		}
	}
	name := "go-view"
	if executable, err := os.Executable(); err == nil {
		if base := strings.TrimSuffix(filepath.Base(executable), filepath.Ext(executable)); base != "" {
			name = base
		}
	}
	name = webView2ProfileName(name)
	if dir, err := os.UserCacheDir(); err == nil && dir != "" {
		return filepath.Join(dir, "go-view", name, "WebView2")
	}
	return filepath.Join(os.TempDir(), "go-view-"+name+"-WebView2")
}

func webView2ProfileName(name string) string {
	var out strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '-', r == '_', r == '.':
			out.WriteRune(r)
		default:
			out.WriteByte('_')
		}
	}
	if out.Len() == 0 {
		return "go-view"
	}
	return out.String()
}

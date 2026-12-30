//go:build windows

package webviewloader

import (
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/chuccp/go-view/internal/win32"
	"golang.org/x/sys/windows"
)

var (
	// Only the Microsoft Edge WebView2 Runtime already installed on the system
	// is used. No WebView2Loader.dll is embedded or extracted to disk/memory.
	once              sync.Once
	systemModule      *windows.LazyDLL
	systemCreate      *windows.LazyProc
	systemRuntimeType uintptr
	systemErr         error
)

func loadSystemRuntime() {
	clientDLL, fixed, err := win32.WebView2SystemRuntimeClient()
	if err != nil {
		systemErr = fmt.Errorf("goview: Microsoft Edge WebView2 Runtime is required: %w", err)
		return
	}
	systemModule = windows.NewLazyDLL(clientDLL)
	if err := systemModule.Load(); err != nil {
		systemErr = fmt.Errorf("goview: load installed WebView2 Runtime client: %w", err)
		return
	}
	systemCreate = systemModule.NewProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err := systemCreate.Find(); err != nil {
		systemErr = fmt.Errorf("goview: installed WebView2 Runtime client export: %w", err)
		return
	}
	if fixed {
		systemRuntimeType = 1
	}
}

// CreateCoreWebView2EnvironmentWithOptions calls the installed runtime's
// internal environment entry point. The loader DLL and embedded binaries that
// were part of the original binding have been removed.
func CreateCoreWebView2EnvironmentWithOptions(browserExecutableFolder, userDataFolder *uint16, environmentOptions uintptr, environmentCompletedHandle uintptr) (uintptr, error) {
	once.Do(loadSystemRuntime)
	if systemErr != nil {
		return 0, systemErr
	}
	// Signature of the runtime's EmbeddedBrowserWebView.dll export:
	// CreateWebViewEnvironmentWithOptionsInternal(runtimeType, browserFolder?,
	// userDataFolder, options, completedHandler). The installed runtime is
	// always used; caller-provided browserExecutableFolder is intentionally
	// ignored because this package is system-runtime only.
	_ = browserExecutableFolder
	if userDataFolder != nil {
		dir := windows.UTF16PtrToString(userDataFolder)
		if dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return 0, fmt.Errorf("goview: create WebView2 user data directory: %w", err)
			}
		}
	}
	res, _, _ := systemCreate.Call(
		1,
		systemRuntimeType,
		uintptr(unsafe.Pointer(userDataFolder)),
		environmentOptions,
		environmentCompletedHandle,
	)
	return res, nil
}

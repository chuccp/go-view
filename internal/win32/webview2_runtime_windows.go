//go:build windows

package win32

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const webView2DownloadURL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"

// WebView2 installs itself through EdgeUpdate under one of these client
// GUIDs. The order is the one WebView2Loader.dll uses: stable first.
var webView2Channels = []string{
	"{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}", // Stable (Evergreen)
	"{2CD8A007-E189-409D-A2C8-9AF4EF3C72AA}", // Beta
	"{0D50BFEC-CD6A-4F9A-964C-C7416E3ACB10}", // Dev
	"{65C35B14-6C1D-4122-AC46-7148CC9D6497}", // Canary
}

const (
	webView2BrowserExe = "msedgewebview2.exe"
	webView2ClientDir  = "EBWebView"
	webView2ClientDLL  = "EmbeddedBrowserWebView.dll"
	webView2LoaderDLL  = "WebView2Loader.dll"
)

var (
	ole32                   = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	webView2ErrNotInstalled = errors.New("goview: the Microsoft Edge WebView2 Runtime is not installed; install it from " + webView2DownloadURL)
)

const (
	hkeyLocalMachine = 0x80000002
	keyWow6432Key    = 0x0200
)

// webView2Loader returns the path of an official WebView2Loader.dll beside
// the executable, when there is one. Otherwise the installed runtime's own
// client library is used, which WebView2Loader.dll would load as well.
func webView2Loader() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	path := filepath.Join(filepath.Dir(exe), webView2LoaderDLL)
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

// webView2Runtime finds the WebView2 runtime and returns the directory and
// whether it is a fixed-version runtime from WEBVIEW2_BROWSER_EXECUTABLE_FOLDER.
func webView2Runtime() (string, bool, error) {
	if fixed := os.Getenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER"); fixed != "" {
		if webView2ClientDLLPath(fixed) == "" {
			return "", false, fmt.Errorf(
				"goview: WEBVIEW2_BROWSER_EXECUTABLE_FOLDER=%s is not a WebView2 runtime", fixed,
			)
		}
		return fixed, true, nil
	}
	return webView2RuntimeFromRegistry(regString)
}

// WebView2SystemRuntimeClient returns the installed Microsoft Edge WebView2
// Runtime's client DLL and whether it came from a fixed-version runtime folder.
// It never extracts or loads a bundled loader DLL.
func WebView2SystemRuntimeClient() (string, bool, error) {
	dir, fixed, err := webView2Runtime()
	if err != nil {
		return "", false, err
	}
	client := webView2ClientDLLPath(dir)
	if client == "" {
		return "", false, webView2ErrNotInstalled
	}
	return client, fixed, nil
}

func webView2RuntimeFromRegistry(read func(machine bool, path, name string) string) (string, bool, error) {
	stale := ""
	for _, channel := range webView2Channels {
		best := ""
		var bestVersion []int
		for _, machine := range []bool{true, false} {
			dir := read(machine, `SOFTWARE\Microsoft\EdgeUpdate\ClientState\`+channel, webView2ClientDir)
			if dir == "" {
				continue
			}
			if webView2ClientDLLPath(dir) == "" {
				if stale == "" {
					stale = dir
				}
				continue
			}
			version := parseWebView2Version(filepath.Base(dir))
			if best == "" || compareWebView2Versions(version, bestVersion) > 0 {
				best, bestVersion = dir, version
			}
		}
		if best != "" {
			return best, false, nil
		}
	}
	if stale != "" {
		return "", false, fmt.Errorf(
			"goview: the WebView2 Runtime registered at %s is missing or incomplete; reinstall it from %s",
			stale, webView2DownloadURL,
		)
	}
	return "", false, webView2ErrNotInstalled
}

// webView2ClientDLLPath returns the runtime's client library, or "" when dir
// is not a complete runtime. The browser process must be there too: Edge's
// own copy of the library is not a runtime.
func webView2ClientDLLPath(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, webView2BrowserExe)); err != nil {
		return ""
	}
	path := filepath.Join(dir, webView2ClientDir, webView2ArchDir(), webView2ClientDLL)
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	return path
}

func webView2ArchDir() string {
	switch runtime.GOARCH {
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	default:
		return "x64"
	}
}

func parseWebView2Version(s string) []int {
	var version []int
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		version = append(version, n)
	}
	return version
}

func compareWebView2Versions(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func regString(machine bool, path, name string) string {
	root := uintptr(hkeyCurrentUser)
	if machine {
		root = hkeyLocalMachine
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var key uintptr
	if r, _, _ := procRegOpenKeyExW.Call(
		root,
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		keyRead|keyWow6432Key,
		uintptr(unsafe.Pointer(&key)),
	); r != 0 {
		return ""
	}
	defer procRegCloseKey.Call(key)
	var typ, size uint32
	if r, _, _ := procRegQueryValueEx.Call(
		key,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		0,
		uintptr(unsafe.Pointer(&size)),
	); r != 0 || size == 0 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	if r, _, _ := procRegQueryValueEx.Call(
		key,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

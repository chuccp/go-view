//go:build windows && (amd64 || arm64)

package win32

import (
	"os"
	"syscall"
	"testing"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func TestD3D11SurfaceResizePreservesDevice(t *testing.T) {
	if os.Getenv("GOUI_WIN32_GPU_TEST") == "" {
		t.Skip("set GOUI_WIN32_GPU_TEST=1 to exercise a real D3D11 swap chain")
	}
	if err := registerWindowClass(); err != nil {
		t.Fatal(err)
	}
	className, _ := syscall.UTF16PtrFromString(win32Class)
	title, _ := syscall.UTF16PtrFromString("go-view D3D11 test")
	instance, _, _ := procGetModuleHandleW.Call(0)
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		0x80000000,
		0, 0, 100, 100,
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		t.Fatal("CreateWindowExW failed")
	}
	defer procDestroyWindow.Call(hwnd)

	canvas, err := newD3D11Canvas(hwnd, 100, 80, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	defer canvas.dispose()
	device, context, swapChain := canvas.device, canvas.context, canvas.swapChain
	if err := canvas.resizeSurface(160, 120, 1.25); err != nil {
		t.Fatal(err)
	}
	if canvas.device != device || canvas.context != context || canvas.swapChain != swapChain {
		t.Fatal("surface resize recreated the D3D11 device or swap chain")
	}
	if canvas.widthDip != 160 || canvas.heightDip != 120 || canvas.density != 1.25 {
		t.Fatalf("surface metrics = %.0fx%.0f@%.2f", canvas.widthDip, canvas.heightDip, canvas.density)
	}
}

func TestDCompositionCanvasPresents(t *testing.T) {
	if os.Getenv("GOUI_WIN32_GPU_TEST") == "" {
		t.Skip("set GOUI_WIN32_GPU_TEST=1 to exercise DirectComposition")
	}
	if err := registerWindowClass(); err != nil {
		t.Fatal(err)
	}
	className, _ := syscall.UTF16PtrFromString(win32Class)
	title, _ := syscall.UTF16PtrFromString("go-view DirectComposition test")
	instance, _, _ := procGetModuleHandleW.Call(0)
	hwnd, _, _ := procCreateWindowExW.Call(
		wsExNoRedirectionBitmap,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		0x80000000,
		0, 0, 120, 90,
		0, 0, instance, 0,
	)
	if hwnd == 0 {
		t.Fatal("CreateWindowExW failed")
	}
	defer procDestroyWindow.Call(hwnd)

	canvas, err := newDCompositionCanvas(hwnd, 120, 90, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	defer canvas.dispose()
	canvas.beginFrame()
	canvas.DrawRect(
		view.Rect{Right: 120, Bottom: 90},
		view.Paint{Color: view.RGBA(20, 40, 60, 0.75)},
	)
	if !canvas.presentFrame(0) {
		t.Fatal("DirectComposition frame was not presented")
	}
	device, swapChain := canvas.device, canvas.swapChain
	if err := canvas.resizeSurface(160, 120, 1); err != nil {
		t.Fatal(err)
	}
	if canvas.device != device || canvas.swapChain != swapChain {
		t.Fatal("DirectComposition resize recreated the device or swap chain")
	}
}

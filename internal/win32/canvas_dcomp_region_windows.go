//go:build windows

package win32

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/internal/softcanvas"
	"github.com/chuccp/go-view/view"
)

var (
	procCreateRectRgn = gdi32.NewProc("CreateRectRgn")
	procCombineRgn    = gdi32.NewProc("CombineRgn")
	procSetWindowRgn  = user32.NewProc("SetWindowRgn")
	procGetWindow     = user32.NewProc("GetWindow")
)

const rgnOr = 2
const gwChild = 5
const gwHwndNext = 2

func updateTransparentHitRegion(hwnd uintptr, scene *view.FrameScene) {
	if hwnd == 0 || scene == nil || scene.Width <= 0 || scene.Height <= 0 {
		return
	}
	scale := float32(0.25)
	if scene.Width*scene.Height < 128*128 {
		scale = 0.5
	}
	canvas := softcanvas.NewWithOptions(
		int(math.Ceil(float64(scene.Width))),
		int(math.Ceil(float64(scene.Height))),
		scale,
		nil,
	)
	if canvas == nil {
		return
	}
	scene.Replay(canvas)
	image := canvas.Snapshot()
	if image == nil {
		return
	}
	var windowRect rect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&windowRect))); ret == 0 {
		return
	}
	clientOrigin := point{}
	if ret, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&clientOrigin))); ret == 0 {
		return
	}
	offsetX := clientOrigin.x - windowRect.left
	offsetY := clientOrigin.y - windowRect.top
	scaleX := scene.Scale / scale
	scaleY := scene.Scale / scale
	region, _, _ := procCreateRectRgn.Call(0, 0, 0, 0)
	if region == 0 {
		return
	}
	added := false
	addRect := func(left, top, right, bottom int32) {
		if right <= left || bottom <= top {
			return
		}
		span, _, _ := procCreateRectRgn.Call(
			uintptr(int32ToUintptr(left)),
			uintptr(int32ToUintptr(top)),
			uintptr(int32ToUintptr(right)),
			uintptr(int32ToUintptr(bottom)),
		)
		if span != 0 {
			procCombineRgn.Call(region, region, span, rgnOr)
			procDeleteObject.Call(span)
			added = true
		}
	}
	for y := 0; y < image.Rect.Dy(); y++ {
		start := -1
		for x := 0; x <= image.Rect.Dx(); x++ {
			visible := false
			if x < image.Rect.Dx() {
				visible = image.Pix[y*image.Stride+x*4+3] > 8
			}
			if visible && start < 0 {
				start = x
			}
			if (visible || x == image.Rect.Dx()) && start >= 0 {
				left := offsetX + int32(math.Floor(float64(start)*float64(scaleX)))
				right := offsetX + int32(math.Ceil(float64(x)*float64(scaleX)))
				top := offsetY + int32(math.Floor(float64(y)*float64(scaleY)))
				bottom := offsetY + int32(math.Ceil(float64(y+1)*float64(scaleY)))
				addRect(left, top, right, bottom)
				start = -1
			}
		}
	}
	child, _, _ := procGetWindow.Call(hwnd, gwChild)
	for child != 0 {
		if visible, _, _ := procIsWindowVisible.Call(child); visible != 0 {
			var childRect rect
			if ok, _, _ := procGetWindowRect.Call(child, uintptr(unsafe.Pointer(&childRect))); ok != 0 {
				addRect(
					childRect.left-windowRect.left,
					childRect.top-windowRect.top,
					childRect.right-windowRect.left,
					childRect.bottom-windowRect.top,
				)
			}
		}
		child, _, _ = procGetWindow.Call(child, gwHwndNext)
	}
	if !added {
		procSetWindowRgn.Call(hwnd, region, 0)
		return
	}
	if ret, _, _ := procSetWindowRgn.Call(hwnd, region, 0); ret == 0 {
		procDeleteObject.Call(region)
	}
}

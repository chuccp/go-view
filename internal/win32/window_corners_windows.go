//go:build windows

package win32

import (
	"math"
	"unsafe"
)

var (
	procCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	procDwmSetCorner       = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	dwmwaWindowCornerPreference = 33
	dwmwaBorderColor            = 34
	dwmwcpRound                 = 2
	dwmwaColorNone              = 0xFFFFFFFE
	dwmwaColorDefault           = 0xFFFFFFFF
)

// SetBorderVisible controls the Windows 11 DWM border and automatic clipping.
// The popup draws its own rounded surface and shadow, so native corner clipping
// must be disabled together with the border.
func (w *win32Window) SetBorderVisible(visible bool) {
	if w == nil || w.hwnd == 0 {
		return
	}
	corner := int32(dwmwcpRound)
	border := uint32(dwmwaColorDefault)
	if !visible {
		border = dwmwaColorNone
	}
	procDwmSetCorner.Call(
		w.hwnd,
		dwmwaWindowCornerPreference,
		uintptr(unsafe.Pointer(&corner)),
		4,
	)
	procDwmSetCorner.Call(
		w.hwnd,
		dwmwaBorderColor,
		uintptr(unsafe.Pointer(&border)),
		4,
	)
}

// SetCornerRadius clips the native window to a rounded rectangular region.
func (w *win32Window) SetCornerRadius(radius int) {
	if w == nil || w.hwnd == 0 || radius < 0 {
		return
	}
	preference := int32(dwmwcpRound)
	if hr, _, _ := procDwmSetCorner.Call(
		w.hwnd,
		dwmwaWindowCornerPreference,
		uintptr(unsafe.Pointer(&preference)),
		4,
	); hr == 0 {
		return
	}
	var bounds rect
	if ret, _, _ := procGetWindowRect.Call(
		w.hwnd,
		uintptr(unsafe.Pointer(&bounds)),
	); ret == 0 {
		return
	}
	scale := float64(w.dpi()) / 96
	if scale <= 0 {
		scale = 1
	}
	width := bounds.right - bounds.left + 1
	height := bounds.bottom - bounds.top + 1
	diameter := int32(math.Round(float64(radius*2) * scale))
	region, _, _ := procCreateRoundRectRgn.Call(
		0,
		0,
		uintptr(int32ToUintptr(width)),
		uintptr(int32ToUintptr(height)),
		uintptr(int32ToUintptr(diameter)),
		uintptr(int32ToUintptr(diameter)),
	)
	if region == 0 {
		return
	}
	if ret, _, _ := procSetWindowRgn.Call(w.hwnd, region, 1); ret == 0 {
		procDeleteObject.Call(region)
	}
}

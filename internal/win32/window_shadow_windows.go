//go:build windows

package win32

import "unsafe"

var procDwmExtendFrame = dwmapi.NewProc("DwmExtendFrameIntoClientArea")

type dwmMargins struct {
	cxLeftWidth    int32
	cxRightWidth   int32
	cyTopHeight    int32
	cyBottomHeight int32
}

// enableSystemShadow asks DWM to extend the native frame by one pixel. A
// borderless top-level window otherwise suppresses the system drop shadow even
// though WS_THICKFRAME remains set for resize borders.
func enableSystemShadow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if err := procDwmExtendFrame.Find(); err != nil {
		return
	}
	margins := dwmMargins{
		cxLeftWidth: 1, cxRightWidth: 1, cyTopHeight: 1, cyBottomHeight: 1,
	}
	procDwmExtendFrame.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
}

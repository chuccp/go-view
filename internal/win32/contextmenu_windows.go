//go:build windows

package win32

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

var _ system.ContextMenuBackend = (*win32Window)(nil)

// PopupContextMenu presents a Win32 popup menu and routes the selected ID.
func (w *win32Window) PopupContextMenu(
	items []system.MenuItem,
	handler func(id int),
	x, y float32,
) bool {
	if w == nil || w.hwnd == 0 {
		return false
	}
	menu := buildWin32PopupMenu(items)
	if menu == 0 {
		return false
	}
	defer procDestroyMenu.Call(menu)
	scale := float64(w.dpi()) / 96
	if scale <= 0 {
		scale = 1
	}
	screen := point{
		x: int32(math.Round(float64(x) * scale)),
		y: int32(math.Round(float64(y) * scale)),
	}
	procClientToScreen.Call(w.hwnd, uintptr(unsafe.Pointer(&screen)))
	command, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightButton|tpmReturnCmd,
		uintptr(int32(screen.x)),
		uintptr(int32(screen.y)),
		0,
		w.hwnd,
		0,
	)
	if command != 0 && handler != nil {
		handler(int(command))
	}
	return true
}

//go:build windows

package win32

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

const monitorInfoPrimary = 0x00000001

type monitorInfoExW struct {
	size    uint32
	monitor rect
	work    rect
	flags   uint32
	device  [32]uint16
}

type rawDisplay struct {
	id      string
	bounds  rect
	work    rect
	dpi     float32
	primary bool
}

var (
	shcore = syscall.NewLazyDLL("shcore.dll")

	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetDpiForMonitor    = shcore.NewProc("GetDpiForMonitor")

	displayMu       sync.Mutex
	enumerated      []rawDisplay
	monitorCallback = syscall.NewCallback(func(monitor, _ uintptr, _ uintptr, _ uintptr) uintptr {
		info := monitorInfoExW{size: uint32(unsafe.Sizeof(monitorInfoExW{}))}
		if result, _, _ := procGetMonitorInfoW.Call(
			monitor,
			uintptr(unsafe.Pointer(&info)),
		); result == 0 {
			return 1
		}
		dpi := float32(96)
		var dpiX, dpiY uint32
		if err := procGetDpiForMonitor.Find(); err == nil {
			if result, _, _ := procGetDpiForMonitor.Call(
				monitor,
				0, // MDT_EFFECTIVE_DPI
				uintptr(unsafe.Pointer(&dpiX)),
				uintptr(unsafe.Pointer(&dpiY)),
			); result == 0 && dpiX > 0 {
				dpi = float32(dpiX)
			}
		}
		enumerated = append(enumerated, rawDisplay{
			id:      syscall.UTF16ToString(info.device[:]),
			bounds:  info.monitor,
			work:    info.work,
			dpi:     dpi,
			primary: info.flags&monitorInfoPrimary != 0,
		})
		return 1
	})
)

var _ system.DisplayProvider = (*Platform)(nil)

// Displays enumerates monitors in primary-relative DIPs.
func (p *Platform) Displays() []system.Display {
	displayMu.Lock()
	defer displayMu.Unlock()
	enumerated = nil
	procEnumDisplayMonitors.Call(0, 0, monitorCallback, 0)
	if len(enumerated) == 0 {
		return nil
	}
	primary := enumerated[0]
	for _, display := range enumerated {
		if display.primary {
			primary = display
			break
		}
	}
	out := make([]system.Display, 0, len(enumerated))
	for _, display := range enumerated {
		scale := display.dpi / 96
		if scale <= 0 {
			scale = 1
		}
		primaryScale := primary.dpi / 96
		if primaryScale <= 0 {
			primaryScale = 1
		}
		bounds := dipRectRelative(display.bounds, primary.bounds, scale, primaryScale)
		work := dipRectRelative(display.work, primary.bounds, scale, primaryScale)
		out = append(out, system.Display{
			ID:          display.id,
			Bounds:      bounds,
			WorkArea:    work,
			ScaleFactor: scale,
			Primary:     display.primary,
		})
	}
	return out
}

func dipRectRelative(value, primary rect, scale, primaryScale float32) view.Rect {
	left := float32(value.left-primary.left) / primaryScale
	top := float32(value.top-primary.top) / primaryScale
	return view.Rect{
		Left:   left,
		Top:    top,
		Right:  left + float32(value.right-value.left)/scale,
		Bottom: top + float32(value.bottom-value.top)/scale,
	}
}

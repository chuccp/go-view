//go:build windows

package win32

import (
	"sync"
	"syscall"
	"time"

	"github.com/chuccp/go-view/async"
	"github.com/chuccp/go-view/internal/system"
)

var (
	dwmapi       = syscall.NewLazyDLL("dwmapi.dll")
	procDwmFlush = dwmapi.NewProc("DwmFlush")
	dwmFlushOnce sync.Once
	dwmFlushErr  error
)

// windowsFrameDriver is process-wide. One goroutine waits for the compositor
// clock and then posts one WM_APP_FRAME to every active HWND.
type windowsFrameDriver struct {
	mu      sync.Mutex
	windows map[uintptr]struct{}
	stop    chan struct{}
	running bool
}

var sharedFrameDriver = windowsFrameDriver{
	windows: make(map[uintptr]struct{}),
}

var _ system.AnimationDriver = (*win32Window)(nil)

func (d *windowsFrameDriver) setActive(hwnd uintptr, active bool) {
	if d == nil || hwnd == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if active {
		d.windows[hwnd] = struct{}{}
	} else {
		delete(d.windows, hwnd)
	}
	if len(d.windows) != 0 && !d.running {
		stop := make(chan struct{})
		d.stop = stop
		d.running = true
		async.Go(func() error {
			d.run(stop)
			return nil
		})
		return
	}
	if len(d.windows) == 0 && d.running {
		d.running = false
		if d.stop != nil {
			close(d.stop)
			d.stop = nil
		}
	}
}

func (d *windowsFrameDriver) run(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		default:
		}

		dwmFlushOnce.Do(func() { dwmFlushErr = procDwmFlush.Find() })
		if dwmFlushErr == nil {
			result, _, _ := procDwmFlush.Call()
			if int32(uint32(result)) < 0 {
				time.Sleep(16 * time.Millisecond)
			}
		} else {
			time.Sleep(16 * time.Millisecond)
		}

		select {
		case <-stop:
			return
		default:
		}
		d.mu.Lock()
		for hwnd := range d.windows {
			if candidate := lookupWin32Window(hwnd); candidate != nil {
				candidate.postFrame()
			}
		}
		d.mu.Unlock()
	}
}

// SetAnimationActive adds or removes this window from the shared compositor
// frame driver. The driver stops as soon as the process has no active windows.
func (w *win32Window) SetAnimationActive(active bool) {
	if w == nil || w.hwnd == 0 {
		return
	}
	w.animationActive.Store(active)
	if active {
		// Animation frames paint directly. Drop any WM_PAINT queued by the
		// state update that activated the driver, avoiding a duplicate paint.
		procValidateRect.Call(w.hwnd, 0)
	}
	sharedFrameDriver.setActive(w.hwnd, active)
}

func (w *win32Window) postFrame() {
	if w == nil || w.hwnd == 0 || !w.framePending.CompareAndSwap(false, true) {
		return
	}
	procPostMessageW.Call(w.hwnd, wmAppFrame, 0, 0)
}

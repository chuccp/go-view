//go:build windows && (amd64 || arm64)

package win32

import (
	"fmt"
	"math"
	"os"
	"syscall"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/internal/util"
	"github.com/chuccp/go-view/view"
)

func (w *win32Window) Show() {
	if w.captionless && !w.transparent {
		enableSystemShadow(w.hwnd)
	}
	procShowWindow.Call(w.hwnd, swShow)
	procUpdateWindow.Call(w.hwnd)
}

// ShowInactive shows the window without activating it or moving focus.
func (w *win32Window) ShowInactive() {
	if w == nil || w.hwnd == 0 {
		return
	}
	if w.captionless && !w.transparent {
		enableSystemShadow(w.hwnd)
	}
	procShowWindow.Call(w.hwnd, swShowNoActivate)
	procUpdateWindow.Call(w.hwnd)
}

func (w *win32Window) Hide() {
	procShowWindow.Call(w.hwnd, swHide)
}

func (w *win32Window) Focus() {
	procSetForegroundWindow.Call(w.hwnd)
	procSetFocus.Call(w.hwnd)
}

func (w *win32Window) SetTitle(title string) {
	p, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	procSetWindowTextW.Call(w.hwnd, uintptr(unsafe.Pointer(p)))
}

func (w *win32Window) SetSize(width, height int) {
	dpi := w.dpi()
	clientW := int32(math.Round(float64(width) * float64(dpi) / 96))
	clientH := int32(math.Round(float64(height) * float64(dpi) / 96))
	if clientW < 1 || clientH < 1 {
		return
	}
	var r rect
	if ret, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r))); ret == 0 {
		return
	}
	style := windowStyle(w.resizable, w.captionless)
	outerW, outerH := adjustedWindowSize(clientW, clientH, style, 0, uint32(dpi))
	procSetWindowPos.Call(
		w.hwnd, 0,
		uintptr(r.left), uintptr(r.top),
		uintptr(outerW), uintptr(outerH),
		swpNoZOrder|swpNoActivate,
	)
}

func (w *win32Window) SetPosition(x, y int) {
	dpi := w.dpi()
	px := int32(math.Round(float64(x) * float64(dpi) / 96))
	py := int32(math.Round(float64(y) * float64(dpi) / 96))
	procSetWindowPos.Call(
		w.hwnd, 0,
		uintptr(px), uintptr(py),
		0, 0,
		swpNoZOrder|swpNoActivate|swpNoSize,
	)
}

func (w *win32Window) Invalidate() {
	if w.animationActive.Load() {
		return
	}
	procInvalidateRect.Call(w.hwnd, 0, 0)
}

// finishInteractiveSizeMove publishes and presents one complete frame after
// Windows leaves its modal move/resize loop. Without this final invalidation
// the compositor can keep displaying the stretched bitmap captured during the
// loop even though the retained view tree already has its final dimensions.
func (w *win32Window) finishInteractiveSizeMove() {
	if w == nil {
		return
	}
	if redraw, ok := w.host.(system.FullRedrawHost); ok {
		redraw.RequestFullRedraw()
	}
	if w.hwnd == 0 {
		return
	}
	procInvalidateRect.Call(w.hwnd, 0, 0)
	procUpdateWindow.Call(w.hwnd)
}

// InvalidateRect marks one DIP rectangle for repaint.
func (w *win32Window) InvalidateRect(region view.Rect) {
	if w == nil || w.hwnd == 0 || w.animationActive.Load() ||
		region.Right <= region.Left || region.Bottom <= region.Top {
		return
	}
	scale := float64(w.dpi()) / 96
	if scale <= 0 {
		scale = 1
	}
	r := rect{
		left:   int32(math.Floor(float64(region.Left) * scale)),
		top:    int32(math.Floor(float64(region.Top) * scale)),
		right:  int32(math.Ceil(float64(region.Right) * scale)),
		bottom: int32(math.Ceil(float64(region.Bottom) * scale)),
	}
	procInvalidateRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)), 0)
}

func (w *win32Window) Wake() {
	procPostMessageW.Call(w.hwnd, wmAppWake, 0, 0)
}

func (w *win32Window) Destroy() {
	w.SetAnimationActive(false)
	if w.sceneRenderer != nil {
		if !w.sceneRenderer.close() {
			procShowWindow.Call(w.hwnd, swHide)
			procEnableWindow.Call(w.hwnd, 0)
			return
		}
		w.sceneRenderer = nil
	}
	if w.measureCanvas != nil {
		w.measureCanvas.dispose()
		w.measureCanvas = nil
	}
	destroyWindowNativeViews(w)
	win32RegistryMu.Lock()
	delete(win32Registry, w.hwnd)
	win32RegistryMu.Unlock()
	if w.backend != nil {
		if menu := w.backend.menuHandles[w.hwnd]; menu != 0 {
			procSetMenuW.Call(w.hwnd, 0)
			procDestroyMenu.Call(menu)
			delete(w.backend.menuHandles, w.hwnd)
		}
	}
	if w.canvas != nil {
		w.canvas.dispose()
		w.canvas = nil
	}
	acceptDroppedFiles(w.hwnd, false)
	unregisterSessionNotification(w.hwnd)
	if w.iconSmall != 0 {
		procDestroyIcon.Call(w.iconSmall)
		w.iconSmall = 0
	}
	if w.iconLarge != 0 {
		procDestroyIcon.Call(w.iconLarge)
		w.iconLarge = 0
	}
	procDestroyWindow.Call(w.hwnd)
}

func (w *win32Window) Metrics() (float32, float32, float32) {
	var r rect
	if ret, _, _ := procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r))); ret == 0 {
		return 0, 0, 0
	}
	dpi := w.dpi()
	if dpi <= 0 {
		dpi = 96
	}
	wpx := float32(r.right - r.left)
	hpx := float32(r.bottom - r.top)
	scale := dpi / 96
	return wpx / scale, hpx / scale, scale
}

func (w *win32Window) dpi() float32 {
	if err := procGetDpiForWindow.Find(); err == nil {
		if ret, _, _ := procGetDpiForWindow.Call(w.hwnd); ret > 0 {
			return float32(ret)
		}
	}
	return systemDPI()
}

func systemDPI() float32 {
	if err := procGetDpiForSystem.Find(); err == nil {
		if ret, _, _ := procGetDpiForSystem.Call(); ret > 0 {
			return float32(ret)
		}
	}
	return 96
}

func lookupWin32Window(hwnd uintptr) *win32Window {
	win32RegistryMu.RLock()
	w := win32Registry[hwnd]
	win32RegistryMu.RUnlock()
	return w
}

func (w *win32Window) paint() {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer procEndPaint.Call(w.hwnd, uintptr(unsafe.Pointer(&ps)))
	w.paintToDC(hdc)
}

func (w *win32Window) paintToDC(hdc uintptr) {
	if w.host == nil {
		return
	}
	width, height, density := w.Metrics()
	if width <= 0 || height <= 0 {
		return
	}
	if w.sceneRenderer != nil {
		builder, ok := w.host.(system.SceneHost)
		if !ok {
			return
		}
		if state, ok := w.host.(system.PaintStateProvider); ok && !state.NeedsPaint() {
			w.sceneRenderer.repaint()
			return
		}
		if w.measureCanvas == nil || absFloat32(w.measureDensity-density) >= 0.001 {
			if w.measureCanvas != nil {
				w.measureCanvas.dispose()
			}
			measure, err := newSceneMeasureCanvas(density, !w.transparent)
			if err != nil {
				return
			}
			w.measureCanvas = measure
			w.measureDensity = density
		}
		started := time.Now()
		scene := builder.BuildFrame(w.measureCanvas)
		buildDuration := time.Since(started)
		published := w.sceneRenderer.publish(scene)
		if os.Getenv("GOUI_FRAME_STATS") != "" {
			generation := uint64(0)
			commands := 0
			if scene != nil {
				generation = scene.Generation
				commands = scene.CommandCount()
			}
			telemetry := view.FrameTelemetry{}
			if provider, ok := w.host.(system.FrameTelemetryProvider); ok {
				telemetry = provider.LastFrameTelemetry()
			}
			fmt.Fprintf(
				os.Stderr,
				"goview: ui scene generation=%d commands=%d build=%s published=%v layout=%s record=%s nodes=%d/%d damage=%.2f%% jank=%v\n",
				generation,
				commands,
				buildDuration,
				published,
				telemetry.Layout,
				telemetry.Record,
				telemetry.RecordedNodes,
				telemetry.ReusedNodes,
				telemetry.DamageRatio*100,
				telemetry.Jank,
			)
		}
		return
	}
	canvas, err := w.canvasFor(width, height, density)
	if err != nil {
		return
	}
	canvas.beginFrame()
	defer func() {
		if !canvas.presentFrame(hdc) {
			canvas.dispose()
			w.canvas = nil
			procInvalidateRect.Call(w.hwnd, 0, 0)
		}
	}()
	w.host.Paint(canvas)
}

func (w *win32Window) paintDirect() bool {
	if w == nil || w.hwnd == 0 {
		return false
	}
	hdc, _, _ := procGetDC.Call(w.hwnd)
	if hdc == 0 {
		return false
	}
	defer procReleaseDC.Call(w.hwnd, hdc)
	w.paintToDC(hdc)
	return true
}

func (w *win32Window) canvasFor(width, height, density float32) (windowCanvas, error) {
	if w.canvas != nil &&
		absFloat32(w.canvas.metrics().width-width) < 0.01 &&
		absFloat32(w.canvas.metrics().height-height) < 0.01 &&
		absFloat32(w.canvas.metrics().density-density) < 0.001 {
		return w.canvas, nil
	}
	if w.canvas != nil {
		w.canvas.dispose()
		w.canvas = nil
	}
	var canvas windowCanvas
	var err error
	if w.transparent {
		canvas, err = newLayeredCanvas(w.hwnd, width, height, density)
		if err != nil {
			return nil, err
		}
		if layered, ok := canvas.(*layeredCanvas); ok {
			layered.opacity = util.Clamp01(w.opacity)
		}
	} else {
		canvas, err = newWindowCanvas(w.hwnd, width, height, density)
		if err != nil {
			return nil, err
		}
	}
	w.canvas = canvas
	return canvas, nil
}

func absFloat32(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func (w *win32Window) trackMouse() {
	if w.tracking {
		return
	}
	tme := trackMouseEventT{
		dwFlags:   tmeLeave,
		hwndTrack: w.hwnd,
	}
	tme.cbSize = uint32(unsafe.Sizeof(tme))
	if ret, _, _ := procTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme))); ret != 0 {
		w.tracking = true
	}
}

func (w *win32Window) clientPoint(lParam uintptr) (float32, float32) {
	dpi := w.dpi()
	scale := dpi / 96
	if scale <= 0 {
		scale = 1
	}
	x := int32(int16(uint16(lParam & 0xffff)))
	y := int32(int16(uint16((lParam >> 16) & 0xffff)))
	return float32(x) / scale, float32(y) / scale
}

func (w *win32Window) screenPoint(lParam uintptr) (float32, float32) {
	pt := point{
		x: int32(int16(uint16(lParam & 0xffff))),
		y: int32(int16(uint16((lParam >> 16) & 0xffff))),
	}
	procScreenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
	dpi := w.dpi()
	scale := dpi / 96
	if scale <= 0 {
		scale = 1
	}
	return float32(pt.x) / scale, float32(pt.y) / scale
}

func mouseButtonForMessage(message uintptr) view.MouseButton {
	switch message {
	case wmRButtonDn, wmRButtonUp:
		return view.MouseRight
	case wmMButtonDn, wmMButtonUp:
		return view.MouseMiddle
	default:
		return view.MouseLeft
	}
}

func keyPressed(vk int) bool {
	ret, _, _ := procGetKeyState.Call(uintptr(vk))
	return int16(ret) < 0
}

func keyRune(vk uintptr) rune {
	if err := procGetKeyboardState.Find(); err != nil {
		return 0
	}
	var state [256]byte
	if ret, _, _ := procGetKeyboardState.Call(uintptr(unsafe.Pointer(&state[0]))); ret == 0 {
		return 0
	}
	scan, _, _ := procMapVirtualKeyW.Call(vk, 0)
	var buf [4]uint16
	n, _, _ := procToUnicode.Call(
		vk, scan,
		uintptr(unsafe.Pointer(&state[0])),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)), 0,
	)
	if int32(n) == 1 {
		return rune(buf[0])
	}
	return 0
}

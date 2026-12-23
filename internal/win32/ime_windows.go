//go:build windows

package win32

import (
	"math"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/chuccp/go-view/internal/system"
)

const (
	wmImeSetContext       = 0x0281
	wmImeStartComposition = 0x010D
	wmImeEndComposition   = 0x010E
	wmImeComposition      = 0x010F

	iscShowUICompositionWindow = 0x80000000

	gcsCompStr   = 0x0008
	gcsCursorPos = 0x0080
	gcsResultStr = 0x0800
	cfsPoint     = 0x0002
	cfsForcePos  = 0x0200
	cfsCandidate = 0x0040
)

var (
	imm32 = syscall.NewLazyDLL("imm32.dll")

	procImmGetContext            = imm32.NewProc("ImmGetContext")
	procImmReleaseContext        = imm32.NewProc("ImmReleaseContext")
	procImmSetCompositionWindow  = imm32.NewProc("ImmSetCompositionWindow")
	procImmSetCandidateWindow    = imm32.NewProc("ImmSetCandidateWindow")
	procImmGetCompositionStringW = imm32.NewProc("ImmGetCompositionStringW")
)

type compositionForm struct {
	style      uint32
	currentPos point
	area       rect
}

type candidateForm struct {
	index      uint32
	style      uint32
	currentPos point
	area       rect
}

func (w *win32Window) imeContext() (uintptr, bool) {
	himc, _, _ := procImmGetContext.Call(w.hwnd)
	return himc, himc != 0
}

// positionIME places the IME composition and candidate windows at the caret.
func (w *win32Window) positionIME() {
	himc, ok := w.imeContext()
	if !ok {
		return
	}
	defer procImmReleaseContext.Call(w.hwnd, himc)
	provider, ok := w.host.(system.CaretProvider)
	if !ok {
		return
	}
	cx, cy, _, ch, ok := provider.CaretRect()
	if !ok {
		return
	}
	scale := w.dpi() / 96
	if scale <= 0 {
		scale = 1
	}
	x := int32(math.Round(float64(cx * scale)))
	y := int32(math.Round(float64((cy + ch) * scale)))

	composition := compositionForm{
		style:      cfsPoint | cfsForcePos,
		currentPos: point{x: x, y: y},
	}
	procImmSetCompositionWindow.Call(himc, uintptr(unsafe.Pointer(&composition)))

	candidate := candidateForm{
		style:      cfsCandidate,
		currentPos: point{x: x, y: y + 2},
	}
	procImmSetCandidateWindow.Call(himc, uintptr(unsafe.Pointer(&candidate)))
}

// handleIMEComposition processes WM_IME_COMPOSITION. It returns true when the
// message was consumed and must not reach DefWindowProc.
func (w *win32Window) handleIMEComposition(wParam, lParam uintptr) bool {
	if w.host == nil {
		return false
	}
	flags := uint32(lParam)
	if flags&gcsResultStr == 0 && flags&gcsCompStr == 0 && flags&gcsCursorPos == 0 {
		return false
	}
	himc, ok := w.imeContext()
	if !ok {
		return false
	}
	defer procImmReleaseContext.Call(w.hwnd, himc)

	if flags&gcsResultStr != 0 {
		result, ok := compositionString(himc, gcsResultStr)
		if !ok {
			return false
		}
		w.host.Composition("", 0)
		if result != "" {
			w.host.TextInputString(result)
		}
		return true
	}
	composition, ok := compositionString(himc, gcsCompStr)
	if !ok {
		return false
	}
	cursorUnit := compositionCursor(himc)
	cursor := utf16UnitsToRunes(composition, cursorUnit)
	w.host.Composition(composition, cursor)
	w.positionIME()
	return true
}

func compositionString(himc uintptr, flag uint32) (string, bool) {
	size, _, _ := procImmGetCompositionStringW.Call(himc, uintptr(flag), 0, 0)
	n := int32(uint32(size))
	if n < 0 {
		return "", false
	}
	if n == 0 {
		return "", true
	}
	chars := make([]uint16, int(n)/2+1)
	ret, _, _ := procImmGetCompositionStringW.Call(
		himc,
		uintptr(flag),
		uintptr(unsafe.Pointer(&chars[0])),
		uintptr(n),
	)
	got := int32(uint32(ret))
	if got < 0 {
		return "", false
	}
	count := int(got) / 2
	if count > len(chars) {
		count = len(chars)
	}
	return string(utf16.Decode(chars[:count])), true
}

func compositionCursor(himc uintptr) int {
	ret, _, _ := procImmGetCompositionStringW.Call(himc, gcsCursorPos, 0, 0)
	return int(int32(uint32(ret)))
}

func utf16UnitsToRunes(text string, units int) int {
	if units <= 0 {
		return 0
	}
	count := 0
	for _, r := range text {
		if units <= 0 {
			break
		}
		if r > 0xffff {
			units -= 2
		} else {
			units--
		}
		count++
	}
	return count
}

//go:build windows

package win32

import (
	"testing"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func layeredPixel(c *layeredCanvas, x, y int) uint32 {
	if c == nil || c.surface == nil || x < 0 || y < 0 ||
		x >= int(c.surface.widthPx) || y >= int(c.surface.heightPx) {
		return 0
	}
	return *(*uint32)(unsafe.Add(c.surface.bits, (y*int(c.surface.widthPx)+x)*4))
}

func TestLayeredCanvasPremultipliedAlpha(t *testing.T) {
	canvas, err := newLayeredCanvas(0, 64, 40, 1)
	if err != nil {
		t.Skipf("layered canvas unavailable: %v", err)
	}
	defer canvas.dispose()

	if canvas.SupportsPartialPaint() {
		t.Fatal("layered canvas must not preserve pixels between frames")
	}

	canvas.beginFrame()
	canvas.DrawRect(
		view.Rect{Left: 4, Top: 4, Right: 24, Bottom: 24},
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	canvas.DrawRect(
		view.Rect{Left: 32, Top: 4, Right: 52, Bottom: 24},
		view.Paint{Color: view.RGBA(0, 255, 0, 0.5)},
	)
	if !canvas.presentFrame(0) {
		t.Fatal("layered present failed")
	}

	if got := layeredPixel(canvas, 2, 2); got != 0 {
		t.Fatalf("untouched pixel = 0x%08x, want 0", got)
	}
	red := layeredPixel(canvas, 10, 10)
	if a := uint8(red >> 24); a != 0xff {
		t.Fatalf("opaque alpha = 0x%02x, want 0xff (pixel 0x%08x)", a, red)
	}
	if r := uint8(red >> 16); r != 0xff {
		t.Fatalf("opaque red = 0x%02x, want 0xff (pixel 0x%08x)", r, red)
	}
	green := layeredPixel(canvas, 40, 10)
	if a := uint8(green >> 24); a < 124 || a > 132 {
		t.Fatalf("half alpha = 0x%02x, want ~0x80 (pixel 0x%08x)", a, green)
	}
	if g := uint8(green >> 8); g < 124 || g > 132 {
		t.Fatalf("premultiplied green = 0x%02x, want ~0x80 (pixel 0x%08x)", g, green)
	}
	if r := uint8(green >> 16); r != 0 {
		t.Fatalf("red channel = 0x%02x, want 0 (pixel 0x%08x)", r, green)
	}
}

func TestLayeredCanvasDrawsTextWithAlpha(t *testing.T) {
	canvas, err := newLayeredCanvas(0, 120, 48, 1)
	if err != nil {
		t.Skipf("layered canvas unavailable: %v", err)
	}
	defer canvas.dispose()

	canvas.beginFrame()
	canvas.DrawText("透明 pet", 6, 32, view.Paint{
		Color:    view.RGB(20, 20, 20),
		TextSize: 20,
	})
	if !canvas.presentFrame(0) {
		t.Fatal("layered present failed")
	}

	covered, antialiased := 0, 0
	for y := 0; y < 48; y++ {
		for x := 0; x < 120; x++ {
			alpha := uint8(layeredPixel(canvas, x, y) >> 24)
			if alpha != 0 {
				covered++
			}
			if alpha != 0 && alpha != 0xff {
				antialiased++
			}
		}
	}
	if covered == 0 {
		t.Fatal("text produced no pixels")
	}
	if antialiased == 0 {
		t.Fatal("text produced no antialiased alpha")
	}
}

func TestLayeredCanvasClearBetweenFrames(t *testing.T) {
	canvas, err := newLayeredCanvas(0, 32, 32, 1)
	if err != nil {
		t.Skipf("layered canvas unavailable: %v", err)
	}
	defer canvas.dispose()

	canvas.beginFrame()
	canvas.DrawRect(
		view.Rect{Right: 32, Bottom: 32},
		view.Paint{Color: view.RGB(0, 0, 255)},
	)
	if !canvas.presentFrame(0) {
		t.Fatal("first present failed")
	}

	canvas.beginFrame()
	if !canvas.presentFrame(0) {
		t.Fatal("second present failed")
	}
	if got := layeredPixel(canvas, 16, 16); got != 0 {
		t.Fatalf("pixel survived an empty frame: 0x%08x", got)
	}
}

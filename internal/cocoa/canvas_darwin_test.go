//go:build darwin

package cocoa

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestCanvasDrawsShapesAtRetinaScale(t *testing.T) {
	c := newBitmapCanvas(40, 20, 2)
	if c == nil {
		t.Fatal("newBitmapCanvas returned nil")
	}
	defer c.dispose()

	c.DrawRect(view.Rect{Right: 40, Bottom: 20}, view.Paint{Color: view.RGB(255, 255, 255)})
	c.DrawRect(
		view.Rect{Left: 5, Top: 5, Right: 15, Bottom: 15},
		view.Paint{Color: view.RGBA(0, 0, 255, 0.5)},
	)
	if got := c.pixel(20, 20); got != (view.Color{R: 127, G: 127, B: 255, A: 255}) {
		t.Fatalf("blended pixel = %+v", got)
	}

	c.DrawRoundRect(
		view.Rect{Left: 22, Top: 5, Right: 38, Bottom: 15},
		4,
		view.Paint{Color: view.RGB(0, 255, 0)},
	)
	if got := c.pixel(60, 20); got != (view.Color{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("round rect center = %+v", got)
	}
	if got := c.pixel(45, 11); got == (view.Color{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("round rect corner was filled: %+v", got)
	}
}

func TestCanvasDrawsImageAndText(t *testing.T) {
	img := view.NewImage(2, 2)
	img.Set(0, 0, view.RGB(255, 0, 0))
	img.Set(1, 0, view.RGB(0, 255, 0))
	img.Set(0, 1, view.RGB(0, 0, 255))
	img.Set(1, 1, view.RGB(255, 255, 255))

	c := newBitmapCanvas(40, 25, 1)
	if c == nil {
		t.Fatal("newBitmapCanvas returned nil")
	}
	defer c.dispose()

	c.DrawRect(view.Rect{Right: 40, Bottom: 25}, view.Paint{Color: view.RGB(0, 0, 0)})
	c.DrawImage(img, view.Rect{Left: 10, Top: 5, Right: 30, Bottom: 25}, view.Paint{})
	cases := []struct {
		x, y int
		want view.Color
	}{
		{13, 8, view.RGB(255, 0, 0)},
		{27, 8, view.RGB(0, 255, 0)},
		{13, 21, view.RGB(0, 0, 255)},
		{27, 21, view.RGB(255, 255, 255)},
	}
	for _, tc := range cases {
		if got := c.pixel(tc.x, tc.y); got != tc.want {
			t.Fatalf("image pixel(%d,%d) = %+v, want %+v", tc.x, tc.y, got, tc.want)
		}
	}

	text := "go-view 中文"
	size := c.MeasureText(text, view.Paint{TextSize: 14})
	if size.Width <= 0 || size.Height <= 0 {
		t.Fatalf("MeasureText = %+v", size)
	}
	c.DrawText(text, 2, 16, view.Paint{Color: view.RGB(255, 255, 255), TextSize: 14})
	changed := false
	for y := 0; y < 20 && !changed; y++ {
		for x := 0; x < 40; x++ {
			if got := c.pixel(x, y); got != (view.Color{R: 0, G: 0, B: 0, A: 255}) &&
				got != (view.Color{R: 255, G: 255, B: 255, A: 255}) {
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatal("DrawText changed no pixels")
	}
	for _, paint := range []view.Paint{
		{TextSize: 14, Italic: true},
		{TextSize: 14, Monospace: true},
		{TextSize: 14, Bold: true, Italic: true, Monospace: true},
	} {
		styled := c.MeasureText("styled", paint)
		if styled.Width <= 0 || styled.Height <= 0 {
			t.Fatalf("styled MeasureText(%+v) = %+v", paint, styled)
		}
		paint.Color = view.RGB(255, 255, 255)
		c.DrawText("styled", 2, 16, paint)
	}
}

func TestCoreTextMetricsMatchMeasuredLineBox(t *testing.T) {
	var c canvas
	paint := view.Paint{TextSize: 16, FontFamily: "Menlo"}
	for _, text := range []string{"Hg", "计数器", "A中文…"} {
		size := c.MeasureText(text, paint)
		metrics := c.MeasureTextMetrics(text, paint)
		if metrics.Width != size.Width || metrics.Height != size.Height ||
			metrics.Ascent <= 0 || metrics.Descent <= 0 ||
			metrics.Ascent+metrics.Descent != metrics.Height {
			t.Fatalf("Core Text metrics for %q = %+v, size=%+v",
				text, metrics, size)
		}
	}

	spaced := paint
	spaced.LetterSpacing = 2
	plain := paint
	metrics := c.MeasureTextMetrics("ABC", spaced)
	if metrics.Width <= c.MeasureText("ABC", plain).Width ||
		metrics.Ascent <= 0 || metrics.Descent <= 0 {
		t.Fatalf("Core Text letter-spaced metrics = %+v", metrics)
	}
}

func TestCanvasSaveRestoreAndClip(t *testing.T) {
	c := newBitmapCanvas(20, 20, 1)
	if c == nil {
		t.Fatal("newBitmapCanvas returned nil")
	}
	defer c.dispose()

	c.DrawRect(view.Rect{Right: 20, Bottom: 20}, view.Paint{Color: view.RGB(255, 255, 255)})
	c.Save()
	c.Translate(5, 0)
	c.ClipRect(view.Rect{Right: 5, Bottom: 20})
	c.DrawRect(view.Rect{Right: 20, Bottom: 20}, view.Paint{Color: view.RGB(255, 0, 0)})
	c.Restore()

	if got := c.pixel(2, 5); got != (view.Color{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("outside clip = %+v", got)
	}
	if got := c.pixel(7, 5); got != (view.Color{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("inside clip = %+v", got)
	}
	if got := c.pixel(15, 5); got != (view.Color{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("restored clip = %+v", got)
	}
}

func TestOnlyWindowCanvasSupportsPartialPaint(t *testing.T) {
	if !(canvas{}).SupportsPartialPaint() {
		t.Fatal("window-backed canvas should support partial paint")
	}
	if (canvas{transparent: true}).SupportsPartialPaint() {
		t.Fatal("transparent window canvas must request a full paint")
	}
	bitmap := newBitmapCanvas(20, 20, 1)
	if bitmap == nil {
		t.Fatal("newBitmapCanvas returned nil")
	}
	defer bitmap.dispose()
	if bitmap.SupportsPartialPaint() {
		t.Fatal("new bitmap surfaces must request a full paint")
	}
}

func TestTransparentHitMaskTracksAlpha(t *testing.T) {
	mask := newBitmapCanvas(20, 20, 1)
	if mask == nil {
		t.Fatal("newBitmapCanvas returned nil")
	}
	defer mask.dispose()

	mask.DrawRect(
		view.Rect{Left: 8, Top: 8, Right: 12, Bottom: 12},
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	if alpha := mask.pixel(2, 2).A; alpha != 0 {
		t.Fatalf("transparent pixel alpha = %d, want 0", alpha)
	}
	if alpha := mask.pixel(10, 10).A; alpha != 255 {
		t.Fatalf("opaque pixel alpha = %d, want 255", alpha)
	}

	mask.clear()
	if alpha := mask.pixel(10, 10).A; alpha != 0 {
		t.Fatalf("cleared pixel alpha = %d, want 0", alpha)
	}
}

//go:build windows && (amd64 || arm64)

package win32

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestD2DTextRendersColorEmoji(t *testing.T) {
	surface := newD2DTestSurface(t, 72, 72)
	paint := view.Paint{Color: view.RGB(255, 255, 255), TextSize: 40}
	surface.canvas.DrawText(
		"😀",
		8,
		56,
		paint,
	)
	if size := surface.canvas.MeasureText("😀", paint); size.Width <= 0 || size.Height <= 0 {
		t.Fatalf("emoji measurement = %+v", size)
	}
	surface.finish()

	colored := 0
	for y := 8; y < 68; y++ {
		for x := 8; x < 68; x++ {
			rgb := d2dTestRGB(surface, x, y)
			red := rgb >> 16 & 0xff
			green := rgb >> 8 & 0xff
			blue := rgb & 0xff
			if red > 80 && green > 50 && blue < 120 &&
				(red-blue > 30 || green-blue > 20) {
				colored++
			}
		}
	}
	if colored < 20 {
		t.Fatalf("color emoji pixels = %d, want at least 20", colored)
	}
}

func TestD2DTextRendersEmojiSequence(t *testing.T) {
	surface := newD2DTestSurface(t, 160, 80)
	surface.canvas.DrawText(
		"视频 🎬 👨‍👩‍👧‍👦",
		8,
		58,
		view.Paint{Color: view.RGB(255, 255, 255), TextSize: 32},
	)
	surface.finish()

	colored := 0
	for y := 8; y < 76; y++ {
		for x := 8; x < 156; x++ {
			rgb := d2dTestRGB(surface, x, y)
			red := rgb >> 16 & 0xff
			green := rgb >> 8 & 0xff
			blue := rgb & 0xff
			if red > 80 && green > 50 && blue < 140 &&
				(red-blue > 25 || green-blue > 15) {
				colored++
			}
		}
	}
	if colored < 20 {
		t.Fatalf("emoji sequence color pixels = %d, want at least 20", colored)
	}
}

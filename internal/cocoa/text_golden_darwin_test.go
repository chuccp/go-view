//go:build darwin

package cocoa

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/chuccp/go-view/view"
)

// TestMacOSTextLayoutGolden pins the CoreGraphics/CoreText font raster output
// for the same text sample used by the headless and Windows goldens. The
// canvas-level sample keeps the golden stable across View layout refactors
// while still exercising platform font selection, shaping and pixel coverage.
func TestMacOSTextLayoutGolden(t *testing.T) {
	c := newBitmapCanvas(240, 128, 1)
	if c == nil {
		t.Fatal("newBitmapCanvas returned nil")
	}
	defer c.dispose()
	c.DrawRect(view.Rect{Right: 240, Bottom: 128}, view.Paint{Color: view.RGB(250, 250, 250)})
	c.DrawText("Hamburgefonstiv 0123456789", 14, 34, view.Paint{
		Color: view.RGB(20, 24, 32), TextSize: 18, Bold: true,
	})
	c.DrawText("The quick brown fox jumps over the lazy dog.", 14, 68, view.Paint{
		Color: view.RGB(70, 78, 92), TextSize: 13,
	})
	c.DrawText("Second line stays aligned.", 14, 88, view.Paint{
		Color: view.RGB(70, 78, 92), TextSize: 13,
	})
	got := image.NewRGBA(image.Rect(0, 0, 240, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 240; x++ {
			col := c.pixel(x, y)
			off := got.PixOffset(x, y)
			got.Pix[off], got.Pix[off+1], got.Pix[off+2], got.Pix[off+3] = col.R, col.G, col.B, col.A
		}
	}

	goldenPath := filepath.Join("testdata", "golden", "macos_text_layout.png")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		file, err := os.Create(goldenPath)
		if err != nil {
			t.Fatal(err)
		}
		encodeErr := png.Encode(file, got)
		closeErr := file.Close()
		if encodeErr != nil {
			t.Fatal(encodeErr)
		}
		if closeErr != nil {
			t.Fatal(closeErr)
		}
		return
	}
	file, err := os.Open(goldenPath)
	if err != nil {
		t.Fatalf("open macOS text golden: %v (run UPDATE_GOLDEN=1 on macOS to regenerate)", err)
	}
	defer file.Close()
	decoded, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	want := decoded.(*image.RGBA)
	if got.Bounds() != want.Bounds() {
		t.Fatalf("golden bounds = %v, got %v", want.Bounds(), got.Bounds())
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		diffs, maxDelta := 0, 0
		for i := range got.Pix {
			delta := int(got.Pix[i]) - int(want.Pix[i])
			if delta < 0 {
				delta = -delta
			}
			if delta != 0 {
				diffs++
				if delta > maxDelta {
					maxDelta = delta
				}
			}
		}
		allowed := len(got.Pix) / 20
		if diffs > allowed || maxDelta > 120 {
			t.Fatalf("macOS text golden differs in %d channel values (max delta %d; allowed %d)", diffs, maxDelta, allowed)
		}
	}
}

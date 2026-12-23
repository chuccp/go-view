//go:build windows

package win32

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/chuccp/go-view/view"
)

func gdiSnapshot(gdi *gdiCanvas) *image.RGBA {
	procGdiFlush.Call()
	w, h := int(gdi.widthPx), int(gdi.heightPx)
	result := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			raw := pixel(gdi, x, y)
			offset := result.PixOffset(x, y)
			result.Pix[offset] = uint8(raw >> 16)
			result.Pix[offset+1] = uint8(raw >> 8)
			result.Pix[offset+2] = uint8(raw)
			result.Pix[offset+3] = 0xff
		}
	}
	return result
}

func TestWindowsTextLayoutGolden(t *testing.T) {
	ctx := canvasContext{density: 1}
	host := view.NewViewHost(ctx, 240, 128, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetPadding(14, 12, 14, 12)
	root.SetGap(6)
	root.SetBackgroundColor(view.RGB(250, 250, 250))

	title := view.NewTextView(ctx, "Hamburgefonstiv 0123456789")
	title.SetTextSize(18)
	title.SetBold(true)
	title.SetTextColor(view.RGB(20, 24, 32))
	root.AddView(title)

	body := view.NewTextView(ctx, "The quick brown fox jumps over the lazy dog.\nSecond line stays aligned.")
	body.SetTextSize(13)
	body.SetTextColor(view.RGB(70, 78, 92))
	body.SetLetterSpacing(0.4)
	body.SetLineHeight(19)
	root.AddView(body)

	host.SetContentView(root)
	gdi, err := newGDICanvas(240, 128, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer gdi.dispose()
	host.Paint(gdi)
	got := gdiSnapshot(gdi)

	goldenPath := filepath.Join("testdata", "golden", "windows_text_layout.png")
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
		t.Fatalf("open Windows text golden: %v (run UPDATE_GOLDEN=1 on Windows to regenerate)", err)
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
		t.Fatalf("Windows text golden differs in %d channel values (max delta %d)", diffs, maxDelta)
	}
}

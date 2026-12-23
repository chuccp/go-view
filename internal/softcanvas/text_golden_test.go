package softcanvas

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/chuccp/go-view/view"
)

type goldenContext struct {
	context.Context
}

func (goldenContext) Theme() *view.Theme         { return view.LightTheme() }
func (goldenContext) Density() float32           { return 1 }
func (goldenContext) Resources() *view.Resources { return nil }
func (goldenContext) IsUIThread() bool           { return true }

func TestHeadlessTextLayoutGolden(t *testing.T) {
	ctx := goldenContext{Context: context.Background()}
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
	canvas := New(240, 128)
	host.Paint(canvas)
	got := canvas.Snapshot()

	goldenPath := filepath.Join("testdata", "golden", "headless_text_layout.png")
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
		t.Fatalf("open text golden: %v (run with UPDATE_GOLDEN=1 on the headless backend to regenerate)", err)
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
		diffs := 0
		maxDelta := 0
		for index := range got.Pix {
			delta := int(got.Pix[index]) - int(want.Pix[index])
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
		t.Fatalf("headless text golden differs in %d channel values (max delta %d)", diffs, maxDelta)
	}
}

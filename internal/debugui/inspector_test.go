package debugui

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestDebugPanelColorsAreOpaque(t *testing.T) {
	for _, theme := range []*view.Theme{view.LightTheme(), view.DarkTheme()} {
		if fill := opaqueColor(theme.Background); fill.A != 255 {
			t.Fatalf("panel fill alpha = %d, want 255", fill.A)
		}
		if fill := opaqueColor(theme.Surface); fill.A != 255 {
			t.Fatalf("panel surface alpha = %d, want 255", fill.A)
		}
	}
}

type textPositionCanvas struct {
	text  string
	x     float32
	align view.Align
}

func (c *textPositionCanvas) Save()                                              {}
func (c *textPositionCanvas) Restore()                                           {}
func (c *textPositionCanvas) Translate(_, _ float32)                             {}
func (c *textPositionCanvas) Transform(_ view.Matrix)                            {}
func (c *textPositionCanvas) Alpha(_ float32)                                    {}
func (c *textPositionCanvas) ClipRect(_ view.Rect)                               {}
func (c *textPositionCanvas) ClipRoundRect(_ view.Rect, _ float32)               {}
func (c *textPositionCanvas) DrawRect(_ view.Rect, _ view.Paint)                 {}
func (c *textPositionCanvas) DrawRoundRect(_ view.Rect, _ float32, _ view.Paint) {}
func (c *textPositionCanvas) DrawImage(_ *view.Image, _ view.Rect, _ view.Paint) {}

func (c *textPositionCanvas) DrawText(text string, x, _ float32, paint view.Paint) {
	c.text, c.x, c.align = text, x, paint.Align
}

func (c *textPositionCanvas) MeasureText(_ string, _ view.Paint) view.Size {
	return view.Size{Width: 40, Height: 12}
}

func TestGlassButtonTextIsHorizontallyCentered(t *testing.T) {
	button := &glassButton{label: "Debug"}
	base := view.NewCustomView(nil, button)
	canvas := &textPositionCanvas{}
	button.DrawContent(base, canvas, view.Rect{Right: glassButtonWidth, Bottom: glassButtonHeight})
	wantX := glassButtonWidth / 2
	if canvas.text != "Debug" || canvas.x != wantX || canvas.align != view.Center {
		t.Fatalf(
			"DrawText = %q anchor=%v align=%v, want Debug anchor=%v align=center",
			canvas.text, canvas.x, canvas.align, wantX,
		)
	}
}

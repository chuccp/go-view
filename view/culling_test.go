package view

import "testing"

type clipBoundsCanvas struct {
	fakeCanvas
	clip Rect
}

func (c *clipBoundsCanvas) ClipBounds() Rect { return c.clip }

type countingContent struct {
	draws int
	color Color
}

func (c *countingContent) MeasureContent(*View, Canvas, float32, MeasureSpec) Size {
	return Size{Width: 100, Height: 40}
}

func (c *countingContent) DrawContent(v *View, canvas Canvas, bounds Rect) {
	c.draws++
	color := c.color
	if color.A == 0 {
		color = RGB(20, 40, 60)
	}
	canvas.DrawRect(bounds, Paint{Color: color})
}

func TestDrawTreeSkipsViewOutsideCanvasClip(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 100, nil)
	column := NewLinearLayout(ctx, Vertical)
	column.SetGap(20)
	firstContent := &countingContent{color: RGB(220, 10, 10)}
	secondContent := &countingContent{color: RGB(10, 220, 10)}
	first := NewCustomView(ctx, firstContent)
	second := NewCustomView(ctx, secondContent)
	column.AddView(first, LayoutParams{
		Width: 100, Height: 40,
	})
	column.AddView(second, LayoutParams{
		Width: 100, Height: 40,
	})
	host.SetContentView(column)
	host.Paint(&fakeCanvas{})

	firstContent.draws = 0
	secondContent.draws = 0
	clipped := &clipBoundsCanvas{
		clip: Rect{Right: 100, Bottom: 50},
	}
	second.Invalidate()
	host.Paint(clipped)

	if !canvasHasPaintColor(&clipped.fakeCanvas, RGB(220, 10, 10)) {
		t.Fatal("visible retained command was not replayed")
	}
	if canvasHasPaintColor(&clipped.fakeCanvas, RGB(10, 220, 10)) {
		t.Fatal("off-screen retained command was replayed")
	}
}

func TestDrawTreeIncludesDeclaredVisualOverflow(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 100, nil)
	column := NewLinearLayout(ctx, Vertical)
	column.SetGap(20)
	firstContent := &countingContent{color: RGB(220, 10, 10)}
	secondContent := &countingContent{color: RGB(10, 220, 10)}
	first := NewCustomView(ctx, firstContent)
	column.AddView(first, LayoutParams{Width: 100, Height: 40})
	second := NewCustomView(ctx, secondContent)
	second.SetVisualOverflow(Insets{Top: 20})
	column.AddView(second, LayoutParams{Width: 100, Height: 40})
	host.SetContentView(column)
	host.Paint(&fakeCanvas{})

	firstContent.draws = 0
	secondContent.draws = 0
	clipped := &clipBoundsCanvas{
		clip: Rect{Right: 100, Bottom: 50},
	}
	second.Invalidate()
	host.Paint(clipped)

	if !canvasHasPaintColor(&clipped.fakeCanvas, RGB(220, 10, 10)) {
		t.Fatal("visible retained command was not replayed")
	}
	if !canvasHasPaintColor(&clipped.fakeCanvas, RGB(10, 220, 10)) {
		t.Fatal("overflowing retained command was not replayed")
	}
}

func canvasHasPaintColor(canvas *fakeCanvas, color Color) bool {
	for _, call := range canvas.calls {
		if call.paint.Color == color {
			return true
		}
	}
	return false
}

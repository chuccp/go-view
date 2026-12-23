package view

import "testing"

type discardCanvas struct{}

func (discardCanvas) Save()                                    {}
func (discardCanvas) Restore()                                 {}
func (discardCanvas) Translate(float32, float32)               {}
func (discardCanvas) Transform(Matrix)                         {}
func (discardCanvas) Alpha(float32)                            {}
func (discardCanvas) ClipRect(Rect)                            {}
func (discardCanvas) ClipRoundRect(Rect, float32)              {}
func (discardCanvas) DrawRect(Rect, Paint)                     {}
func (discardCanvas) DrawRoundRect(Rect, float32, Paint)       {}
func (discardCanvas) DrawText(string, float32, float32, Paint) {}
func (discardCanvas) DrawImage(*Image, Rect, Paint)            {}
func (discardCanvas) MeasureText(s string, p Paint) Size {
	return Size{Width: float32(len(s)) * p.TextSize * 0.6, Height: p.TextSize * 1.4}
}

func BenchmarkSceneReplay(b *testing.B) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 800, 600, nil)
	column := NewLinearLayout(ctx, Vertical)
	for i := 0; i < 40; i++ {
		row := NewLinearLayout(ctx, Horizontal)
		row.AddView(NewTextView(ctx, "Static label"))
		row.AddView(NewButton(ctx, "Action"))
		column.AddView(row)
	}
	host.SetContentView(column)
	host.Paint(discardCanvas{})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		host.Paint(discardCanvas{})
	}
}

func BenchmarkDirtyRectUnion(b *testing.B) {
	left := Rect{Left: 10, Top: 20, Right: 80, Bottom: 90}
	right := Rect{Left: 60, Top: 10, Right: 120, Bottom: 70}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = unionRect(left, right)
	}
}

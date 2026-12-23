package view

import (
	"math"
	"testing"
)

type captureCanvas struct {
	img  *Image
	rect Rect
}

func (c *captureCanvas) Save()                                         {}
func (c *captureCanvas) Restore()                                      {}
func (c *captureCanvas) Translate(dx, dy float32)                      {}
func (c *captureCanvas) Transform(Matrix)                              {}
func (c *captureCanvas) Alpha(float32)                                 {}
func (c *captureCanvas) ClipRect(r Rect)                               {}
func (c *captureCanvas) ClipRoundRect(r Rect, radius float32)          {}
func (c *captureCanvas) DrawRect(r Rect, p Paint)                      {}
func (c *captureCanvas) DrawRoundRect(r Rect, radius float32, p Paint) {}
func (c *captureCanvas) DrawText(s string, x, y float32, p Paint)      {}
func (c *captureCanvas) MeasureText(s string, p Paint) Size            { return Size{} }
func (c *captureCanvas) DrawImage(img *Image, r Rect, p Paint) {
	c.img = img
	c.rect = r
}

func TestFillPathSoftware(t *testing.T) {
	path := NewPath().AddCircle(20, 20, 10)
	canvas := &captureCanvas{}
	FillPath(canvas, path, Paint{Color: Hex("#ff0000")})
	if canvas.img == nil {
		t.Fatal("fill produced no image")
	}
	if !near(canvas.rect.Left, 10) || !near(canvas.rect.Right, 30) {
		t.Fatalf("bounds = %+v", canvas.rect)
	}
	center := canvas.img.At(canvas.img.Width/2, canvas.img.Height/2)
	if center.R < 250 || center.G > 5 || center.A < 250 {
		t.Fatalf("center pixel = %+v", center)
	}
	corner := canvas.img.At(0, 0)
	if corner.A != 0 {
		t.Fatalf("corner alpha = %d", corner.A)
	}
}

func TestStrokePathSoftware(t *testing.T) {
	path := NewPath().MoveTo(10, 20).LineTo(30, 20)
	canvas := &captureCanvas{}
	StrokePath(canvas, path, Paint{Color: Hex("#00ff00"), StrokeWidth: 4, LineCap: LineCapRound})
	if canvas.img == nil {
		t.Fatal("stroke produced no image")
	}
	if canvas.rect.Top >= 18 || canvas.rect.Bottom <= 22 {
		t.Fatalf("stroke bounds = %+v", canvas.rect)
	}
	center := canvas.img.At(canvas.img.Width/2, canvas.img.Height/2)
	if center.G < 250 || center.A < 250 {
		t.Fatalf("center pixel = %+v", center)
	}
}

func TestLinearGradientSoftware(t *testing.T) {
	canvas := &captureCanvas{}
	gradient := &LinearGradient{
		From: Point{X: 0, Y: 0},
		To:   Point{X: 10, Y: 0},
		Stops: []GradientStop{
			{Offset: 0, Color: Hex("#000000")},
			{Offset: 1, Color: Hex("#ffffff")},
		},
	}
	DrawLinearGradient(canvas, Rect{Right: 10, Bottom: 10}, gradient)
	if canvas.img == nil {
		t.Fatal("gradient produced no image")
	}
	left := canvas.img.At(0, 5)
	right := canvas.img.At(canvas.img.Width-1, 5)
	if left.R > 20 || right.R < 235 {
		t.Fatalf("gradient endpoints = %+v / %+v", left, right)
	}
}

func TestPathBoundsTransformAndArc(t *testing.T) {
	path := NewPath().AddArc(0, 0, 10, 10, 0, math.Pi/2)
	if _, ok := path.Bounds(); !ok {
		t.Fatal("arc has no bounds")
	}
	transformed := path.Transform(Matrix{A: 2, D: 2, E: 5, F: 7})
	bounds, ok := transformed.Bounds()
	if !ok || bounds.Left < 4 || bounds.Top < 6 || bounds.Right > 26 {
		t.Fatalf("transformed bounds = %+v ok=%v", bounds, ok)
	}
}

func TestPathRevisionTracksBuilderChanges(t *testing.T) {
	path := NewPath()
	initial := path.Revision()
	path.MoveTo(0, 0)
	if path.Revision() == initial {
		t.Fatal("MoveTo did not advance path revision")
	}
	clone := path.Clone()
	if clone == path || clone.Revision() == 0 {
		t.Fatal("Clone did not create an independently versioned path")
	}
}

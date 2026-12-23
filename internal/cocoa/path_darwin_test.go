//go:build darwin

package cocoa

import (
	"image"
	"testing"

	"github.com/chuccp/go-view/view"
)

func snapshotPixel(img *image.RGBA, x, y int) view.Color {
	if img == nil || x < 0 || y < 0 || x >= img.Rect.Dx() || y >= img.Rect.Dy() {
		return view.Transparent
	}
	offset := img.PixOffset(x, y)
	return view.Color{R: img.Pix[offset], G: img.Pix[offset+1], B: img.Pix[offset+2], A: img.Pix[offset+3]}
}

func TestCoreGraphicsPathFillAndStroke(t *testing.T) {
	frame, err := NewOffscreenFrame(80, 60)
	if err != nil {
		t.Fatal(err)
	}
	defer frame.Close()
	pathCanvas, ok := frame.Canvas.(view.PathCanvas)
	if !ok {
		t.Fatal("CoreGraphics canvas does not implement PathCanvas")
	}
	pathCanvas.FillPath(
		view.NewPath().AddRect(view.Rect{Left: 5, Top: 5, Right: 35, Bottom: 25}),
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	pathCanvas.StrokePath(
		view.NewPath().MoveTo(10, 40).LineTo(50, 40),
		view.Paint{Color: view.RGB(0, 255, 0), StrokeWidth: 4, LineCap: view.LineCapRound},
	)
	snapshot := frame.Snapshot()
	fill := snapshotPixel(snapshot, 20, 15)
	if fill.R < 250 || fill.G > 5 || fill.B > 5 || fill.A < 250 {
		t.Fatalf("fill pixel = %+v", fill)
	}
	stroke := snapshotPixel(snapshot, 30, 40)
	if stroke.G < 250 || stroke.R > 5 || stroke.B > 5 || stroke.A < 250 {
		t.Fatalf("stroke pixel = %+v", stroke)
	}
	if outside := snapshotPixel(snapshot, 70, 50); outside.A != 0 {
		t.Fatalf("outside pixel = %+v", outside)
	}
}

func TestCoreGraphicsPathGradient(t *testing.T) {
	frame, err := NewOffscreenFrame(80, 60)
	if err != nil {
		t.Fatal(err)
	}
	defer frame.Close()
	gradient := &view.LinearGradient{
		From: view.Point{X: 0, Y: 0},
		To:   view.Point{X: 60, Y: 0},
		Stops: []view.GradientStop{
			{Offset: 0, Color: view.RGB(255, 0, 0)},
			{Offset: 1, Color: view.RGB(0, 0, 255)},
		},
	}
	pathCanvas := frame.Canvas.(view.PathCanvas)
	pathCanvas.FillPath(
		view.NewPath().AddRect(view.Rect{Left: 5, Top: 5, Right: 65, Bottom: 25}),
		view.Paint{Gradient: gradient},
	)
	pathCanvas.StrokePath(
		view.NewPath().MoveTo(5, 35).LineTo(65, 35),
		view.Paint{Gradient: gradient, StrokeWidth: 4},
	)
	gradientCanvas := frame.Canvas.(view.GradientCanvas)
	gradientCanvas.DrawLinearGradient(
		view.Rect{Left: 5, Top: 42, Right: 65, Bottom: 55},
		gradient,
		1,
	)
	snapshot := frame.Snapshot()
	left := snapshotPixel(snapshot, 8, 15)
	right := snapshotPixel(snapshot, 62, 15)
	if left.R < 200 || left.B > 60 {
		t.Fatalf("path gradient start = %+v", left)
	}
	if right.B < 200 || right.R > 60 {
		t.Fatalf("path gradient end = %+v", right)
	}
	if strokeLeft := snapshotPixel(snapshot, 8, 35); strokeLeft.R < 200 || strokeLeft.B > 60 {
		t.Fatalf("gradient stroke start = %+v", strokeLeft)
	}
	if strokeRight := snapshotPixel(snapshot, 62, 35); strokeRight.B < 200 || strokeRight.R > 60 {
		t.Fatalf("gradient stroke end = %+v", strokeRight)
	}
	if gradientLeft := snapshotPixel(snapshot, 8, 48); gradientLeft.R < 200 || gradientLeft.B > 60 {
		t.Fatalf("linear gradient start = %+v", gradientLeft)
	}
}

//go:build darwin

package cocoa

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestMetalPathAndGradientSignatures(t *testing.T) {
	path := view.NewPath().MoveTo(1, 2).LineTo(3, 4).QuadTo(5, 6, 7, 8)
	if metalPathSignature(path) != metalPathSignature(path.Clone()) {
		t.Fatal("equal paths produced different signatures")
	}
	other := view.NewPath().MoveTo(1, 2).LineTo(3, 5)
	if metalPathSignature(path) == metalPathSignature(other) {
		t.Fatal("different paths produced the same signature")
	}

	gradient := &view.LinearGradient{
		From: view.Point{X: 0, Y: 0},
		To:   view.Point{X: 20, Y: 0},
		Stops: []view.GradientStop{
			{Offset: 0, Color: view.RGB(255, 0, 0)},
			{Offset: 1, Color: view.RGB(0, 0, 255)},
		},
	}
	copyOfGradient := *gradient
	copyOfGradient.Stops = append([]view.GradientStop(nil), gradient.Stops...)
	if metalGradientSignature(gradient) != metalGradientSignature(&copyOfGradient) {
		t.Fatal("equal gradients produced different signatures")
	}
	copyOfGradient.Stops[1].Color = view.RGB(0, 255, 0)
	if metalGradientSignature(gradient) == metalGradientSignature(&copyOfGradient) {
		t.Fatal("different gradients produced the same signature")
	}
}

func TestMetalPathRasterUnpremultiplies(t *testing.T) {
	raster := newMetalPathRaster(view.Rect{Right: 20, Bottom: 20}, 1)
	if raster == nil {
		t.Fatal("raster allocation failed")
	}
	defer raster.dispose()
	drawCanvas := canvas{context: raster.context}
	drawCanvas.FillPath(
		view.NewPath().AddRect(view.Rect{Left: 2, Top: 2, Right: 18, Bottom: 18}),
		view.Paint{Color: view.RGBA(255, 0, 0, 0.5)},
	)
	image := raster.image()
	if image == nil {
		t.Fatal("raster image is nil")
	}
	pixel := image.At(10, 10)
	if pixel.R < 250 || pixel.G > 5 || pixel.B > 5 || pixel.A < 120 || pixel.A > 135 {
		t.Fatalf("unpremultiplied pixel = %+v", pixel)
	}
	if outside := image.At(0, 0); outside.A != 0 {
		t.Fatalf("outside pixel = %+v", outside)
	}
}

func TestMetalPathCacheReusesEqualGeometry(t *testing.T) {
	renderer := &metalRenderer{scale: 1}
	paint := view.Paint{Color: view.RGB(255, 0, 0)}
	path := view.NewPath().AddRect(view.Rect{Left: 2, Top: 2, Right: 18, Bottom: 18})
	image, rect, ok := renderer.cachedPathImage(path, paint, false)
	if !ok || image == nil {
		t.Fatal("cachedPathImage failed")
	}
	if rect.Width() < 16 || rect.Height() < 16 {
		t.Fatalf("draw rect = %+v", rect)
	}
	again, _, ok := renderer.cachedPathImage(path.Clone(), paint, false)
	if !ok || again != image {
		t.Fatal("equal path did not hit the cache")
	}
	if len(renderer.drawCache) != 1 || renderer.drawCacheBytes == 0 {
		t.Fatalf("cache size=%d bytes=%d", len(renderer.drawCache), renderer.drawCacheBytes)
	}
	otherPaint := view.Paint{Color: view.RGB(0, 255, 0)}
	other, _, ok := renderer.cachedPathImage(path, otherPaint, false)
	if !ok || other == image {
		t.Fatal("different paint reused the cached image")
	}
	if len(renderer.drawCache) != 2 {
		t.Fatalf("cache entries = %d", len(renderer.drawCache))
	}
}

func TestMetalPathCacheGradient(t *testing.T) {
	renderer := &metalRenderer{scale: 1}
	gradient := &view.LinearGradient{
		From: view.Point{X: 0, Y: 0},
		To:   view.Point{X: 20, Y: 0},
		Stops: []view.GradientStop{
			{Offset: 0, Color: view.RGB(255, 0, 0)},
			{Offset: 1, Color: view.RGB(0, 0, 255)},
		},
	}
	image, rect, ok := renderer.cachedPathImage(
		view.NewPath().AddRect(view.Rect{Right: 20, Bottom: 10}),
		view.Paint{Gradient: gradient},
		false,
	)
	if !ok || image == nil {
		t.Fatal("gradient path cache failed")
	}
	left := image.At(2, 5)
	right := image.At(image.Width-3, 5)
	if left.R < 200 || left.B > 60 {
		t.Fatalf("gradient start = %+v", left)
	}
	if right.B < 200 || right.R > 60 {
		t.Fatalf("gradient end = %+v", right)
	}
	if rect.Width() < 20 {
		t.Fatalf("gradient rect = %+v", rect)
	}

	linear, ok := renderer.cachedLinearGradient(view.Rect{Right: 20, Bottom: 10}, gradient, 1)
	if !ok || linear == nil {
		t.Fatal("linear gradient cache failed")
	}
	if left := linear.At(2, 5); left.R < 200 || left.B > 60 {
		t.Fatalf("linear gradient start = %+v", left)
	}

	copyGradient := *gradient
	copyGradient.Stops = append([]view.GradientStop(nil), gradient.Stops...)
	again, _, ok := renderer.cachedPathImage(
		view.NewPath().AddRect(view.Rect{Right: 20, Bottom: 10}),
		view.Paint{Gradient: &copyGradient},
		false,
	)
	if !ok || again != image {
		t.Fatal("equal gradient values did not hit the path cache")
	}
}

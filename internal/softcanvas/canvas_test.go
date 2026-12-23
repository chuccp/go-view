package softcanvas

import (
	"bytes"
	"image"
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestSoftwareCanvasHighDPI(t *testing.T) {
	canvas := NewWithOptions(40, 30, 2, nil)
	if bounds := canvas.image.Bounds(); bounds != image.Rect(0, 0, 80, 60) {
		t.Fatalf("image bounds = %v", bounds)
	}
	red := view.RGB(255, 0, 0)
	blue := view.RGB(0, 0, 255)
	canvas.DrawRect(view.Rect{Right: 40, Bottom: 30}, view.Paint{Color: red})
	if got := canvas.image.RGBAAt(79, 59); got.R != 255 || got.A != 255 {
		t.Fatalf("bottom-right pixel = %+v", got)
	}
	canvas.Save()
	canvas.ClipRect(view.Rect{Right: 10, Bottom: 10})
	canvas.DrawRect(view.Rect{Right: 40, Bottom: 30}, view.Paint{Color: blue})
	canvas.Restore()
	if got := canvas.image.RGBAAt(19, 19); got.B != 255 {
		t.Fatalf("clipped pixel = %+v", got)
	}
	if got := canvas.image.RGBAAt(20, 20); got.R != 255 || got.B != 0 {
		t.Fatalf("outside clip pixel = %+v", got)
	}
	canvas.DrawText("A", 2, 20, view.Paint{Color: view.RGB(0, 0, 0), TextSize: 12})
	if size := canvas.MeasureText("A", view.Paint{TextSize: 12}); size.Width <= 0 || size.Height <= 0 || size.Height > 20 {
		t.Fatalf("high-DPI MeasureText = %v", size)
	}
}

func TestRoundedStrokeDrawsBothSidesAndBottom(t *testing.T) {
	canvas := New(60, 30)
	canvas.DrawRoundRect(
		view.Rect{Right: 60, Bottom: 30},
		15,
		view.Paint{Color: view.RGB(255, 0, 0), StrokeWidth: 1},
	)
	for _, point := range []image.Point{
		{X: 0, Y: 15},
		{X: 59, Y: 15},
		{X: 30, Y: 29},
	} {
		got := canvas.image.RGBAAt(point.X, point.Y)
		if got.R != 255 || got.G != 0 || got.B != 0 || got.A != 255 {
			t.Fatalf("stroke pixel %v = %+v", point, got)
		}
	}
}

func TestCanvasAppliesTranslationScaleAndAlpha(t *testing.T) {
	canvas := New(40, 30)
	canvas.Save()
	canvas.Translate(10, 5)
	canvas.Transform(view.ScaleMatrix(0.5, 0.5))
	canvas.Alpha(0.5)
	canvas.DrawRect(view.Rect{Right: 20, Bottom: 20}, view.Paint{Color: view.RGB(255, 0, 0)})
	canvas.Restore()
	inside := canvas.image.RGBAAt(12, 7)
	if inside.R <= 100 || inside.A <= 100 {
		t.Fatalf("transformed alpha pixel = %+v", inside)
	}
	if got := canvas.image.RGBAAt(25, 20); got.A != 0 {
		t.Fatalf("outside transformed bounds = %+v", got)
	}
}

func TestDrawTextHonorsHorizontalAlignment(t *testing.T) {
	paint := view.Paint{Color: view.RGB(0, 0, 0), TextSize: 12, Bold: true}
	anchor := float32(50)
	draw := func(align view.Align) view.Rect {
		paint.Align = align
		canvas := New(100, 30)
		canvas.DrawText("Debug", anchor, 18, paint)
		bounds := canvas.image.Bounds()
		left, top, right, bottom := bounds.Max.X, bounds.Max.Y, -1, -1
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				if canvas.image.RGBAAt(x, y).A == 0 {
					continue
				}
				left, top = min(left, x), min(top, y)
				right, bottom = max(right, x), max(bottom, y)
			}
		}
		return view.Rect{
			Left: float32(left), Top: float32(top),
			Right: float32(right + 1), Bottom: float32(bottom + 1),
		}
	}

	start := draw(view.Start)
	center := draw(view.Center)
	end := draw(view.End)
	if absFloat(start.Left-anchor) > 1.5 {
		t.Fatalf("start-aligned left = %v, want anchor %v", start.Left, anchor)
	}
	centerX := center.Left + center.Width()/2
	if absFloat(centerX-anchor) > 1.5 {
		t.Fatalf("center-aligned center = %v, want anchor %v", centerX, anchor)
	}
	if absFloat(end.Right-anchor) > 1.5 {
		t.Fatalf("end-aligned right = %v, want anchor %v", end.Right, anchor)
	}
}

func TestLetterSpacingChangesMeasurementAndDrawing(t *testing.T) {
	canvas := New(120, 30)
	plain := view.Paint{Color: view.RGB(0, 0, 0), TextSize: 12, Bold: true}
	spaced := plain
	spaced.LetterSpacing = 4
	plainWidth := canvas.MeasureText("ABC", plain).Width
	spacedWidth := canvas.MeasureText("ABC", spaced).Width
	if spacedWidth != plainWidth+8 {
		t.Fatalf("letter-spaced width = %v, want %v", spacedWidth, plainWidth+8)
	}
	canvas.DrawText("ABC", 10, 20, spaced)
	right := -1
	for x := 0; x < 120; x++ {
		for y := 0; y < 30; y++ {
			if canvas.image.RGBAAt(x, y).A != 0 {
				right = max(right, x)
			}
		}
	}
	if float32(right+1) < 10+spacedWidth-2 {
		t.Fatalf("draw right edge = %d, want near %v", right+1, 10+spacedWidth)
	}
}

func TestRetainedFontFamilyOrderSelectsPrimaryFace(t *testing.T) {
	canvas := New(160, 30)
	mono := view.Paint{
		TextSize:     12,
		FontFamilies: view.NewFontFamilySet("monospace", "sans-serif"),
	}
	sans := view.Paint{
		TextSize:     12,
		FontFamilies: view.NewFontFamilySet("sans-serif", "monospace"),
	}
	monoWidth := canvas.MeasureText("WWWW", mono).Width
	sansWidth := canvas.MeasureText("WWWW", sans).Width
	if monoWidth == sansWidth {
		t.Fatalf("font family order did not select a different primary face: %v", monoWidth)
	}
}

func TestHeadlessTextMetricsExposeAscentAndDescent(t *testing.T) {
	canvas := NewWithOptions(200, 80, 2, nil)
	paint := view.Paint{TextSize: 14}
	size := canvas.MeasureText("Hg fallback", paint)
	metrics := canvas.MeasureTextMetrics("Hg fallback", paint)
	if metrics.Width != size.Width || metrics.Height != size.Height {
		t.Fatalf("metrics size = %+v, MeasureText = %+v", metrics, size)
	}
	if metrics.Ascent <= 0 || metrics.Descent <= 0 ||
		metrics.Ascent+metrics.Descent != metrics.Height {
		t.Fatalf("headless ascent=%v descent=%v height=%v",
			metrics.Ascent, metrics.Descent, metrics.Height)
	}

	paint.LetterSpacing = 2
	plainABC := paint
	plainABC.LetterSpacing = 0
	plainWidth := canvas.MeasureText("ABC", plainABC).Width
	spaced := canvas.MeasureTextMetrics("ABC", paint)
	if spaced.Ascent <= 0 || spaced.Descent <= 0 ||
		spaced.Height <= 0 || spaced.Width <= plainWidth {
		t.Fatalf("letter-spaced metrics = %+v", spaced)
	}
}

func TestHeadlessTextDiagnosticsReportResolvedFallbackFamilies(t *testing.T) {
	canvas := NewWithOptions(200, 80, 2, nil)
	defaultRuns := canvas.InspectTextFontRuns("AB", view.Paint{TextSize: 14})
	if len(defaultRuns) != 1 || defaultRuns[0].Text != "AB" ||
		!defaultRuns[0].Resolved || defaultRuns[0].Family != "Go" {
		t.Fatalf("default font diagnostics = %+v", defaultRuns)
	}

	paint := view.Paint{
		TextSize:     14,
		FontFamilies: view.NewFontFamilySet("Definitely Missing Font", "monospace"),
	}
	fallbackRuns := canvas.InspectTextFontRuns("AB", paint)
	if len(fallbackRuns) != 1 || fallbackRuns[0].Text != "AB" ||
		!fallbackRuns[0].Resolved || fallbackRuns[0].Family != "Go Mono" {
		t.Fatalf("resolved fallback diagnostics = %+v", fallbackRuns)
	}
}

func TestAxisClipOnlyConstrainsSelectedAxis(t *testing.T) {
	canvas := New(40, 30)
	canvas.ClipRectAxis(view.Rect{Left: 10, Top: 8, Right: 20, Bottom: 20}, true)
	canvas.DrawRect(
		view.Rect{Right: 40, Bottom: 30},
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	if canvas.Snapshot().RGBAAt(15, 2).R != 255 {
		t.Fatal("horizontal-axis clip unexpectedly clipped the vertical axis")
	}
	if canvas.Snapshot().RGBAAt(5, 15).A != 0 ||
		canvas.Snapshot().RGBAAt(25, 15).A != 0 {
		t.Fatal("horizontal-axis clip did not constrain x")
	}
}

func TestClipPathMasksSubsequentDrawing(t *testing.T) {
	canvas := New(40, 40)
	path := view.NewPath().
		MoveTo(0, 0).
		LineTo(40, 0).
		LineTo(0, 40).
		Close()
	canvas.ClipPath(path)
	canvas.DrawRect(
		view.Rect{Right: 40, Bottom: 40},
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	if canvas.Snapshot().RGBAAt(5, 5).A != 255 {
		t.Fatal("drawing inside path clip was removed")
	}
	if canvas.Snapshot().RGBAAt(35, 35).A != 0 {
		t.Fatal("drawing outside path clip leaked")
	}
}

func absFloat(value float32) float32 {
	if value < 0 {
		return -value
	}
	return value
}

func TestChineseTextUsesSystemFallback(t *testing.T) {
	if loadFallbackFont(nil, false) == nil {
		t.Skip("no system CJK fallback font installed")
	}
	face := fontFace(24, false, false, false, nil)
	fallback, ok := face.(*fallbackFace)
	if !ok {
		t.Fatalf("fontFace returned %T", face)
	}
	if fallback.faceFor('A') != fallback.primary {
		t.Fatal("ASCII should use the built-in font")
	}
	if fallback.faceFor('中') == fallback.primary {
		t.Fatal("CJK should use the system fallback font")
	}

	first := New(64, 48)
	first.DrawText("中", 2, 38, view.Paint{Color: view.RGB(0, 0, 0), TextSize: 32})
	second := New(64, 48)
	second.DrawText("文", 2, 38, view.Paint{Color: view.RGB(0, 0, 0), TextSize: 32})
	if bytes.Equal(first.Snapshot().Pix, second.Snapshot().Pix) {
		t.Fatal("different CJK runes rendered identical pixels")
	}
	if size := first.MeasureText("中文", view.Paint{TextSize: 24}); size.Width <= 0 || size.Height <= 0 {
		t.Fatalf("MeasureText(中文) = %v", size)
	}
}

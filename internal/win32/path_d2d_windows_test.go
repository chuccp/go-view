//go:build windows

package win32

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

type d2dRectI struct {
	left, top, right, bottom int32
}

type d2dTestSurface struct {
	canvas   *d2dCanvas
	gdi      *gdiCanvas
	target   uintptr
	width    int
	height   int
	finished bool
}

func newD2DTestSurface(t *testing.T, width, height int) *d2dTestSurface {
	t.Helper()
	runtime.LockOSThread()
	hr, _, _ := procCoInitializeEx.Call(0, 0)
	if int32(uint32(hr)) < 0 {
		runtime.UnlockOSThread()
		t.Fatalf("CoInitializeEx: 0x%08x", uint32(hr))
	}
	t.Cleanup(func() {
		procCoUninitialize.Call()
		runtime.UnlockOSThread()
	})
	if err := loadD2DRuntime(); err != nil {
		t.Skipf("Direct2D unavailable: %v", err)
	}
	gdi, err := newGDICanvas(float32(width), float32(height), 1)
	if err != nil {
		t.Fatal(err)
	}
	properties := d2dRenderTargetProperties{
		renderTargetType: 0, // software/default
		pixelFormat:      d2dPixelFormat{format: dxgiFormatBGRA, alphaMode: d2dAlphaModeIgnore},
		dpiX:             96,
		dpiY:             96,
	}
	var target uintptr
	result, err := comCall(d2dFactory, 16, uintptr(unsafe.Pointer(&properties)), uintptr(unsafe.Pointer(&target)))
	if err != nil || target == 0 {
		gdi.dispose()
		t.Fatalf("CreateDCRenderTarget: result=0x%x target=%#x err=%v", result, target, err)
	}
	rect := d2dRectI{right: int32(width), bottom: int32(height)}
	if _, err := comCall(target, 57, gdi.hdc, uintptr(unsafe.Pointer(&rect))); err != nil {
		releaseCOM(target)
		gdi.dispose()
		t.Fatalf("BindDC: %v", err)
	}
	registerD2DTargetFunctions(target)
	callCOM(target, 48) // BeginDraw
	canvas := &d2dCanvas{
		target:    target,
		measure:   gdi,
		widthDip:  float32(width),
		heightDip: float32(height),
		scale:     1,
		state: d2dState{
			clip:       view.Rect{Right: float32(width), Bottom: float32(height)},
			activeClip: view.Rect{Right: float32(width), Bottom: float32(height)},
		},
		brushes:      make(map[uint32]uintptr),
		bitmaps:      make(map[d2dImageKey]*d2dImageEntry),
		textFormats:  make(map[d2dFontKey]uintptr),
		fonts:        make(map[d2dFontKey]*d2dFont),
		strokeStyles: make(map[d2dStrokeKey]uintptr),
		paths:        make(map[d2dPathKey]*d2dPathEntry),
	}
	surface := &d2dTestSurface{canvas: canvas, gdi: gdi, target: target, width: width, height: height}
	t.Cleanup(surface.close)
	return surface
}

func (s *d2dTestSurface) finish() {
	if s == nil || s.target == 0 || s.finished {
		return
	}
	// The view tree restores each Save/ClipRect pair before EndDraw; mirror that
	// balance so Direct2D accepts the frame.
	for s.canvas.state.clipDepth > 0 {
		callCOM(s.target, 46) // PopAxisAlignedClip
		s.canvas.state.clipDepth--
	}
	callCOM(s.target, 49, 0, 0) // EndDraw
	procGdiFlush.Call()
	s.finished = true
}

func (s *d2dTestSurface) close() {
	if s == nil {
		return
	}
	s.finish()
	if s.canvas != nil {
		for _, brush := range s.canvas.brushes {
			releaseCOM(brush)
		}
		for _, style := range s.canvas.strokeStyles {
			releaseCOM(style)
		}
		s.canvas.brushes = nil
		s.canvas.strokeStyles = nil
	}
	if s.target != 0 {
		releaseCOM(s.target)
		s.target = 0
	}
	if s.gdi != nil {
		s.gdi.dispose()
		s.gdi = nil
	}
}

func d2dTestPixel(surface *d2dTestSurface, x, y int) uint32 {
	return pixel(surface.gdi, x, y)
}

// d2dTestRGB masks the alpha byte. The test surfaces use
// D2D1_ALPHA_MODE_IGNORE, so Direct2D does not define the destination alpha
// (some drivers leave 0, others write 0xFF).
func d2dTestRGB(surface *d2dTestSurface, x, y int) uint32 {
	return d2dTestPixel(surface, x, y) & 0x00ffffff
}

func TestD2DPathFillAndStroke(t *testing.T) {
	surface := newD2DTestSurface(t, 80, 60)
	surface.canvas.FillPath(
		view.NewPath().AddRect(view.Rect{Left: 5, Top: 5, Right: 35, Bottom: 25}),
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	surface.canvas.StrokePath(
		view.NewPath().MoveTo(10, 40).LineTo(50, 40),
		view.Paint{Color: view.RGB(0, 255, 0), StrokeWidth: 4, LineCap: view.LineCapRound},
	)
	surface.finish()
	if got := d2dTestRGB(surface, 20, 15); got != 0x00ff0000 {
		t.Fatalf("fill pixel = 0x%08x", got)
	}
	if got := d2dTestRGB(surface, 30, 40); got != 0x0000ff00 {
		t.Fatalf("stroke pixel = 0x%08x", got)
	}
	if got := d2dTestRGB(surface, 70, 50); got != 0 {
		t.Fatalf("outside pixel = 0x%08x", got)
	}
}

func TestD2DCanvasTransformAffectsGeometry(t *testing.T) {
	surface := newD2DTestSurface(t, 60, 40)
	surface.canvas.Save()
	surface.canvas.Translate(10, 5)
	surface.canvas.Transform(view.ScaleMatrix(0.5, 0.5))
	surface.canvas.DrawRect(view.Rect{Right: 20, Bottom: 20}, view.Paint{Color: view.RGB(255, 0, 0)})
	surface.canvas.Restore()
	surface.finish()
	if got := d2dTestRGB(surface, 15, 8); got != 0x00ff0000 {
		t.Fatalf("transformed pixel = 0x%08x", got)
	}
	if got := d2dTestRGB(surface, 25, 20); got != 0 {
		t.Fatalf("outside transformed pixel = 0x%08x", got)
	}
}

func TestD2DPathGeometryCacheTracksRevision(t *testing.T) {
	surface := newD2DTestSurface(t, 80, 60)
	path := view.NewPath().MoveTo(4, 4).LineTo(30, 4).LineTo(30, 30).Close()
	surface.canvas.FillPath(path, view.Paint{Color: view.Hex("#ff0000")})
	if len(surface.canvas.paths) != 1 {
		t.Fatalf("path cache entries = %d, want 1", len(surface.canvas.paths))
	}
	var first uintptr
	for _, entry := range surface.canvas.paths {
		first = entry.geometry
	}
	path.LineTo(4, 30)
	surface.canvas.FillPath(path, view.Paint{Color: view.Hex("#00ff00")})
	if len(surface.canvas.paths) != 1 {
		t.Fatalf("stale path cache was retained: %d entries", len(surface.canvas.paths))
	}
	for _, entry := range surface.canvas.paths {
		if entry.geometry == first {
			t.Fatal("path revision reused the old geometry")
		}
	}
}

func TestD2DImageCacheTracksRevision(t *testing.T) {
	surface := newD2DTestSurface(t, 40, 40)
	image := view.NewImage(2, 2)
	image.Set(0, 0, view.RGB(255, 0, 0))
	first := surface.canvas.bitmap(image)
	if first == 0 || surface.canvas.bitmap(image) != first {
		t.Fatal("unchanged image did not reuse its bitmap")
	}
	image.Set(0, 0, view.RGB(0, 255, 0))
	second := surface.canvas.bitmap(image)
	if second == 0 {
		t.Fatal("changed image did not create a bitmap")
	}
	if len(surface.canvas.bitmaps) != 1 {
		t.Fatalf("image cache retained stale revisions: %d entries", len(surface.canvas.bitmaps))
	}
	for key := range surface.canvas.bitmaps {
		if key.revision != image.Revision() {
			t.Fatal("image cache key did not advance with the revision")
		}
	}
}

func TestD2DPathGradientAndTranslation(t *testing.T) {
	surface := newD2DTestSurface(t, 80, 60)
	gradient := &view.LinearGradient{
		From: view.Point{X: 0, Y: 0},
		To:   view.Point{X: 60, Y: 0},
		Stops: []view.GradientStop{
			{Offset: 0, Color: view.RGB(255, 0, 0)},
			{Offset: 1, Color: view.RGB(0, 0, 255)},
		},
	}
	surface.canvas.Translate(5, 5)
	surface.canvas.FillPath(
		view.NewPath().AddRect(view.Rect{Right: 60, Bottom: 20}),
		view.Paint{Gradient: gradient},
	)
	surface.canvas.StrokePath(
		view.NewPath().MoveTo(5, 40).LineTo(65, 40),
		view.Paint{Gradient: gradient, StrokeWidth: 4},
	)
	surface.finish()
	left := d2dTestPixel(surface, 8, 12)
	right := d2dTestPixel(surface, 60, 12)
	if red := left >> 16 & 0xff; red < 220 {
		t.Fatalf("gradient left = 0x%08x", left)
	}
	if blue := right & 0xff; blue < 220 {
		t.Fatalf("gradient right = 0x%08x", right)
	}
	if red := d2dTestPixel(surface, 12, 45) >> 16 & 0xff; red < 200 {
		t.Fatalf("gradient stroke start = 0x%08x", d2dTestPixel(surface, 12, 45))
	}
	if blue := d2dTestPixel(surface, 60, 45) & 0xff; blue < 200 {
		t.Fatalf("gradient stroke end = 0x%08x", d2dTestPixel(surface, 60, 45))
	}
	if got := d2dTestRGB(surface, 2, 2); got != 0 {
		t.Fatalf("translated path leaked to 0x%08x", got)
	}
}

func TestD2DPathClip(t *testing.T) {
	surface := newD2DTestSurface(t, 50, 50)
	surface.canvas.ClipRect(view.Rect{Right: 20, Bottom: 20})
	surface.canvas.FillPath(
		view.NewPath().AddRect(view.Rect{Right: 40, Bottom: 40}),
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	surface.finish()
	if got := d2dTestRGB(surface, 10, 10); got != 0x00ff0000 {
		t.Fatalf("inside clip pixel = 0x%08x", got)
	}
	if got := d2dTestRGB(surface, 30, 30); got != 0 {
		t.Fatalf("outside clip pixel = 0x%08x", got)
	}
}

func TestD2DDrawLinearGradient(t *testing.T) {
	surface := newD2DTestSurface(t, 60, 20)
	gradient := &view.LinearGradient{
		From: view.Point{X: 0, Y: 0},
		To:   view.Point{X: 60, Y: 0},
		Stops: []view.GradientStop{
			{Offset: 0, Color: view.RGB(0, 255, 0)},
			{Offset: 1, Color: view.RGB(0, 0, 255)},
		},
	}
	surface.canvas.DrawLinearGradient(view.Rect{Right: 60, Bottom: 20}, gradient, 1)
	surface.finish()
	if green := d2dTestPixel(surface, 2, 10) >> 8 & 0xff; green < 220 {
		t.Fatalf("gradient start = 0x%08x", d2dTestPixel(surface, 2, 10))
	}
	if blue := d2dTestPixel(surface, 57, 10) & 0xff; blue < 220 {
		t.Fatalf("gradient end = 0x%08x", d2dTestPixel(surface, 57, 10))
	}
}

func TestD2DGradientStopsCacheIgnoresPosition(t *testing.T) {
	surface := newD2DTestSurface(t, 60, 20)
	gradient := &view.LinearGradient{
		From: view.Point{X: 0, Y: 0},
		To:   view.Point{X: 20, Y: 0},
		Stops: []view.GradientStop{
			{Offset: 0, Color: view.Hex("#000000")},
			{Offset: 1, Color: view.Hex("#ffffff")},
		},
	}
	surface.canvas.DrawLinearGradient(view.Rect{Right: 20, Bottom: 10}, gradient, 1)
	gradient.From.X = 10
	gradient.To.X = 30
	surface.canvas.DrawLinearGradient(view.Rect{Right: 20, Bottom: 10}, gradient, 1)
	if len(surface.canvas.gradients) != 1 {
		t.Fatalf("gradient stop collections = %d, want 1", len(surface.canvas.gradients))
	}
}

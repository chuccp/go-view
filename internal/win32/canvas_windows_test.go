//go:build windows

package win32

import (
	"context"
	"math"
	"syscall"
	"testing"
	"testing/fstest"
	"time"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func pixel(c *gdiCanvas, x, y int) uint32 {
	return *(*uint32)(unsafe.Add(c.bits, (y*int(c.widthPx)+x)*4))
}

type canvasContext struct {
	density float32
	res     *view.Resources
}

func (c canvasContext) Theme() *view.Theme { return view.LightTheme() }
func (c canvasContext) Density() float32 {
	if c.density <= 0 {
		return 1
	}
	return c.density
}
func (c canvasContext) Resources() *view.Resources { return c.res }
func (canvasContext) Deadline() (time.Time, bool)  { return context.Background().Deadline() }
func (canvasContext) Done() <-chan struct{}        { return context.Background().Done() }
func (canvasContext) Err() error                   { return context.Background().Err() }
func (canvasContext) Value(key any) any            { return context.Background().Value(key) }
func (canvasContext) IsUIThread() bool             { return true }

func TestCanvasPaintsViewTree(t *testing.T) {
	ctx := canvasContext{}
	host := view.NewViewHost(ctx, 200, 100, nil)
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetGravity(view.GravityCenter)
	root.AddView(view.NewTextView(ctx, "Hello"))
	host.SetContentView(root)

	c, err := newGDICanvas(200, 100, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.dispose()
	host.Paint(c)

	nonWhite := 0
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			if pixel(c, x, y) != 0x00ffffff {
				nonWhite++
			}
		}
	}
	if nonWhite == 0 {
		t.Fatal("view tree painted only the white background")
	}
}

func TestCanvasLayoutAtHighDPI(t *testing.T) {
	res, err := view.LoadResources(fstest.MapFS{
		"values/strings.xml": &fstest.MapFile{Data: []byte(`<resources><string name="t">计数器</string></resources>`)},
		"layout/main.xml":    &fstest.MapFile{Data: []byte(`<LinearLayout orientation="vertical" gravity="center" gap="12" padding="20"><TextView id="@+id/t" text="@string/t" textSize="20" /></LinearLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := canvasContext{density: 1.5, res: res}
	host := view.NewViewHost(ctx, 460, 320, nil)
	root, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	host.SetContentView(root)
	c, err := newGDICanvas(460, 320, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	defer c.dispose()
	host.Paint(c)

	layout := root.Widget().(*view.LinearLayout)
	child := layout.GetChildAt(0)
	t.Logf("child size = %v x %v", child.GetWidth(), child.GetHeight())
	if child.GetWidth() <= 0 || child.GetHeight() <= 0 || child.GetWidth() > 200 || child.GetHeight() > 100 {
		t.Fatalf("unexpected child size %v x %v", child.GetWidth(), child.GetHeight())
	}
	measured := c.MeasureText("计数器", view.Paint{TextSize: 20})
	t.Logf("measure = %v", measured)
	if measured.Width <= 0 || measured.Height <= 0 || measured.Height > 100 {
		t.Fatalf("unexpected measure %v", measured)
	}
}

func TestCanvasTextMetricsAndFontDiagnostics(t *testing.T) {
	c, err := newGDICanvas(240, 80, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.dispose()
	paint := view.Paint{TextSize: 14, FontFamily: "Segoe UI"}
	size := c.MeasureText("Hello", paint)
	metrics := c.MeasureTextMetrics("Hello", paint)
	if metrics.Width != size.Width || metrics.Height != size.Height ||
		metrics.Ascent <= 0 || metrics.Descent < 0 ||
		metrics.Ascent+metrics.Descent != metrics.Height {
		t.Fatalf("GDI metrics size=%+v measured=%+v", metrics, size)
	}
	ascii := c.InspectTextFontRuns("Hello", paint)
	if len(ascii) != 1 || ascii[0].Text != "Hello" ||
		ascii[0].Family == "" || !ascii[0].Resolved {
		t.Fatalf("GDI ASCII font diagnostics = %+v", ascii)
	}
	complexScript := c.InspectTextFontRuns("计数器", paint)
	if len(complexScript) != 1 || complexScript[0].Resolved {
		t.Fatalf("GDI implicit-linking diagnostics = %+v", complexScript)
	}
}

func gdiExtent(c *gdiCanvas, s string, p view.Paint) float32 {
	font := c.fontFor(p)
	old, _, _ := procSelectObject.Call(c.hdc, font)
	defer procSelectObject.Call(c.hdc, old)
	line, err := syscall.UTF16FromString(s)
	if err != nil || len(line) <= 1 {
		return 0
	}
	var sz sizeT
	ret, _, _ := procGetTextExtentPoint32W.Call(
		c.hdc,
		uintptr(unsafe.Pointer(&line[0])),
		uintptr(len(line)-1),
		uintptr(unsafe.Pointer(&sz)),
	)
	if ret == 0 {
		return 0
	}
	return float32(sz.cx) / c.scale
}

func TestGDIASCIIWidthMatchesExtent(t *testing.T) {
	c, err := newGDICanvas(200, 50, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	defer c.dispose()
	samples := []string{"0.00", "123.45", "-999.99", "Hello world", "The quick brown fox", "0123456789", "abc def", "WAV"}
	paints := []view.Paint{
		{TextSize: 11},
		{TextSize: 14, Bold: true},
		{TextSize: 16, Italic: true},
		{TextSize: 13, Monospace: true},
	}
	for _, paint := range paints {
		for _, sample := range samples {
			want := gdiExtent(c, sample, paint)
			got := c.MeasureText(sample, paint).Width
			if math.Abs(float64(got-want)) > 0.01 {
				t.Fatalf("MeasureText(%q, %+v) = %v, GDI extent %v", sample, paint, got, want)
			}
		}
	}
}

func TestDirectWriteASCIIFontMetrics(t *testing.T) {
	if err := loadD2DRuntime(); err != nil {
		t.Skipf("DirectWrite unavailable: %v", err)
	}
	face := createDWriteFontFace("Segoe UI", 400, 0)
	if face == 0 {
		t.Skip("Segoe UI font face unavailable")
	}
	defer releaseCOM(face)
	var metrics d2dFontMetrics
	callCOM(face, 8, uintptr(unsafe.Pointer(&metrics)))
	if metrics.designUnitsPerEm == 0 || metrics.ascent == 0 {
		t.Fatalf("font metrics = %+v", metrics)
	}
	var codepoints [95]uint32
	var indices [95]uint16
	for i := range codepoints {
		codepoints[i] = uint32(0x20 + i)
	}
	if _, err := comCall(face, 11, uintptr(unsafe.Pointer(&codepoints[0])), uintptr(len(codepoints)), uintptr(unsafe.Pointer(&indices[0]))); err != nil {
		t.Fatalf("GetGlyphIndices: %v", err)
	}
	var glyphMetrics [95]d2dGlyphMetrics
	if _, err := comCall(face, 10, uintptr(unsafe.Pointer(&indices[0])), uintptr(len(indices)), uintptr(unsafe.Pointer(&glyphMetrics[0])), 0); err != nil {
		t.Fatalf("GetDesignGlyphMetrics: %v", err)
	}
	for _, ch := range []byte("0A.") {
		if advance := glyphMetrics[ch-0x20].advanceWidth; advance == 0 {
			t.Fatalf("glyph %q advance = 0", ch)
		}
	}
}

func TestCanvasDrawImage(t *testing.T) {
	img := view.NewImage(2, 2)
	img.Set(0, 0, view.RGB(255, 0, 0))
	img.Set(1, 0, view.RGB(0, 255, 0))
	img.Set(0, 1, view.RGB(0, 0, 255))
	img.Set(1, 1, view.RGB(255, 255, 255))

	c, err := newGDICanvas(10, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.dispose()
	c.DrawRect(view.Rect{Right: 10, Bottom: 10}, view.Paint{Color: view.RGB(0, 0, 0)})
	c.DrawImage(img, view.Rect{Right: 10, Bottom: 10}, view.Paint{})
	cases := []struct {
		x, y int
		want uint32
	}{
		{2, 2, 0x00ff0000},
		{7, 2, 0x0000ff00},
		{2, 7, 0x000000ff},
		{7, 7, 0x00ffffff},
	}
	for _, tc := range cases {
		if got := pixel(c, tc.x, tc.y); got != tc.want {
			t.Fatalf("pixel(%d,%d) = %#x, want %#x", tc.x, tc.y, got, tc.want)
		}
	}

	hc, err := newGDICanvas(10, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer hc.dispose()
	hc.DrawRect(view.Rect{Right: 10, Bottom: 10}, view.Paint{Color: view.RGB(0, 0, 0)})
	hc.DrawImage(img, view.Rect{Right: 5, Bottom: 5}, view.Paint{})
	if got := pixel(hc, 2, 2); got != 0x00ff0000 {
		t.Fatalf("high-DPI top-left = %#x", got)
	}
	if got := pixel(hc, 7, 7); got != 0x00ffffff {
		t.Fatalf("high-DPI bottom-right = %#x", got)
	}
	if got := pixel(hc, 12, 12); got != 0 {
		t.Fatalf("high-DPI overflow = %#x", got)
	}

	oc, err := newGDICanvas(10, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer oc.dispose()
	oc.DrawRect(view.Rect{Right: 10, Bottom: 10}, view.Paint{Color: view.RGB(255, 255, 255)})
	red := view.NewImage(1, 1)
	red.Set(0, 0, view.RGB(255, 0, 0))
	oc.DrawImage(red, view.Rect{Right: 10, Bottom: 10}, view.Paint{Color: view.RGBA(0, 0, 0, 0.5)})
	got := pixel(oc, 5, 5)
	r := (got >> 16) & 0xff
	g := (got >> 8) & 0xff
	b := got & 0xff
	if r != 255 || g < 126 || g > 129 || b < 126 || b > 129 {
		t.Fatalf("opacity pixel = %#x", got)
	}
}

func TestCanvasRasterAndText(t *testing.T) {
	c, err := newGDICanvas(100, 50, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.dispose()

	c.DrawRect(view.Rect{Right: 100, Bottom: 50}, view.Paint{Color: view.RGB(255, 0, 0)})
	if got := pixel(c, 10, 10); got != 0x00ff0000 {
		t.Fatalf("background pixel = %#x", got)
	}

	c.DrawRect(view.Rect{Left: 10, Top: 10, Right: 20, Bottom: 20}, view.Paint{Color: view.RGBA(0, 0, 255, 0.5)})
	got := pixel(c, 15, 15)
	if got != 0x007f0080 {
		t.Fatalf("blended pixel = %#x, want 0x007f0080", got)
	}

	c.DrawRoundRect(view.Rect{Left: 30, Top: 10, Right: 70, Bottom: 40}, 8, view.Paint{Color: view.RGB(0, 255, 0)})
	if got := pixel(c, 50, 25); got != 0x0000ff00 {
		t.Fatalf("round rect center = %#x", got)
	}
	if got := pixel(c, 31, 11); got == 0x0000ff00 {
		t.Fatalf("round rect corner was filled: %#x", got)
	}

	size := c.MeasureText("Hello", view.Paint{TextSize: 14})
	if size.Width <= 0 || size.Height <= 0 {
		t.Fatalf("MeasureText = %v", size)
	}
	for _, paint := range []view.Paint{
		{TextSize: 14, Italic: true},
		{TextSize: 14, Monospace: true},
		{TextSize: 14, Bold: true, Italic: true, Monospace: true},
	} {
		styled := c.MeasureText("styled", paint)
		if styled.Width <= 0 || styled.Height <= 0 {
			t.Fatalf("styled MeasureText(%+v) = %+v", paint, styled)
		}
	}

	tc, err := newGDICanvas(100, 50, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer tc.dispose()
	tc.DrawRect(view.Rect{Right: 100, Bottom: 50}, view.Paint{Color: view.RGB(255, 255, 255)})
	tc.DrawText("Hello", 10, 30, view.Paint{Color: view.RGB(0, 0, 0), TextSize: 14})
	changed := false
	for y := 10; y < 45 && !changed; y++ {
		for x := 5; x < 80; x++ {
			if pixel(tc, x, y) != 0x00ffffff {
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatal("DrawText changed no pixels")
	}

	c.Save()
	c.Translate(0, 0)
	c.ClipRect(view.Rect{Right: 5, Bottom: 5})
	c.DrawRect(view.Rect{Right: 100, Bottom: 50}, view.Paint{Color: view.RGB(255, 255, 255)})
	c.Restore()
	if got := pixel(c, 10, 10); got == 0x00ffffff {
		t.Fatal("clip did not prevent drawing")
	}
}

func TestD2DBoldASCIITextIsVisible(t *testing.T) {
	surface := newD2DTestSurface(t, 160, 80)
	surface.canvas.DrawRect(
		view.Rect{Right: 160, Bottom: 80},
		view.Paint{Color: view.RGB(255, 255, 255)},
	)
	surface.canvas.DrawText(
		"Regular MySQL Worker",
		8,
		30,
		view.Paint{Color: view.RGB(0, 0, 0), TextSize: 18},
	)
	surface.canvas.DrawText(
		"Bold MySQL Worker",
		8,
		68,
		view.Paint{Color: view.RGB(0, 0, 0), TextSize: 18, Bold: true},
	)
	surface.finish()
	regular, bold := 0, 0
	for y := 5; y < 75; y++ {
		for x := 5; x < 155; x++ {
			if d2dTestRGB(surface, x, y) != 0x00ffffff {
				if y < 40 {
					regular++
				} else {
					bold++
				}
			}
		}
	}
	if regular == 0 || bold == 0 {
		t.Fatalf("text pixels: regular=%d bold=%d", regular, bold)
	}
}

func TestD2DCJKTextIsVisible(t *testing.T) {
	surface := newD2DTestSurface(t, 180, 60)
	surface.canvas.DrawRect(
		view.Rect{Right: 180, Bottom: 60},
		view.Paint{Color: view.RGB(255, 255, 255)},
	)
	surface.canvas.DrawText(
		"中文数据库",
		8,
		42,
		view.Paint{Color: view.RGB(0, 0, 0), TextSize: 18},
	)
	surface.finish()
	for y := 5; y < 55; y++ {
		for x := 5; x < 175; x++ {
			if d2dTestRGB(surface, x, y) != 0x00ffffff {
				return
			}
		}
	}
	t.Fatal("CJK text rendered no pixels")
}

func TestGDICanvasTransformAffectsGeometry(t *testing.T) {
	c, err := newGDICanvas(40, 30, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer c.dispose()
	c.Save()
	c.Translate(10, 5)
	c.Transform(view.ScaleMatrix(0.5, 0.5))
	c.Alpha(0.5)
	c.DrawRect(view.Rect{Right: 20, Bottom: 20}, view.Paint{Color: view.RGB(255, 0, 0)})
	c.Restore()
	inside := pixel(c, 12, 7)
	if inside&0x00ffffff == 0 {
		t.Fatalf("transformed pixel = %#x", inside)
	}
	if got := pixel(c, 25, 20); got&0x00ffffff != 0 {
		t.Fatalf("outside transformed pixel = %#x", got)
	}
}

func TestGDICanvasSupportsRetainedPartialPaint(t *testing.T) {
	canvas, err := newGDICanvas(40, 20, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer canvas.dispose()
	if !canvas.SupportsPartialPaint() {
		t.Fatal("GDI backing layer should preserve pixels outside the dirty clip")
	}
}

func TestConfiguredRendererMode(t *testing.T) {
	tests := []struct {
		value string
		want  string
		ok    bool
	}{
		{value: "", want: "auto", ok: true},
		{value: "AUTO", want: "auto", ok: true},
		{value: "gpu", want: "gpu", ok: true},
		{value: "gdi", want: "gdi", ok: true},
		{value: "cpu", want: "gdi", ok: true},
		{value: "d3d12", ok: false},
	}
	for _, test := range tests {
		got, err := configuredRendererMode(test.value)
		if test.ok && err != nil {
			t.Fatalf("mode %q: %v", test.value, err)
		}
		if !test.ok && err == nil {
			t.Fatalf("mode %q: expected an error", test.value)
		}
		if got != test.want {
			t.Fatalf("mode %q = %q, want %q", test.value, got, test.want)
		}
	}
}

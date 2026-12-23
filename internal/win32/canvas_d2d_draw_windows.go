//go:build windows && (amd64 || arm64)

package win32

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

const d2dImageCacheBudget = 8 << 20

type d2dImageKey struct {
	image    *view.Image
	revision uint64
}

type d2dImageEntry struct {
	bitmap uintptr
	bytes  int64
}

type d2dMatrix3x2 struct {
	_11, _12 float32
	_21, _22 float32
	dx, dy   float32
}

func (c *d2dCanvas) beginDrawTransform() bool {
	if c == nil || c.target == 0 {
		return false
	}
	if c.state.matrix.IsIdentity() {
		return false
	}
	matrix := c.state.matrix
	value := d2dMatrix3x2{
		_11: matrix.A, _12: matrix.B,
		_21: matrix.C, _22: matrix.D,
		dx: matrix.E, dy: matrix.F,
	}
	_, _ = comCall(c.target, 30, uintptr(unsafe.Pointer(&value)))
	runtime.KeepAlive(value)
	return true
}

func (c *d2dCanvas) endDrawTransform(active bool) {
	if active && c != nil && c.target != 0 {
		value := d2dMatrix3x2{_11: 1, _22: 1}
		_, _ = comCall(c.target, 30, uintptr(unsafe.Pointer(&value)))
		runtime.KeepAlive(value)
	}
}

func (c *d2dCanvas) Save() {
	if c != nil {
		c.ensureState()
		c.stack = append(c.stack, c.state)
	}
}

func (c *d2dCanvas) ensureState() {
	if c.state.matrix == (view.Matrix{}) {
		c.state.matrix = view.IdentityMatrix()
	}
	if c.state.alpha == 0 {
		c.state.alpha = 1
	}
}

func (c *d2dCanvas) Restore() {
	if c == nil || len(c.stack) == 0 {
		return
	}
	next := c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
	for c.state.clipDepth > next.clipDepth {
		callCOM(c.target, 46)
		c.state.clipDepth--
	}
	c.state = next
}

func (c *d2dCanvas) Translate(dx, dy float32) {
	if c != nil {
		c.ensureState()
		c.state.offsetX += dx
		c.state.offsetY += dy
		c.state.matrix = c.state.matrix.Multiply(view.TranslationMatrix(dx, dy))
	}
}

func (c *d2dCanvas) Transform(matrix view.Matrix) {
	if c != nil {
		c.ensureState()
		c.state.matrix = c.state.matrix.Multiply(matrix)
	}
}

func (c *d2dCanvas) Alpha(alpha float32) {
	if c != nil {
		c.ensureState()
		c.state.alpha *= clampUnit(alpha)
	}
}

func (c *d2dCanvas) ClipRect(rect view.Rect) {
	if c == nil || c.target == 0 {
		return
	}
	c.ensureState()
	rect = c.state.matrix.TransformRect(rect)
	next := intersectRect(c.state.clip, rect)
	if next == c.state.clip {
		return
	}
	c.state.clip = next
}

func (c *d2dCanvas) ClipRoundRect(rect view.Rect, _ float32) {
	c.ClipRect(rect)
}

// ensureClip pushes the logical clip only when a primitive may cross it. Most
// UI drawing stays inside its content rectangle, so deferring the clip avoids
// a Direct2D clip stack push/pop per view while preserving clipping for
// overflowing primitives.
func (c *d2dCanvas) ensureClip(bounds view.Rect) bool {
	if c == nil || c.target == 0 {
		return false
	}
	c.ensureState()
	clip := c.state.clip
	if clip.Left >= clip.Right || clip.Top >= clip.Bottom {
		return false
	}
	if bounds.Right <= clip.Left || bounds.Left >= clip.Right ||
		bounds.Bottom <= clip.Top || bounds.Top >= clip.Bottom {
		return false
	}
	if c.state.clip == c.state.activeClip {
		return true
	}
	if bounds.Left >= clip.Left && bounds.Top >= clip.Top &&
		bounds.Right <= clip.Right && bounds.Bottom <= clip.Bottom {
		return true
	}
	rect := d2dRectF{
		left:   clip.Left,
		top:    clip.Top,
		right:  clip.Right,
		bottom: clip.Bottom,
	}
	callCOM(c.target, 45, uintptr(unsafe.Pointer(&rect)), 0)
	c.state.activeClip = clip
	c.state.clipDepth++
	runtime.KeepAlive(rect)
	return true
}

func (c *d2dCanvas) DrawRect(rect view.Rect, paint view.Paint) {
	if c == nil || c.target == 0 || paint.Color.A == 0 {
		return
	}
	c.ensureState()
	paint.Color = paint.Color.Alpha(c.state.alpha)
	brush := c.brush(paint.Color)
	if brush == 0 {
		return
	}
	draw := d2dRectF{
		left: rect.Left, top: rect.Top, right: rect.Right, bottom: rect.Bottom,
	}
	bounds := c.state.matrix.TransformRect(rect)
	if paint.StrokeWidth > 0 {
		half := paint.StrokeWidth / 2
		bounds.Left -= half
		bounds.Top -= half
		bounds.Right += half
		bounds.Bottom += half
	}
	if !c.ensureClip(bounds) {
		return
	}
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	if paint.StrokeWidth > 0 {
		d2dDrawRectangleFunc(c.target, uintptr(unsafe.Pointer(&draw)), brush, paint.StrokeWidth, 0)
	} else {
		_, _ = comCall(c.target, 17, uintptr(unsafe.Pointer(&draw)), brush)
	}
	runtime.KeepAlive(draw)
}

func (c *d2dCanvas) DrawRoundRect(rect view.Rect, radius float32, paint view.Paint) {
	if c == nil || c.target == 0 || paint.Color.A == 0 {
		return
	}
	c.ensureState()
	paint.Color = paint.Color.Alpha(c.state.alpha)
	brush := c.brush(paint.Color)
	if brush == 0 {
		return
	}
	draw := d2dRoundedRect{
		rect:    d2dRectF{left: rect.Left, top: rect.Top, right: rect.Right, bottom: rect.Bottom},
		radiusX: max(radius, 0),
		radiusY: max(radius, 0),
	}
	bounds := c.state.matrix.TransformRect(rect)
	if paint.StrokeWidth > 0 {
		half := paint.StrokeWidth / 2
		bounds.Left -= half
		bounds.Top -= half
		bounds.Right += half
		bounds.Bottom += half
	}
	if !c.ensureClip(bounds) {
		return
	}
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	if paint.StrokeWidth > 0 {
		_ = d2dDrawRoundedRectFunc(c.target, uintptr(unsafe.Pointer(&draw)), brush, paint.StrokeWidth, 0)
	} else {
		_, _ = comCall(c.target, 19, uintptr(unsafe.Pointer(&draw)), brush)
	}
	runtime.KeepAlive(draw)
}

func (c *d2dCanvas) DrawImage(image *view.Image, rect view.Rect, paint view.Paint) {
	if c == nil || c.target == 0 || image == nil {
		return
	}
	c.ensureState()
	bitmap := c.bitmap(image)
	if bitmap == 0 {
		return
	}
	opacity := float32(1)
	if paint.Color.A != 0 {
		opacity = float32(paint.Color.A) / 255
	}
	draw := d2dRectF{left: rect.Left, top: rect.Top, right: rect.Right, bottom: rect.Bottom}
	if !c.ensureClip(c.state.matrix.TransformRect(rect)) {
		return
	}
	opacity *= c.state.alpha
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	_ = d2dDrawBitmapFunc(
		c.target,
		bitmap,
		uintptr(unsafe.Pointer(&draw)),
		opacity,
		d2dBitmapInterpolation,
		0,
	)
	runtime.KeepAlive(draw)
}

func (c *d2dCanvas) MeasureText(text string, paint view.Paint) view.Size {
	if c == nil || c.measure == nil {
		return view.Size{}
	}
	return c.measure.MeasureText(text, paint)
}

// MeasureTextMetrics shares GDI's shaped horizontal and vertical metrics so
// wrapping, hit testing and native DirectWrite drawing use one line box.
func (c *d2dCanvas) MeasureTextMetrics(
	text string,
	paint view.Paint,
) view.TextMeasurement {
	if c == nil || c.measure == nil {
		return view.TextMeasurement{}
	}
	return c.measure.MeasureTextMetrics(text, paint)
}

// InspectTextFontRuns reports the concrete DirectWrite face. Printable ASCII
// uses that face's cached glyph run directly; other scripts may be split by
// DirectWrite font fallback and therefore remain explicitly unresolved.
func (c *d2dCanvas) InspectTextFontRuns(
	text string,
	paint view.Paint,
) []view.TextFontRun {
	if c == nil || text == "" {
		return nil
	}
	font := c.font(paint)
	if font == nil || font.family == "" {
		return []view.TextFontRun{{
			Text: text, Family: "Segoe UI", Resolved: false,
		}}
	}
	return []view.TextFontRun{{
		Text: text, Family: font.family, Resolved: printableASCII(text),
	}}
}

func (c *d2dCanvas) DrawText(text string, x, y float32, paint view.Paint) {
	if c == nil || c.target == 0 || text == "" || paint.Color.A == 0 {
		return
	}
	if paint.LetterSpacing != 0 {
		c.drawSpacedText(text, x, y, paint)
		return
	}
	c.ensureState()
	x = view.AlignedTextX(x, c.MeasureText(text, paint).Width, paint.Align)
	brush := c.brush(paint.Color)
	if brush == 0 {
		return
	}
	if !c.ensureClip(c.state.matrix.TransformRect(view.Rect{
		Left: x, Top: y - paint.TextSize, Right: x + c.widthDip*4, Bottom: y + paint.TextSize,
	})) {
		return
	}
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	_ = c.font(paint)
	c.drawTextLayout(text, x, y, paint, brush)
}

// DrawTextLayout bypasses the ASCII glyph-run cache and always uses Direct2D's
// complete text layout path. Tree and list labels use this for arbitrary data.
func (c *d2dCanvas) DrawTextLayout(text string, x, y float32, paint view.Paint) {
	if c == nil || c.target == 0 || text == "" || paint.Color.A == 0 {
		return
	}
	if paint.LetterSpacing != 0 {
		c.drawSpacedText(text, x, y, paint)
		return
	}
	c.ensureState()
	x = view.AlignedTextX(x, c.MeasureText(text, paint).Width, paint.Align)
	brush := c.brush(paint.Color)
	if brush == 0 || !c.ensureClip(c.state.matrix.TransformRect(view.Rect{
		Left: x, Top: y - paint.TextSize, Right: x + c.widthDip*4, Bottom: y + paint.TextSize,
	})) {
		return
	}
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	c.drawTextLayout(text, x, y, paint, brush)
}

func (c *d2dCanvas) drawSpacedText(text string, x, y float32, paint view.Paint) {
	clusters := view.TextClusters(text)
	plain := paint
	plain.LetterSpacing = 0
	widths := make([]float32, len(clusters))
	total := float32(0)
	for index, cluster := range clusters {
		widths[index] = c.MeasureText(cluster, plain).Width
		total += widths[index]
		if index > 0 {
			total += paint.LetterSpacing
		}
	}
	cursor := view.AlignedTextX(x, total, paint.Align)
	plain.Align = view.Start
	for index, cluster := range clusters {
		if index > 0 {
			cursor += paint.LetterSpacing
		}
		c.DrawText(cluster, cursor, y, plain)
		cursor += widths[index]
	}
}

func (c *d2dCanvas) drawTextLayout(text string, x, y float32, paint view.Paint, brush uintptr) {
	format := c.textFormat(paint)
	if format == 0 {
		return
	}
	encoded, err := syscall.UTF16FromString(text)
	if err != nil || len(encoded) <= 1 {
		return
	}
	ascent := c.measure.textAscent(paint)
	left := x
	top := y - ascent
	layout := d2dRectF{
		left:   left,
		top:    top,
		right:  left + c.widthDip*4,
		bottom: top + paint.TextSize*2,
	}
	callCOM(
		c.target,
		27,
		uintptr(unsafe.Pointer(&encoded[0])),
		uintptr(len(encoded)-1),
		format,
		uintptr(unsafe.Pointer(&layout)),
		brush,
		d2dDrawTextColorFont|d2dDrawTextClip,
		0,
	)
	runtime.KeepAlive(encoded)
	runtime.KeepAlive(layout)
}

func (c *d2dCanvas) brush(color view.Color) uintptr {
	key := uint32(color.R)<<24 | uint32(color.G)<<16 | uint32(color.B)<<8 | uint32(color.A)
	if brush := c.brushes[key]; brush != 0 {
		return brush
	}
	value := d2dColorF{
		r: float32(color.R) / 255,
		g: float32(color.G) / 255,
		b: float32(color.B) / 255,
		a: float32(color.A) / 255,
	}
	var brush uintptr
	if _, err := comCall(c.target, 8, uintptr(unsafe.Pointer(&value)), 0, uintptr(unsafe.Pointer(&brush))); err != nil {
		return 0
	}
	c.brushes[key] = brush
	for len(c.brushes) > 256 {
		for oldKey, old := range c.brushes {
			if oldKey == key {
				continue
			}
			releaseCOM(old)
			delete(c.brushes, oldKey)
			break
		}
	}
	runtime.KeepAlive(value)
	return brush
}

func (c *d2dCanvas) bitmap(image *view.Image) uintptr {
	if image.Width <= 0 || image.Height <= 0 || len(image.Pix) < image.Width*image.Height*4 {
		return 0
	}
	key := d2dImageKey{image: image, revision: image.Revision()}
	if entry := c.bitmaps[key]; entry != nil {
		return entry.bitmap
	}
	for staleKey, entry := range c.bitmaps {
		if staleKey.image != image || staleKey.revision == key.revision {
			continue
		}
		releaseCOM(entry.bitmap)
		c.bitmapBytes -= entry.bytes
		delete(c.bitmaps, staleKey)
	}
	data := make([]byte, image.Width*image.Height*4)
	for i := 0; i < len(data); i += 4 {
		a := uint32(image.Pix[i+3])
		data[i] = uint8(uint32(image.Pix[i+2]) * a / 255)
		data[i+1] = uint8(uint32(image.Pix[i+1]) * a / 255)
		data[i+2] = uint8(uint32(image.Pix[i]) * a / 255)
		data[i+3] = uint8(a)
	}
	props := d2dBitmapProperties{
		pixelFormat: d2dPixelFormat{format: dxgiFormatBGRA, alphaMode: d2dAlphaModePremult},
	}
	size := d2dSizeU{width: uint32(image.Width), height: uint32(image.Height)}
	var bitmap uintptr
	if _, err := c.createBitmap(size, uintptr(unsafe.Pointer(&data[0])), uintptr(image.Width*4), &props, &bitmap); err != nil {
		return 0
	}
	bytes := int64(len(data))
	for c.bitmapBytes+bytes > d2dImageCacheBudget && len(c.bitmaps) > 0 {
		for oldKey, old := range c.bitmaps {
			releaseCOM(old.bitmap)
			c.bitmapBytes -= old.bytes
			delete(c.bitmaps, oldKey)
			break
		}
	}
	c.bitmaps[key] = &d2dImageEntry{bitmap: bitmap, bytes: bytes}
	c.bitmapBytes += bytes
	runtime.KeepAlive(data)
	return bitmap
}

func (c *d2dCanvas) createBitmap(size d2dSizeU, data, pitch uintptr, props *d2dBitmapProperties, out *uintptr) (uintptr, error) {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		// D2D1_SIZE_U is an 8-byte struct passed in one register on 64-bit.
		packed := uintptr(size.width) | uintptr(size.height)<<32
		return comCall(
			c.target,
			4,
			packed,
			data,
			pitch,
			uintptr(unsafe.Pointer(props)),
			uintptr(unsafe.Pointer(out)),
		)
	}
	return comCall(
		c.target,
		4,
		uintptr(size.width),
		uintptr(size.height),
		data,
		pitch,
		uintptr(unsafe.Pointer(props)),
		uintptr(unsafe.Pointer(out)),
	)
}

// drawGlyphText draws printable-ASCII text as one DirectWrite glyph run.
// Glyph shapes and advances are precomputed per font, so no shaping or text
// layout runs per call. Non-ASCII text returns false and uses DrawText, which
// keeps font fallback and complex-script support intact.

//go:build darwin

package cocoa

import (
	"errors"
	"image"
	"math"
	"unsafe"

	"github.com/chuccp/go-view/internal/filterpixels"
	"github.com/chuccp/go-view/view"
)

type bitmapCanvas struct {
	canvas
	data   unsafe.Pointer
	width  int
	height int
	stride int
}

type alphaMaskCanvas struct {
	context uintptr
	data    unsafe.Pointer
	width   int
	height  int
	stride  int
}

func newTextMaskCanvas(text string, paintSize float32, bold, italic, monospace bool, width, height int, scale float64, baseline float32) *alphaMaskCanvas {
	if text == "" || width <= 0 || height <= 0 {
		return nil
	}
	if scale <= 0 {
		scale = 1
	}
	pixelWidth := int(math.Ceil(float64(width) * scale))
	pixelHeight := int(math.Ceil(float64(height) * scale))
	stride := pixelWidth
	data := calloc(uintptr(stride), uintptr(pixelHeight))
	if data == nil {
		return nil
	}
	space := cgColorSpaceCreateDeviceGray()
	if space == 0 {
		free(data)
		return nil
	}
	context := cgBitmapContextCreate(
		data,
		uintptr(pixelWidth),
		uintptr(pixelHeight),
		8,
		uintptr(stride),
		space,
		0,
	)
	cgColorSpaceRelease(space)
	if context == 0 {
		free(data)
		return nil
	}
	line := createTextLine(text, paintSize, bold, italic, monospace, 255, 255, 255, 255)
	if line == 0 {
		cgContextRelease(context)
		free(data)
		return nil
	}
	defer cfRelease(line)
	cgContextTranslateCTM(context, 0, float64(pixelHeight))
	cgContextScaleCTM(context, scale, -scale)
	cgContextSetTextMatrix(context, affineTransform{A: 1, D: 1})
	cgContextSetGrayFillColor(context, 1, 1)
	cgContextTranslateCTM(context, textureLeftPadding, float64(baseline))
	cgContextScaleCTM(context, 1, -1)
	ctLineDraw(line, context)
	return &alphaMaskCanvas{
		context: context,
		data:    data,
		width:   pixelWidth,
		height:  pixelHeight,
		stride:  stride,
	}
}

func (c *alphaMaskCanvas) dispose() {
	if c == nil {
		return
	}
	disposeCGBitmap(&c.context, &c.data)
}

// OffscreenFrame is a CoreGraphics bitmap surface that does not create or show
// an NSWindow.
type OffscreenFrame struct {
	view.Canvas
	canvas  *bitmapCanvas
	active  *bitmapCanvas
	width   int
	height  int
	scale   float64
	matrix  view.Matrix
	alpha   float32
	stack   []offscreenCanvasState
	filters []offscreenFilterFrame
}

type offscreenCanvasState struct {
	active *bitmapCanvas
	matrix view.Matrix
	alpha  float32
}

type offscreenFilterFrame struct {
	parent *bitmapCanvas
	child  *bitmapCanvas
	matrix view.Matrix
	alpha  float32
	bounds view.Rect
	raw    []view.Filter
}

// NewOffscreenFrame allocates a 1x DIP bitmap frame for headless rendering.
func NewOffscreenFrame(width, height int) (*OffscreenFrame, error) {
	return NewOffscreenFrameScale(width, height, 1)
}

// NewOffscreenFrameScale creates an offscreen bitmap at a display scale.
func NewOffscreenFrameScale(width, height int, scale float64) (*OffscreenFrame, error) {
	if ensureGraphicsRuntime() != nil {
		return nil, runtimeError()
	}
	bitmap := newBitmapCanvas(width, height, scale)
	if bitmap == nil {
		return nil, errors.New("goview: failed to create CoreGraphics bitmap")
	}
	return &OffscreenFrame{
		Canvas: bitmap,
		canvas: bitmap,
		active: bitmap,
		width:  width,
		height: height,
		scale:  scale,
		matrix: view.IdentityMatrix(),
		alpha:  1,
	}, nil
}

// Snapshot copies the current CoreGraphics pixels into Go-owned RGBA storage.
func (f *OffscreenFrame) Snapshot() *image.RGBA {
	if f == nil || f.canvas == nil || f.canvas.data == nil {
		return nil
	}
	return snapshotBitmap(f.canvas)
}

func snapshotBitmap(bitmap *bitmapCanvas) *image.RGBA {
	if bitmap == nil || bitmap.data == nil {
		return nil
	}
	result := image.NewRGBA(image.Rect(0, 0, bitmap.width, bitmap.height))
	source := unsafe.Slice((*byte)(bitmap.data), bitmap.stride*bitmap.height)
	for y := 0; y < bitmap.height; y++ {
		copy(result.Pix[y*result.Stride:y*result.Stride+bitmap.width*4], source[y*bitmap.stride:y*bitmap.stride+bitmap.width*4])
	}
	return result
}

// Close releases CoreGraphics bitmap resources.
func (f *OffscreenFrame) Close() {
	if f != nil && f.canvas != nil {
		for _, frame := range f.filters {
			if frame.child != nil {
				frame.child.dispose()
			}
		}
		f.canvas.dispose()
		f.canvas = nil
		f.active = nil
		f.Canvas = nil
		f.stack = nil
		f.filters = nil
	}
}

func (f *OffscreenFrame) target() *bitmapCanvas {
	if f == nil {
		return nil
	}
	return f.active
}

func (f *OffscreenFrame) Save() {
	if target := f.target(); target != nil {
		target.Save()
		f.stack = append(f.stack, offscreenCanvasState{
			active: target,
			matrix: f.matrix,
			alpha:  f.alpha,
		})
	}
}

func (f *OffscreenFrame) Restore() {
	target := f.target()
	if target == nil || len(f.stack) == 0 {
		return
	}
	target.Restore()
	last := f.stack[len(f.stack)-1]
	f.stack = f.stack[:len(f.stack)-1]
	f.active = last.active
	f.Canvas = last.active
	f.matrix = last.matrix
	f.alpha = last.alpha
}

func (f *OffscreenFrame) Translate(dx, dy float32) {
	if target := f.target(); target != nil {
		target.Translate(dx, dy)
		f.matrix = f.matrix.Multiply(view.TranslationMatrix(dx, dy))
	}
}

func (f *OffscreenFrame) Transform(matrix view.Matrix) {
	if target := f.target(); target != nil {
		target.Transform(matrix)
		f.matrix = f.matrix.Multiply(matrix)
	}
}

func (f *OffscreenFrame) Alpha(alpha float32) {
	if target := f.target(); target != nil {
		target.Alpha(alpha)
		f.alpha = clampAlpha(alpha)
	}
}

func (f *OffscreenFrame) ClipRect(rect view.Rect) {
	if target := f.target(); target != nil {
		target.ClipRect(rect)
	}
}

func (f *OffscreenFrame) ClipRoundRect(rect view.Rect, radius float32) {
	if target := f.target(); target != nil {
		target.ClipRoundRect(rect, radius)
	}
}

func (f *OffscreenFrame) DrawRect(rect view.Rect, paint view.Paint) {
	if target := f.target(); target != nil {
		target.DrawRect(rect, paint)
	}
}

func (f *OffscreenFrame) DrawRoundRect(rect view.Rect, radius float32, paint view.Paint) {
	if target := f.target(); target != nil {
		target.DrawRoundRect(rect, radius, paint)
	}
}

func (f *OffscreenFrame) DrawText(text string, x, y float32, paint view.Paint) {
	if target := f.target(); target != nil {
		target.DrawText(text, x, y, paint)
	}
}

func (f *OffscreenFrame) MeasureText(text string, paint view.Paint) view.Size {
	if target := f.target(); target != nil {
		return target.MeasureText(text, paint)
	}
	return view.Size{}
}

func (f *OffscreenFrame) DrawImage(image *view.Image, rect view.Rect, paint view.Paint) {
	if target := f.target(); target != nil {
		target.DrawImage(image, rect, paint)
	}
}

// BeginFilter isolates subsequent drawing into a transparent bitmap with the
// same transform as the parent. Opacity is applied when the result is
// composited back.
func (f *OffscreenFrame) BeginFilter(bounds view.Rect, filters []view.Filter) {
	if f == nil || f.active == nil || len(filters) == 0 {
		return
	}
	child := newBitmapCanvas(f.width, f.height, f.scale)
	frame := offscreenFilterFrame{
		parent: f.active,
		child:  child,
		matrix: f.matrix,
		alpha:  f.alpha,
		bounds: bounds,
		raw:    append([]view.Filter(nil), filters...),
	}
	f.filters = append(f.filters, frame)
	if child == nil {
		return
	}
	child.Transform(f.matrix)
	f.active = child
	f.Canvas = child
	f.alpha = 1
}

func (f *OffscreenFrame) EndFilter() {
	if f == nil || len(f.filters) == 0 {
		return
	}
	frame := f.filters[len(f.filters)-1]
	f.filters = f.filters[:len(f.filters)-1]
	if frame.child == nil {
		return
	}
	source := premultipliedToStraight(snapshotBitmap(frame.child))
	if source != nil {
		region := deviceBounds(frame.matrix, frame.bounds, f.scale)
		filterpixels.Apply(
			source,
			region,
			frame.raw,
			float32(f.scale),
		)
		clearOutside(source, region)
	}
	f.active = frame.parent
	f.Canvas = frame.parent
	f.matrix = frame.matrix
	f.alpha = frame.alpha
	f.compositeDeviceImage(source, frame.matrix, frame.alpha, false)
}

// BackdropFilter samples pixels already present in the active bitmap. The
// destination copy respects the CoreGraphics clip, including rounded corners
// and damage rectangles established by the caller.
func (f *OffscreenFrame) BackdropFilter(bounds view.Rect, filters []view.Filter) {
	if f == nil || f.active == nil || len(filters) == 0 {
		return
	}
	source := premultipliedToStraight(snapshotBitmap(f.active))
	if source == nil {
		return
	}
	filterpixels.Apply(
		source,
		deviceBounds(f.matrix, bounds, f.scale),
		filters,
		float32(f.scale),
	)
	f.compositeDeviceImage(source, f.matrix, 1, true)
}

func (f *OffscreenFrame) compositeDeviceImage(
	source *image.RGBA,
	matrix view.Matrix,
	alpha float32,
	copyBlend bool,
) {
	if f == nil || f.active == nil || source == nil {
		return
	}
	if !copyBlend && alpha <= 0 {
		return
	}
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	bitmap := view.NewImageFromRGBA(
		source.Bounds().Dx(),
		source.Bounds().Dy(),
		source.Pix,
	)
	if bitmap == nil {
		return
	}
	paint := view.Paint{}
	if !copyBlend && alpha < 1 {
		paint.Color.A = uint8(clampAlpha(alpha)*255 + 0.5)
	}
	f.active.Save()
	if copyBlend && cgContextSetBlendMode != nil {
		cgContextSetBlendMode(f.active.context, cgBlendModeCopy)
	}
	f.active.Transform(inverse)
	f.active.DrawImage(bitmap, view.Rect{
		Right:  float32(f.width),
		Bottom: float32(f.height),
	}, paint)
	f.active.Restore()
}

func deviceBounds(matrix view.Matrix, bounds view.Rect, scale float64) image.Rectangle {
	transformed := matrix.
		Multiply(view.ScaleMatrix(float32(scale), float32(scale))).
		TransformRect(bounds)
	return image.Rect(
		int(math.Floor(float64(transformed.Left))),
		int(math.Floor(float64(transformed.Top))),
		int(math.Ceil(float64(transformed.Right))),
		int(math.Ceil(float64(transformed.Bottom))),
	)
}

func premultipliedToStraight(source *image.RGBA) *image.RGBA {
	if source == nil {
		return nil
	}
	result := image.NewRGBA(source.Bounds())
	copy(result.Pix, source.Pix)
	for offset := 0; offset+3 < len(result.Pix); offset += 4 {
		alpha := uint32(result.Pix[offset+3])
		if alpha == 0 || alpha == 255 {
			continue
		}
		for channel := 0; channel < 3; channel++ {
			value := (uint32(result.Pix[offset+channel])*255 + alpha/2) / alpha
			result.Pix[offset+channel] = uint8(min(value, 255))
		}
	}
	return result
}

func clearOutside(img *image.RGBA, region image.Rectangle) {
	if img == nil {
		return
	}
	region = region.Intersect(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		row := img.PixOffset(img.Bounds().Min.X, y)
		if y < region.Min.Y || y >= region.Max.Y {
			clear(img.Pix[row : row+img.Stride])
			continue
		}
		leftEnd := img.PixOffset(region.Min.X, y)
		rightStart := img.PixOffset(region.Max.X, y)
		clear(img.Pix[row:leftEnd])
		clear(img.Pix[rightStart : row+img.Stride])
	}
}

func runtimeError() error {
	if graphicsErr != nil {
		return graphicsErr
	}
	return errors.New("goview: graphics runtime is unavailable")
}

func newBitmapCanvas(width, height int, scale float64) *bitmapCanvas {
	if width <= 0 || height <= 0 {
		return nil
	}
	if ensureGraphicsRuntime() != nil {
		return nil
	}
	if scale <= 0 {
		scale = 1
	}
	pixelWidth := int(math.Ceil(float64(width) * scale))
	pixelHeight := int(math.Ceil(float64(height) * scale))
	stride := pixelWidth * 4
	data := calloc(uintptr(stride), uintptr(pixelHeight))
	if data == nil {
		return nil
	}
	space := cgColorSpaceCreateDeviceRGB()
	if space == 0 {
		free(data)
		return nil
	}
	bitmapInfo := cgBitmapByteOrder32Big | cgImageAlphaPremultipliedLast
	context := cgBitmapContextCreate(
		data,
		uintptr(pixelWidth),
		uintptr(pixelHeight),
		8,
		uintptr(stride),
		space,
		bitmapInfo,
	)
	cgColorSpaceRelease(space)
	if context == 0 {
		free(data)
		return nil
	}
	cgContextTranslateCTM(context, 0, float64(pixelHeight))
	cgContextScaleCTM(context, scale, -scale)
	return &bitmapCanvas{
		canvas: canvas{context: context},
		data:   data,
		width:  pixelWidth,
		height: pixelHeight,
		stride: stride,
	}
}

func (c *bitmapCanvas) dispose() {
	if c == nil {
		return
	}
	disposeCGBitmap(&c.context, &c.data)
}

func disposeCGBitmap(context *uintptr, data *unsafe.Pointer) {
	if *context != 0 {
		cgContextRelease(*context)
		*context = 0
	}
	if *data != nil {
		free(*data)
		*data = nil
	}
}

func (*bitmapCanvas) SupportsPartialPaint() bool { return false }

func (c *bitmapCanvas) pixel(x, y int) view.Color {
	if c == nil || c.data == nil || x < 0 || y < 0 || x >= c.width || y >= c.height {
		return view.Transparent
	}
	bytes := unsafe.Slice((*byte)(c.data), c.stride*c.height)
	offset := y*c.stride + x*4
	return view.Color{R: bytes[offset], G: bytes[offset+1], B: bytes[offset+2], A: bytes[offset+3]}
}

func (c *bitmapCanvas) clear() {
	if c == nil || c.context == 0 {
		return
	}
	cgContextClearRect(c.context, cgRect{Size: cgSize{Width: float64(c.width), Height: float64(c.height)}})
}

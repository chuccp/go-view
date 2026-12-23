//go:build darwin

package cocoa

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

// The Metal renderer draws instanced rounded quads. Rather than tessellating
// arbitrary paths into aliased triangles inside that pipeline, paths are
// rasterized once by CoreGraphics at the backing-store scale and reused as a
// Metal texture. Repeated frames only draw one textured quad; CoreGraphics also
// provides curve flattening, nonzero fills, gradients and antialiasing without
// adding MSAA or stencil state to the renderer.

const (
	metalDrawCachePathFill uint8 = iota
	metalDrawCachePathStroke
	metalDrawCacheLinearGradient

	metalDrawCacheBudget = 24 << 20
	metalRasterMaxSide   = 4096
	metalRasterMaxPixels = 8 << 20
)

type metalDrawCacheKey struct {
	kind         uint8
	gradient     bool
	pathHash     uint64
	gradientHash uint64
	color        view.Color
	strokeWidth  float32
	lineCap      uint8
	lineJoin     uint8
	rectX        float32
	rectY        float32
	rectW        float32
	rectH        float32
	alpha        float32
	scale        float32
}

type metalDrawCacheEntry struct {
	image      *view.Image
	bytes      int
	lastUse    uint64
	drawWidth  float32
	drawHeight float32
}

type metalPathRaster struct {
	context uintptr
	data    unsafe.Pointer
	width   int
	height  int
	stride  int
}

func newMetalPathRaster(bounds view.Rect, scale float64) *metalPathRaster {
	if ensureGraphicsRuntime() != nil || scale <= 0 {
		return nil
	}
	pixelWidth := int(math.Ceil(float64(bounds.Width()) * scale))
	pixelHeight := int(math.Ceil(float64(bounds.Height()) * scale))
	if pixelWidth < 1 {
		pixelWidth = 1
	}
	if pixelHeight < 1 {
		pixelHeight = 1
	}
	if pixelWidth > metalRasterMaxSide || pixelHeight > metalRasterMaxSide ||
		pixelWidth*pixelHeight > metalRasterMaxPixels {
		return nil
	}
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
	info := cgBitmapByteOrder32Big | cgImageAlphaPremultipliedLast
	context := cgBitmapContextCreate(
		data,
		uintptr(pixelWidth),
		uintptr(pixelHeight),
		8,
		uintptr(stride),
		space,
		info,
	)
	cgColorSpaceRelease(space)
	if context == 0 {
		free(data)
		return nil
	}
	// Match the bitmap canvases: top-left origin in DIPs, scaled to pixels.
	cgContextTranslateCTM(context, 0, float64(pixelHeight))
	cgContextScaleCTM(context, scale, -scale)
	cgContextTranslateCTM(context, -float64(bounds.Left), -float64(bounds.Top))
	return &metalPathRaster{
		context: context,
		data:    data,
		width:   pixelWidth,
		height:  pixelHeight,
		stride:  stride,
	}
}

func (r *metalPathRaster) dispose() {
	if r == nil {
		return
	}
	if r.context != 0 {
		cgContextRelease(r.context)
		r.context = 0
	}
	if r.data != nil {
		free(r.data)
		r.data = nil
	}
}

func (r *metalPathRaster) image() *view.Image {
	if r == nil || r.data == nil || r.width <= 0 || r.height <= 0 {
		return nil
	}
	img := view.NewImage(r.width, r.height)
	if img == nil {
		return nil
	}
	raw := unsafe.Slice((*byte)(r.data), r.stride*r.height)
	for i := 0; i+3 < len(img.Pix); i += 4 {
		alpha := raw[i+3]
		if alpha == 0 {
			continue
		}
		if alpha == 255 {
			img.Pix[i] = raw[i]
			img.Pix[i+1] = raw[i+1]
			img.Pix[i+2] = raw[i+2]
			img.Pix[i+3] = 255
			continue
		}
		inverse := uint32(alpha)
		img.Pix[i] = unpremultiplyChannel(raw[i], inverse)
		img.Pix[i+1] = unpremultiplyChannel(raw[i+1], inverse)
		img.Pix[i+2] = unpremultiplyChannel(raw[i+2], inverse)
		img.Pix[i+3] = alpha
	}
	return img
}

func unpremultiplyChannel(value byte, alpha uint32) byte {
	result := (uint32(value)*255 + alpha/2) / alpha
	if result > 255 {
		result = 255
	}
	return byte(result)
}

const (
	metalHashOffset uint64 = 14695981039346656037
	metalHashPrime  uint64 = 1099511628211
)

func metalHashByte(hash uint64, value byte) uint64 {
	return (hash ^ uint64(value)) * metalHashPrime
}

func metalHashUint32(hash uint64, value uint32) uint64 {
	for shift := uint(0); shift < 32; shift += 8 {
		hash = metalHashByte(hash, byte(value>>shift))
	}
	return hash
}

func metalHashFloat(hash uint64, value float32) uint64 {
	return metalHashUint32(hash, math.Float32bits(value))
}

func metalHashColor(hash uint64, color view.Color) uint64 {
	hash = metalHashByte(hash, color.R)
	hash = metalHashByte(hash, color.G)
	hash = metalHashByte(hash, color.B)
	return metalHashByte(hash, color.A)
}

func metalPathSignature(path *view.Path) uint64 {
	hash := metalHashOffset
	if path == nil {
		return hash
	}
	segments := path.Segments()
	hash = metalHashUint32(hash, uint32(len(segments)))
	for _, segment := range segments {
		hash = metalHashByte(hash, byte(segment.Op))
		for i := range segment.Points {
			hash = metalHashFloat(hash, segment.Points[i].X)
			hash = metalHashFloat(hash, segment.Points[i].Y)
		}
	}
	return hash
}

func metalGradientSignature(gradient *view.LinearGradient) uint64 {
	hash := metalHashOffset
	if gradient == nil {
		return hash
	}
	hash = metalHashFloat(hash, gradient.From.X)
	hash = metalHashFloat(hash, gradient.From.Y)
	hash = metalHashFloat(hash, gradient.To.X)
	hash = metalHashFloat(hash, gradient.To.Y)
	hash = metalHashUint32(hash, uint32(len(gradient.Stops)))
	for _, stop := range gradient.Stops {
		hash = metalHashFloat(hash, stop.Offset)
		hash = metalHashColor(hash, stop.Color)
	}
	return hash
}

func (r *metalRenderer) drawScale() float32 {
	if r == nil || r.scale <= 0 {
		return 1
	}
	return r.scale
}

func (r *metalRenderer) drawCacheLookup(key metalDrawCacheKey) *metalDrawCacheEntry {
	if r == nil || r.drawCache == nil {
		return nil
	}
	entry := r.drawCache[key]
	if entry == nil {
		return nil
	}
	r.drawCacheClock++
	entry.lastUse = r.drawCacheClock
	return entry
}

func (r *metalRenderer) drawCacheStore(key metalDrawCacheKey, entry *metalDrawCacheEntry) {
	if r == nil || entry == nil {
		return
	}
	if r.drawCache == nil {
		r.drawCache = make(map[metalDrawCacheKey]*metalDrawCacheEntry)
	}
	if previous := r.drawCache[key]; previous != nil {
		r.drawCacheBytes -= previous.bytes
	}
	r.drawCacheClock++
	entry.lastUse = r.drawCacheClock
	r.drawCache[key] = entry
	r.drawCacheBytes += entry.bytes
	r.trimDrawCache()
}

func (r *metalRenderer) trimDrawCache() {
	if r == nil {
		return
	}
	for r.drawCacheBytes > metalDrawCacheBudget && len(r.drawCache) > 1 {
		var oldestKey metalDrawCacheKey
		var oldest *metalDrawCacheEntry
		for key, entry := range r.drawCache {
			if oldest == nil || entry.lastUse < oldest.lastUse {
				oldestKey = key
				oldest = entry
			}
		}
		if oldest == nil {
			return
		}
		delete(r.drawCache, oldestKey)
		r.drawCacheBytes -= oldest.bytes
	}
}

func (r *metalRenderer) cachedPathImage(path *view.Path, paint view.Paint, stroke bool) (*view.Image, view.Rect, bool) {
	if r == nil || path == nil || path.IsEmpty() {
		return nil, view.Rect{}, false
	}
	bounds, ok := path.Bounds()
	if !ok || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return nil, view.Rect{}, false
	}
	scale := r.drawScale()
	width := float32(0)
	kind := metalDrawCachePathFill
	if stroke {
		kind = metalDrawCachePathStroke
		width = paint.StrokeWidth
		if width <= 0 {
			width = 1
		}
		bounds = bounds.Inflate(width*6 + 2)
	}
	color := paint.Color
	if paint.Gradient != nil {
		color = view.Color{}
	} else if color.A == 0 {
		return nil, view.Rect{}, false
	}
	key := metalDrawCacheKey{
		kind:        kind,
		gradient:    paint.Gradient != nil,
		pathHash:    metalPathSignature(path),
		color:       color,
		strokeWidth: width,
		lineCap:     uint8(paint.LineCap),
		lineJoin:    uint8(paint.LineJoin),
		scale:       scale,
	}
	if paint.Gradient != nil {
		key.gradientHash = metalGradientSignature(paint.Gradient)
	}
	if entry := r.drawCacheLookup(key); entry != nil {
		return entry.image, view.Rect{
			Left:   bounds.Left,
			Top:    bounds.Top,
			Right:  bounds.Left + entry.drawWidth,
			Bottom: bounds.Top + entry.drawHeight,
		}, true
	}
	raster := newMetalPathRaster(bounds, float64(scale))
	if raster == nil {
		return nil, view.Rect{}, false
	}
	defer raster.dispose()
	drawCanvas := canvas{context: raster.context}
	if stroke {
		drawCanvas.StrokePath(path, paint)
	} else {
		drawCanvas.FillPath(path, paint)
	}
	image := raster.image()
	if image == nil {
		return nil, view.Rect{}, false
	}
	entry := &metalDrawCacheEntry{
		image:      image,
		bytes:      len(image.Pix),
		drawWidth:  float32(raster.width) / scale,
		drawHeight: float32(raster.height) / scale,
	}
	r.drawCacheStore(key, entry)
	return image, view.Rect{
		Left:   bounds.Left,
		Top:    bounds.Top,
		Right:  bounds.Left + entry.drawWidth,
		Bottom: bounds.Top + entry.drawHeight,
	}, true
}

func (r *metalRenderer) cachedLinearGradient(rect view.Rect, gradient *view.LinearGradient, alpha float32) (*view.Image, bool) {
	if r == nil || gradient == nil || len(gradient.Stops) == 0 ||
		rect.Width() <= 0 || rect.Height() <= 0 || alpha <= 0 {
		return nil, false
	}
	scale := r.drawScale()
	key := metalDrawCacheKey{
		kind:         metalDrawCacheLinearGradient,
		gradient:     true,
		gradientHash: metalGradientSignature(gradient),
		rectX:        rect.Left,
		rectY:        rect.Top,
		rectW:        rect.Width(),
		rectH:        rect.Height(),
		alpha:        alpha,
		scale:        scale,
	}
	if entry := r.drawCacheLookup(key); entry != nil {
		return entry.image, true
	}
	raster := newMetalPathRaster(rect, float64(scale))
	if raster == nil {
		return nil, false
	}
	defer raster.dispose()
	drawCanvas := canvas{context: raster.context}
	drawCanvas.DrawLinearGradient(rect, gradient, alpha)
	image := raster.image()
	if image == nil {
		return nil, false
	}
	entry := &metalDrawCacheEntry{
		image:      image,
		bytes:      len(image.Pix),
		drawWidth:  rect.Width(),
		drawHeight: rect.Height(),
	}
	r.drawCacheStore(key, entry)
	return image, true
}

// metalPlainCanvas hides the renderer's optional acceleration interfaces so
// view can software-rasterize an oversized path and composite it through
// DrawImage.
type metalPlainCanvas struct {
	view.Canvas
}

var (
	_ view.PathCanvas     = (*metalWindowCanvas)(nil)
	_ view.GradientCanvas = (*metalWindowCanvas)(nil)
)

// FillPath draws GPU-tessellated triangles, falling back to the CoreGraphics
// texture cache and then software rasterization.
func (c *metalWindowCanvas) FillPath(path *view.Path, paint view.Paint) {
	if c == nil || c.renderer == nil || (paint.Gradient == nil && paint.Color.A == 0) {
		return
	}
	if c.drawGPUCachedPath(path, paint, false) {
		return
	}
	if c.drawCachedPath(path, paint, false) {
		return
	}
	view.FillPathScaled(metalPlainCanvas{c}, path, paint, c.renderer.drawScale())
}

// StrokePath draws GPU-tessellated triangles, falling back to the CoreGraphics
// texture cache and then software rasterization.
func (c *metalWindowCanvas) StrokePath(path *view.Path, paint view.Paint) {
	if c == nil || c.renderer == nil || (paint.Gradient == nil && paint.Color.A == 0) {
		return
	}
	if c.drawGPUCachedPath(path, paint, true) {
		return
	}
	if c.drawCachedPath(path, paint, true) {
		return
	}
	view.StrokePathScaled(metalPlainCanvas{c}, path, paint, c.renderer.drawScale())
}

// DrawLinearGradient fills rect through the CoreGraphics-to-Metal cache.
func (c *metalWindowCanvas) DrawLinearGradient(rect view.Rect, gradient *view.LinearGradient, alpha float32) {
	if c == nil || c.renderer == nil || gradient == nil || len(gradient.Stops) == 0 || alpha <= 0 {
		return
	}
	if image, ok := c.renderer.cachedLinearGradient(rect, gradient, alpha); ok {
		c.DrawImage(image, rect, view.Paint{})
		return
	}
	view.DrawLinearGradientScaled(metalPlainCanvas{c}, rect, gradient, c.renderer.drawScale())
}

func (c *metalWindowCanvas) drawCachedPath(path *view.Path, paint view.Paint, stroke bool) bool {
	image, rect, ok := c.renderer.cachedPathImage(path, paint, stroke)
	if !ok {
		return false
	}
	c.DrawImage(image, rect, view.Paint{})
	return true
}

func offsetMetalRect(rect view.Rect, dx, dy float32) view.Rect {
	rect.Left += dx
	rect.Right += dx
	rect.Top += dy
	rect.Bottom += dy
	return rect
}

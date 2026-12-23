//go:build darwin

package cocoa

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"unsafe"

	"github.com/chuccp/go-view/internal/tessellate"
	"github.com/chuccp/go-view/internal/util"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

const (
	metalPathSupersample   = 2
	metalPathTextureBudget = 32 << 20
	metalPathMaxSide       = 4096
	metalPathMaxPixels     = 8 << 20
	mtlPrimitiveTriangle   = 3
	metalPathTextureMode   = 4
)

type metalPathTexture struct {
	texture    uintptr
	gradient   uintptr
	bytes      int
	lastUse    uint64
	drawWidth  float32
	drawHeight float32
}

type metalPathVertex struct {
	X, Y, T, Pad float32
	R, G, B, A   float32
}

func (r *metalRenderer) cachedPathTexture(path *view.Path, paint view.Paint, stroke bool) (metalTexture, view.Rect, bool) {
	if r == nil || r.pathSolidPipeline == 0 || path == nil || path.IsEmpty() {
		return metalTexture{}, view.Rect{}, false
	}
	if paint.Gradient != nil && (r.pathGradientPipeline == 0 || len(paint.Gradient.Stops) == 0) {
		return metalTexture{}, view.Rect{}, false
	}
	bounds, ok := path.Bounds()
	if !ok || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return metalTexture{}, view.Rect{}, false
	}
	width, kind := pathTextureParams(paint, stroke)
	bounds = strokePathBounds(bounds, width, stroke)
	color := paint.Color
	if paint.Gradient != nil {
		color = view.Color{}
	} else if color.A == 0 {
		return metalTexture{}, view.Rect{}, false
	}
	baseScale := r.drawScale()
	key := metalPathTextureKey(path, paint, kind, width, color, baseScale)
	if entry := r.pathTextureLookup(key); entry != nil {
		r.retainFramePathTexture(entry.texture)
		return metalTexture{texture: entry.texture}, textureRect(bounds, entry.drawWidth, entry.drawHeight), true
	}

	entry, ok := r.rasterizePathTexture(path, paint, stroke, bounds, width, baseScale)
	if !ok {
		return metalTexture{}, view.Rect{}, false
	}
	r.retainFramePathTexture(entry.texture)
	r.storePathTexture(key, entry)
	return metalTexture{texture: entry.texture}, textureRect(bounds, entry.drawWidth, entry.drawHeight), true
}

func pathTextureParams(paint view.Paint, stroke bool) (float32, uint8) {
	kind := metalDrawCachePathFill
	width := float32(0)
	if stroke {
		kind = metalDrawCachePathStroke
		width = paint.StrokeWidth
		if width <= 0 {
			width = 1
		}
	}
	return width, kind
}

func strokePathBounds(bounds view.Rect, width float32, stroke bool) view.Rect {
	if stroke {
		return bounds.Inflate(width*6 + 2)
	}
	return bounds
}

func metalPathTextureKey(
	path *view.Path,
	paint view.Paint,
	kind uint8,
	width float32,
	color view.Color,
	scale float32,
) metalDrawCacheKey {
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
	return key
}

func textureRect(bounds view.Rect, width, height float32) view.Rect {
	return view.Rect{
		Left:   bounds.Left,
		Top:    bounds.Top,
		Right:  bounds.Left + width,
		Bottom: bounds.Top + height,
	}
}

func (r *metalRenderer) rasterizePathTexture(
	path *view.Path,
	paint view.Paint,
	stroke bool,
	bounds view.Rect,
	width, baseScale float32,
) (*metalPathTexture, bool) {
	pixelScale := baseScale * metalPathSupersample
	pixelWidth := int(math.Ceil(float64(bounds.Width()) * float64(pixelScale)))
	pixelHeight := int(math.Ceil(float64(bounds.Height()) * float64(pixelScale)))
	if pixelWidth < 1 {
		pixelWidth = 1
	}
	if pixelHeight < 1 {
		pixelHeight = 1
	}
	if pixelWidth > metalPathMaxSide || pixelHeight > metalPathMaxSide ||
		pixelWidth*pixelHeight > metalPathMaxPixels {
		return nil, false
	}
	var triangles []tessellate.Triangle
	if stroke {
		triangles = tessellate.Stroke(path, width, paint.LineCap, paint.LineJoin)
	} else {
		triangles = tessellate.Fill(path)
	}
	if len(triangles) == 0 {
		return nil, false
	}
	var gradientTexture uintptr
	if paint.Gradient != nil {
		gradientTexture = r.gradientLUT(paint.Gradient)
		if gradientTexture == 0 {
			return nil, false
		}
	}
	texture := r.newRenderTexture(uint32(pixelWidth), uint32(pixelHeight))
	if texture == 0 {
		releaseRawTexture(gradientTexture)
		return nil, false
	}
	vertices := buildMetalPathVertices(triangles, bounds, pixelScale, paint)
	if !r.renderPathTriangles(texture, uint32(pixelWidth), uint32(pixelHeight), vertices, gradientTexture) {
		releaseRawTexture(texture)
		releaseRawTexture(gradientTexture)
		return nil, false
	}
	return &metalPathTexture{
		texture:    texture,
		gradient:   gradientTexture,
		bytes:      pixelWidth*pixelHeight*4 + gradientLUTBytes(gradientTexture),
		drawWidth:  float32(pixelWidth) / pixelScale,
		drawHeight: float32(pixelHeight) / pixelScale,
	}, true
}

func gradientLUTBytes(texture uintptr) int {
	if texture == 0 {
		return 0
	}
	return 256 * 4
}

func buildMetalPathVertices(
	triangles []tessellate.Triangle,
	bounds view.Rect,
	pixelScale float32,
	paint view.Paint,
) []metalPathVertex {
	vertices := make([]metalPathVertex, 0, len(triangles)*3)
	solid := paint.Gradient == nil
	for _, triangle := range triangles {
		for _, point := range triangle {
			vertex := metalPathVertex{
				X: (point.X - bounds.Left) * pixelScale,
				Y: (point.Y - bounds.Top) * pixelScale,
			}
			if paint.Gradient != nil {
				vertex.T = metalGradientT(paint.Gradient, point)
			}
			if solid {
				vertex.R = float32(paint.Color.R) / 255
				vertex.G = float32(paint.Color.G) / 255
				vertex.B = float32(paint.Color.B) / 255
				vertex.A = float32(paint.Color.A) / 255
			}
			vertices = append(vertices, vertex)
		}
	}
	return vertices
}

func (r *metalRenderer) renderPathTriangles(
	texture uintptr,
	width, height uint32,
	vertices []metalPathVertex,
	gradientTexture uintptr,
) bool {
	if r == nil || texture == 0 || len(vertices) == 0 || r.pathSolidPipeline == 0 {
		return false
	}
	pipeline := r.pathSolidPipeline
	if gradientTexture != 0 {
		pipeline = r.pathGradientPipeline
	}
	if pipeline == 0 {
		return false
	}
	vertexBytes := uintptr(len(vertices)) * uintptr(unsafe.Sizeof(metalPathVertex{}))
	buffer := sendID(
		objc.ID(r.device),
		"newBufferWithBytes:length:options:",
		uintptr(unsafe.Pointer(&vertices[0])),
		vertexBytes,
		mtlStorageModeShared,
	)
	if buffer == 0 {
		return false
	}
	descriptor := sendObject(uintptr(objc.ID(objc.GetClass("MTLRenderPassDescriptor"))), "renderPassDescriptor")
	if descriptor == 0 {
		sendID(objc.ID(buffer), "release")
		return false
	}
	attachment := sendObject(sendObject(descriptor, "colorAttachments"), "objectAtIndexedSubscript:", 0)
	if attachment == 0 {
		sendID(objc.ID(buffer), "release")
		return false
	}
	send1(attachment, r.selTarget, texture)
	send1(attachment, r.selLoad, mtlLoadActionClear)
	send1(attachment, r.selStore, mtlStoreActionStore)
	metalSetClearColor(attachment, selector("setClearColor:"), metalClearColor{})
	commandBuffer := sendRet0(r.queue, r.selCommandBuffer)
	if commandBuffer == 0 {
		sendID(objc.ID(buffer), "release")
		return false
	}
	encoder := sendRet1(commandBuffer, r.selEncoder, descriptor)
	if encoder == 0 {
		sendID(objc.ID(buffer), "release")
		return false
	}
	size := metalFloat2{Width: float32(width), Height: float32(height)}
	send1(encoder, r.selPipeline, pipeline)
	send3(encoder, r.selVertexBuf, buffer, 0, 0)
	send3(encoder, r.selVertexBytes, uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size), 1)
	if gradientTexture != 0 {
		send2(encoder, r.selTexture, gradientTexture, 0)
		send2(encoder, r.selSampler, r.sampler, 0)
	}
	send5(encoder, r.selDraw, mtlPrimitiveTriangle, 0, uintptr(len(vertices)), 1, 0)
	send0(encoder, r.selEnd)
	send0(commandBuffer, r.selCommit)
	if r.pathSynchronous {
		sendObject(commandBuffer, "waitUntilCompleted")
	}
	sendID(objc.ID(buffer), "release")
	if r.pathSynchronous && sendObject(commandBuffer, "status") == 5 {
		return false
	}
	runtime.KeepAlive(vertices)
	runtime.KeepAlive(size)
	return true
}

func (r *metalRenderer) gradientLUT(gradient *view.LinearGradient) uintptr {
	if r == nil || gradient == nil || len(gradient.Stops) == 0 {
		return 0
	}
	stops := append([]view.GradientStop(nil), gradient.Stops...)
	slices.SortStableFunc(stops, func(a, b view.GradientStop) int { return cmp.Compare(a.Offset, b.Offset) })
	for i := range stops {
		stops[i].Offset = util.Clamp01(stops[i].Offset)
	}
	pixels := make([]byte, 256*4)
	for i := 0; i < 256; i++ {
		color := sampleMetalStops(stops, float32(i)/255)
		offset := i * 4
		pixels[offset] = color.R
		pixels[offset+1] = color.G
		pixels[offset+2] = color.B
		pixels[offset+3] = color.A
	}
	return r.newTexture(256, 1, mtlPixelFormatRGBA8Unorm, pixels)
}

func sampleMetalStops(stops []view.GradientStop, t float32) view.Color {
	if len(stops) == 0 {
		return view.Transparent
	}
	t = util.Clamp01(t)
	if t <= stops[0].Offset {
		return stops[0].Color
	}
	for i := 1; i < len(stops); i++ {
		if t > stops[i].Offset {
			continue
		}
		span := stops[i].Offset - stops[i-1].Offset
		if span <= 0 {
			return stops[i].Color
		}
		local := (t - stops[i-1].Offset) / span
		return mixMetalColor(stops[i-1].Color, stops[i].Color, local)
	}
	return stops[len(stops)-1].Color
}

func mixMetalColor(a, b view.Color, t float32) view.Color {
	lerp := func(x, y uint8) uint8 {
		return uint8(util.ClampFloat(float32(x)+(float32(y)-float32(x))*t, 0, 255))
	}
	return view.Color{R: lerp(a.R, b.R), G: lerp(a.G, b.G), B: lerp(a.B, b.B), A: lerp(a.A, b.A)}
}

func metalGradientT(gradient *view.LinearGradient, point view.Point) float32 {
	if gradient == nil {
		return 0
	}
	dx := gradient.To.X - gradient.From.X
	dy := gradient.To.Y - gradient.From.Y
	denominator := dx*dx + dy*dy
	if denominator <= 0.000001 {
		return 0
	}
	return ((point.X-gradient.From.X)*dx + (point.Y-gradient.From.Y)*dy) / denominator
}

func (r *metalRenderer) pathTextureLookup(key metalDrawCacheKey) *metalPathTexture {
	if r == nil || r.pathTextures == nil {
		return nil
	}
	entry := r.pathTextures[key]
	if entry == nil {
		return nil
	}
	r.pathTextureClock++
	entry.lastUse = r.pathTextureClock
	return entry
}

func (r *metalRenderer) storePathTexture(key metalDrawCacheKey, entry *metalPathTexture) {
	if r == nil || entry == nil {
		return
	}
	if r.pathTextures == nil {
		r.pathTextures = make(map[metalDrawCacheKey]*metalPathTexture)
	}
	if previous := r.pathTextures[key]; previous != nil {
		r.pathTextureBytes -= previous.bytes
		releasePathTextureEntry(previous)
	}
	r.pathTextureClock++
	entry.lastUse = r.pathTextureClock
	r.pathTextures[key] = entry
	r.pathTextureBytes += entry.bytes
	r.trimPathTextures()
}

func (r *metalRenderer) trimPathTextures() {
	if r == nil {
		return
	}
	for r.pathTextureBytes > metalPathTextureBudget && len(r.pathTextures) > 1 {
		var oldestKey metalDrawCacheKey
		var oldest *metalPathTexture
		for key, entry := range r.pathTextures {
			if oldest == nil || entry.lastUse < oldest.lastUse {
				oldestKey = key
				oldest = entry
			}
		}
		if oldest == nil {
			return
		}
		delete(r.pathTextures, oldestKey)
		r.pathTextureBytes -= oldest.bytes
		releasePathTextureEntry(oldest)
	}
}

func releasePathTextureEntry(entry *metalPathTexture) {
	if entry == nil {
		return
	}
	releaseRawTexture(entry.texture)
	releaseRawTexture(entry.gradient)
	entry.texture = 0
	entry.gradient = 0
}

func releaseRawTexture(texture uintptr) {
	if texture != 0 {
		sendID(objc.ID(texture), "release")
	}
}

func (r *metalRenderer) retainFramePathTexture(texture uintptr) {
	if r == nil || texture == 0 {
		return
	}
	sendID(objc.ID(texture), "retain")
	r.framePathTextures = append(r.framePathTextures, texture)
}

func (r *metalRenderer) releaseFramePathTextures() {
	if r == nil {
		return
	}
	for _, texture := range r.framePathTextures {
		if texture != 0 {
			sendID(objc.ID(texture), "release")
		}
	}
	r.framePathTextures = r.framePathTextures[:0]
}

func (c *metalWindowCanvas) drawGPUCachedPath(path *view.Path, paint view.Paint, stroke bool) bool {
	if c == nil || c.renderer == nil {
		return false
	}
	texture, rect, ok := c.renderer.cachedPathTexture(path, paint, stroke)
	if !ok {
		return false
	}
	rect = offsetMetalRect(rect, c.state.offsetX, c.state.offsetY)
	c.appendTextureMode(
		texture,
		rect,
		view.RGB(255, 255, 255),
		1,
		[4]float32{0, 0, 1, 1},
		metalPathTextureMode,
	)
	return true
}

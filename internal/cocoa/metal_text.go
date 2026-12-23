//go:build darwin

package cocoa

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func (r *metalRenderer) textGlyphLayout(text string, paint view.Paint) (*metalTextGlyphLayout, bool) {
	if r == nil || text == "" || len(text) > 512 || r.scale <= 0 {
		return nil, false
	}
	layoutKey := metalTextKey{
		text:      text,
		size:      paint.TextSize,
		bold:      paint.Bold,
		italic:    paint.Italic,
		monospace: paint.Monospace,
		scale:     r.scale,
	}
	if layout, ok := r.textLayouts[layoutKey]; ok {
		return layout, layout != nil
	}
	layout := &metalTextGlyphLayout{}
	built := shapeTextGlyphsWithScratch(text, paint, &r.glyphScratch, func(shaped []shapedGlyph, size view.Size) bool {
		layout.size = size
		for _, item := range shaped {
			penPixels := float64(item.x) * float64(r.scale)
			basePixels := math.Floor(penPixels)
			subpixel := int(math.Round((penPixels - basePixels) * 4))
			if subpixel == 4 {
				basePixels++
				subpixel = 0
			}
			key := metalTextGlyphKey{
				font:      item.fontName,
				id:        item.id,
				size:      paint.TextSize,
				bold:      paint.Bold,
				italic:    paint.Italic,
				monospace: paint.Monospace,
				scale:     r.scale,
				subpixel:  uint8(subpixel),
			}
			glyph, ok := r.textGlyph(key, item)
			if !ok {
				return false
			}
			if glyph == nil {
				continue
			}
			layout.glyphs = append(layout.glyphs, metalTextGlyphDraw{
				glyph: glyph,
				x:     float32(basePixels)/r.scale + glyph.left,
				y:     glyph.top - item.y,
			})
		}
		return true
	})
	if !built {
		r.textLayouts[layoutKey] = nil
		return nil, false
	}
	const maxTextGlyphLayouts = 131072
	if len(r.textLayouts) >= maxTextGlyphLayouts {
		clear(r.textLayouts)
	}
	r.textLayouts[layoutKey] = layout
	return layout, true
}

func (r *metalRenderer) textGlyph(key metalTextGlyphKey, item shapedGlyph) (*metalTextGlyph, bool) {
	if glyph := r.textGlyphs[key]; glyph != nil {
		r.textureClock++
		glyph.atlas.texture.lastUse = r.textureClock
		return glyph, true
	}
	mask, ok := rasterizeGlyph(item.font, item.id, r.scale, int(key.subpixel))
	if !ok {
		return nil, false
	}
	if mask.empty {
		return nil, true
	}
	atlas := r.textAtlasFor(mask.pixelWidth, mask.pixelHeight)
	if atlas == nil {
		return nil, false
	}
	x, y, ok := atlas.allocate(mask.pixelWidth, mask.pixelHeight)
	if !ok {
		return nil, false
	}
	metalReplaceRegion(
		atlas.texture.texture,
		selector("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"),
		metalRegion{
			X: uint(x),
			Y: uint(y),
			W: uint(mask.pixelWidth),
			H: uint(mask.pixelHeight),
			D: 1,
		},
		0,
		unsafe.Pointer(&mask.pixels[0]),
		uint(mask.pixelWidth),
	)
	r.textureClock++
	atlas.texture.lastUse = r.textureClock
	glyph := &metalTextGlyph{
		atlas:     atlas,
		x:         x,
		y:         y,
		width:     mask.pixelWidth,
		height:    mask.pixelHeight,
		left:      mask.left,
		top:       mask.top,
		dipWidth:  mask.dipWidth,
		dipHeight: mask.dipHeight,
	}
	r.textGlyphs[key] = glyph
	return glyph, true
}

func (r *metalRenderer) measureText(text string, paint view.Paint) view.Size {
	key := metalTextKey{
		text:      text,
		size:      paint.TextSize,
		bold:      paint.Bold,
		italic:    paint.Italic,
		monospace: paint.Monospace,
		scale:     r.scale,
	}
	if size, ok := r.textMeasures[key]; ok {
		return size
	}
	size := r.measure.MeasureText(text, paint)
	if len(r.textMeasures) >= 131072 {
		clear(r.textMeasures)
	}
	r.textMeasures[key] = size
	return size
}

func (r *metalRenderer) textTexture(text string, paint view.Paint) *metalTextEntry {
	key := metalTextKey{
		text:      text,
		size:      paint.TextSize,
		bold:      paint.Bold,
		italic:    paint.Italic,
		monospace: paint.Monospace,
		scale:     r.scale,
	}
	if entry, ok := r.textMasks[key]; ok {
		r.textureClock++
		entry.atlas.texture.lastUse = r.textureClock
		return entry
	}
	if r.measure == nil {
		return nil
	}
	measured := r.measureText(text, paint)
	if measured.Width <= 0 || measured.Height <= 0 {
		return nil
	}
	width := int(math.Ceil(float64(measured.Width))) + textureLeftPadding*2
	height := int(math.Ceil(float64(measured.Height))) + textureLeftPadding*2
	baseline := textureBaseline(paint.TextSize)
	mask := newTextMaskCanvas(
		text,
		paint.TextSize,
		paint.Bold,
		paint.Italic,
		paint.Monospace,
		width,
		height,
		float64(r.scale),
		baseline,
	)
	if mask == nil {
		return nil
	}
	defer mask.dispose()
	data := unsafe.Slice((*byte)(mask.data), mask.stride*mask.height)
	if mask.width > textAtlasWidth || mask.height > textAtlasHeight {
		return r.fallbackTextTexture(key, mask, data, width, height, baseline)
	}
	return r.atlasTextTexture(key, mask, data, width, height, baseline)
}

func (r *metalRenderer) fallbackTextTexture(
	key metalTextKey,
	mask *alphaMaskCanvas,
	data []byte,
	width, height int,
	baseline float32,
) *metalTextEntry {
	textureID := r.newTextureBytes(
		uint32(mask.width),
		uint32(mask.height),
		mtlPixelFormatR8Unorm,
		data,
		1,
	)
	if textureID == 0 {
		return nil
	}
	r.textureClock++
	texture := &metalTexture{
		texture: textureID,
		width:   float32(mask.width),
		height:  float32(mask.height),
		bytes:   len(data),
		lastUse: r.textureClock,
	}
	r.textFallbacks[key] = texture
	r.textureBytes += texture.bytes
	entry := &metalTextEntry{
		texture:   texture,
		dipWidth:  float32(width),
		dipHeight: float32(height),
		baseline:  baseline,
	}
	r.textMasks[key] = entry
	return entry
}

func (r *metalRenderer) atlasTextTexture(
	key metalTextKey,
	mask *alphaMaskCanvas,
	data []byte,
	width, height int,
	baseline float32,
) *metalTextEntry {
	atlas := r.textAtlasFor(mask.width, mask.height)
	if atlas == nil {
		return nil
	}
	x, y, ok := atlas.allocate(mask.width, mask.height)
	if !ok {
		return nil
	}
	metalReplaceRegion(
		atlas.texture.texture,
		selector("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"),
		metalRegion{X: uint(x), Y: uint(y), W: uint(mask.width), H: uint(mask.height), D: 1},
		0,
		unsafe.Pointer(&data[0]),
		uint(mask.stride),
	)
	r.textureClock++
	atlas.texture.lastUse = r.textureClock
	entry := &metalTextEntry{
		atlas:     atlas,
		x:         x,
		y:         y,
		width:     mask.width,
		height:    mask.height,
		dipWidth:  float32(width),
		dipHeight: float32(height),
		baseline:  baseline,
	}
	r.textMasks[key] = entry
	return entry
}

const (
	textAtlasWidth  = 2048
	textAtlasHeight = 2048
)

func packAlphaMask(rgba []byte, width, height, stride int) []byte {
	if width <= 0 || height <= 0 {
		return nil
	}
	if stride <= 0 {
		stride = width * 4
	}
	if len(rgba) < stride*height {
		return nil
	}
	mask := make([]byte, width*height)
	for y := 0; y < height; y++ {
		source := rgba[y*stride : y*stride+width*4]
		target := mask[y*width : (y+1)*width]
		for x := range target {
			target[x] = source[x*4+3]
		}
	}
	return mask
}

func (r *metalRenderer) textAtlasFor(width, height int) *metalTextAtlas {
	if width <= 0 || height <= 0 || width > textAtlasWidth || height > textAtlasHeight {
		return nil
	}
	for i := len(r.textAtlases) - 1; i >= 0; i-- {
		atlas := r.textAtlases[i]
		if atlas.canFit(width, height) {
			return atlas
		}
	}
	atlas := r.newTextAtlas()
	if atlas == nil {
		return nil
	}
	r.textAtlases = append(r.textAtlases, atlas)
	return atlas
}

func (r *metalRenderer) newTextAtlas() *metalTextAtlas {
	textureID := r.newSharedTexture(textAtlasWidth, textAtlasHeight, mtlPixelFormatR8Unorm)
	if textureID == 0 {
		return nil
	}
	r.textureClock++
	texture := metalTexture{
		texture: textureID,
		width:   textAtlasWidth,
		height:  textAtlasHeight,
		bytes:   textAtlasWidth * textAtlasHeight,
		lastUse: r.textureClock,
	}
	r.textureBytes += texture.bytes
	return &metalTextAtlas{texture: texture}
}

func (a *metalTextAtlas) canFit(width, height int) bool {
	if a == nil || width <= 0 || height <= 0 || width > textAtlasWidth || height > textAtlasHeight {
		return false
	}
	if a.x+width+1 > textAtlasWidth {
		return a.y+a.rowHeight+height+1 <= textAtlasHeight
	}
	return a.y+height+1 <= textAtlasHeight
}

func (a *metalTextAtlas) allocate(width, height int) (int, int, bool) {
	if !a.canFit(width, height) {
		return 0, 0, false
	}
	if a.x+width+1 > textAtlasWidth {
		a.y += a.rowHeight + 1
		a.x = 0
		a.rowHeight = 0
	}
	x, y := a.x, a.y
	a.x += width + 1
	a.rowHeight = max(a.rowHeight, height)
	return x, y, true
}

func textureBaseline(fontSize float32) float32 {
	if fontSize <= 0 {
		fontSize = 14
	}
	return textureLeftPadding + fontSize*1.1
}

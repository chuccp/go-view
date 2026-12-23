//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/view"
)

func (c *metalWindowCanvas) SupportsPartialPaint() bool {
	return c != nil && c.allowPartial
}

func (c *metalWindowCanvas) SetDirtyRect(rect view.Rect, partial bool) {
	if partial {
		c.SetDirtyRegions([]view.Rect{rect}, true)
		return
	}
	c.SetDirtyRegions(nil, false)
}

func (c *metalWindowCanvas) SetDirtyIntent(explicit bool) {
	if c != nil {
		c.explicitDirty = explicit
	}
}

func (c *metalWindowCanvas) SetDirtyRegions(rects []view.Rect, partial bool) {
	if c == nil {
		return
	}
	c.dirtyKnown = true
	c.rootRegions = append(c.rootRegions[:0], rects...)
	c.damagePartial = partial
	c.skipRootClip = false
	if !partial {
		c.regions = c.regions[:0]
		c.state.clip = view.Rect{Right: c.renderer.width, Bottom: c.renderer.height}
		return
	}
	effective := append(c.regions[:0], rects...)
	if c.hasPending {
		if c.pendingFull {
			c.regions = c.regions[:0]
			c.state.clip = view.Rect{Right: c.renderer.width, Bottom: c.renderer.height}
			c.skipRootClip = true
			return
		} else {
			effective = append(effective, c.pending...)
		}
	}
	c.regions = mergeMetalRects(effective, 8)
	c.state.clip = unionMetalRects(c.regions)
	c.skipRootClip = true
}

func (c *metalWindowCanvas) Save() {
	if c != nil {
		c.ensureState()
		c.stack = append(c.stack, c.state)
	}
}

func (c *metalWindowCanvas) ensureState() {
	if c.state.matrix == (view.Matrix{}) {
		c.state.matrix = view.IdentityMatrix()
	}
	if c.state.alpha == 0 {
		c.state.alpha = 1
	}
}

func (c *metalWindowCanvas) Restore() {
	if c == nil || len(c.stack) == 0 {
		return
	}
	c.state = c.stack[len(c.stack)-1]
	c.stack = c.stack[:len(c.stack)-1]
}

func (c *metalWindowCanvas) Translate(dx, dy float32) {
	if c != nil {
		c.ensureState()
		c.state.offsetX += dx
		c.state.offsetY += dy
		c.state.matrix = c.state.matrix.Multiply(view.TranslationMatrix(dx, dy))
	}
}

func (c *metalWindowCanvas) Transform(matrix view.Matrix) {
	if c != nil {
		c.ensureState()
		c.state.matrix = c.state.matrix.Multiply(matrix)
	}
}

func (c *metalWindowCanvas) Alpha(alpha float32) {
	if c != nil {
		c.ensureState()
		c.state.alpha *= clampAlpha(alpha)
	}
}

func (c *metalWindowCanvas) ClipRect(rect view.Rect) {
	if c == nil {
		return
	}
	if c.skipRootClip {
		c.skipRootClip = false
		return
	}
	rect = c.state.matrix.TransformRect(rect)
	c.state.clip = intersectMetalRect(c.state.clip, rect)
}

func (c *metalWindowCanvas) ClipRoundRect(rect view.Rect, _ float32) {
	c.ClipRect(rect)
}

func (c *metalWindowCanvas) DrawRect(rect view.Rect, paint view.Paint) {
	c.appendShape(rect, 0, paint, 0)
}

func (c *metalWindowCanvas) DrawRoundRect(rect view.Rect, radius float32, paint view.Paint) {
	c.appendShape(rect, radius, paint, 0)
}

func (c *metalWindowCanvas) DrawImage(image *view.Image, rect view.Rect, paint view.Paint) {
	if c == nil || image == nil {
		return
	}
	c.ensureState()
	texture := c.renderer.imageTexture(image)
	if texture.texture == 0 {
		return
	}
	opacity := float32(1)
	if paint.Color.A != 0 {
		opacity = float32(paint.Color.A) / 255
	}
	opacity *= c.state.alpha
	c.appendTextureUV(texture, rect, view.RGB(255, 255, 255), opacity, false, [4]float32{0, 0, 1, 1})
}

func (c *metalWindowCanvas) MeasureText(text string, paint view.Paint) view.Size {
	if c == nil || c.renderer.measure == nil {
		return view.Size{}
	}
	if paint.LetterSpacing != 0 {
		plain := paint
		plain.LetterSpacing = 0
		clusters := view.TextClusters(text)
		var width, height float32
		for index, cluster := range clusters {
			size := c.MeasureText(cluster, plain)
			width += size.Width
			height = max(height, size.Height)
			if index > 0 {
				width += paint.LetterSpacing
			}
		}
		return view.Size{Width: max(width, 0), Height: height}
	}
	if layout, ok := c.renderer.textGlyphLayout(text, paint); ok && layout.size.Width > 0 && layout.size.Height > 0 {
		return layout.size
	}
	return c.renderer.measureText(text, paint)
}

func (c *metalWindowCanvas) DrawText(text string, x, y float32, paint view.Paint) {
	if c == nil || text == "" {
		return
	}
	if paint.LetterSpacing != 0 {
		c.drawSpacedText(text, x, y, paint)
		return
	}
	if layout, ok := c.renderer.textGlyphLayout(text, paint); ok {
		x = view.AlignedTextX(x, layout.size.Width, paint.Align)
		for _, draw := range layout.glyphs {
			glyph := draw.glyph
			rect := view.Rect{
				Left:   x + draw.x,
				Top:    y + draw.y,
				Right:  x + draw.x + glyph.dipWidth,
				Bottom: y + draw.y + glyph.dipHeight,
			}
			c.appendTextureUV(
				glyph.atlas.texture,
				rect,
				paint.Color,
				1,
				true,
				textGlyphUV(glyph),
			)
		}
		return
	}
	entry := c.renderer.textTexture(text, paint)
	if entry == nil {
		return
	}
	x = view.AlignedTextX(x, entry.dipWidth, paint.Align)
	rect := view.Rect{
		Left:   x - textureLeftPadding,
		Top:    y - entry.baseline,
		Right:  x - textureLeftPadding + entry.dipWidth,
		Bottom: y - entry.baseline + entry.dipHeight,
	}
	if entry.atlas == nil {
		if entry.texture != nil {
			c.appendTextureUV(*entry.texture, rect, paint.Color, 1, true, [4]float32{0, 0, 1, 1})
		}
		return
	}
	uv := textAtlasUV(entry)
	c.appendTextureUV(entry.atlas.texture, rect, paint.Color, 1, true, uv)
}

func (c *metalWindowCanvas) drawSpacedText(text string, x, y float32, paint view.Paint) {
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

const textureLeftPadding = 2

func textAtlasUV(entry *metalTextEntry) [4]float32 {
	if entry == nil || entry.atlas == nil {
		return [4]float32{0, 0, 1, 1}
	}
	width := entry.atlas.texture.width
	height := entry.atlas.texture.height
	if width <= 0 || height <= 0 {
		return [4]float32{0, 0, 1, 1}
	}
	return [4]float32{
		float32(entry.x) / width,
		float32(entry.y) / height,
		float32(entry.width) / width,
		float32(entry.height) / height,
	}
}

func textGlyphUV(glyph *metalTextGlyph) [4]float32 {
	if glyph == nil || glyph.atlas == nil || glyph.atlas.texture.width <= 0 || glyph.atlas.texture.height <= 0 {
		return [4]float32{0, 0, 1, 1}
	}
	width := glyph.atlas.texture.width
	height := glyph.atlas.texture.height
	return [4]float32{
		float32(glyph.x) / width,
		float32(glyph.y) / height,
		float32(glyph.width) / width,
		float32(glyph.height) / height,
	}
}

func (c *metalWindowCanvas) appendShape(rect view.Rect, radius float32, paint view.Paint, mode float32) {
	if c == nil || paint.Color.A == 0 {
		return
	}
	c.ensureState()
	scale := c.renderer.scale
	stroke := paint.StrokeWidth
	if paint.StrokeWidth > 0 {
		mode = 1
	}
	matrix := c.state.matrix.Multiply(view.ScaleMatrix(scale, scale))
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	world := matrix.TransformRect(rect)
	inst := metalInstance{
		rect: [4]float32{
			world.Left, world.Top, world.Width(), world.Height(),
		},
		color: [4]float32{
			float32(paint.Color.R) / 255,
			float32(paint.Color.G) / 255,
			float32(paint.Color.B) / 255,
			float32(paint.Color.A) / 255 * c.state.alpha,
		},
		radius:    radius,
		uv:        [4]float32{0, 0, 1, 1},
		params:    [2]float32{mode, stroke},
		localRect: [4]float32{rect.Left, rect.Top, rect.Width(), rect.Height()},
		affine: [6]float32{
			matrix.A, matrix.B, matrix.C, matrix.D, matrix.E, matrix.F,
		},
		inverse: [6]float32{
			inverse.A, inverse.B, inverse.C, inverse.D, inverse.E, inverse.F,
		},
	}
	if paint.StrokeWidth > 0 && c.splitStrokeBands(inst, rect, radius, paint.StrokeWidth) {
		return
	}
	c.appendInstance(inst, 0, rect)
}

func (c *metalWindowCanvas) appendTexture(
	texture metalTexture,
	rect view.Rect,
	color view.Color,
	opacity float32,
	tint bool,
) {
	c.appendTextureUV(texture, rect, color, opacity, tint, [4]float32{0, 0, 1, 1})
}

func (c *metalWindowCanvas) appendTextureUV(
	texture metalTexture,
	rect view.Rect,
	color view.Color,
	opacity float32,
	tint bool,
	uv [4]float32,
) {
	mode := float32(2)
	if tint {
		mode = 3
	}
	c.appendTextureMode(texture, rect, color, opacity, uv, mode)
}

func (c *metalWindowCanvas) appendTextureMode(
	texture metalTexture,
	rect view.Rect,
	color view.Color,
	opacity float32,
	uv [4]float32,
	mode float32,
) {
	if c == nil || texture.texture == 0 {
		return
	}
	c.ensureState()
	scale := c.renderer.scale
	matrix := c.state.matrix.Multiply(view.ScaleMatrix(scale, scale))
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	world := matrix.TransformRect(rect)
	inst := metalInstance{
		rect: [4]float32{
			world.Left, world.Top, world.Width(), world.Height(),
		},
		color: [4]float32{
			float32(color.R) / 255,
			float32(color.G) / 255,
			float32(color.B) / 255,
			float32(color.A) / 255 * opacity * c.state.alpha,
		},
		uv:        uv,
		params:    [2]float32{mode, 0},
		localRect: [4]float32{rect.Left, rect.Top, rect.Width(), rect.Height()},
		affine: [6]float32{
			matrix.A, matrix.B, matrix.C, matrix.D, matrix.E, matrix.F,
		},
		inverse: [6]float32{
			inverse.A, inverse.B, inverse.C, inverse.D, inverse.E, inverse.F,
		},
	}
	c.appendInstance(inst, texture.texture, rect)
}

func (c *metalWindowCanvas) appendInstance(inst metalInstance, texture uintptr, rect view.Rect) {
	c.appendInstanceClipped(inst, texture, rect, nil)
}

func (c *metalWindowCanvas) appendInstanceClipped(inst metalInstance, texture uintptr, rect view.Rect, extra *view.Rect) {
	if c == nil {
		return
	}
	c.ensureState()
	baseClip := c.state.clip
	if extra != nil {
		baseClip = intersectMetalRect(baseClip, *extra)
		if metalRectEmpty(baseClip) {
			return
		}
	}
	absolute := c.state.matrix.TransformRect(rect)
	if len(c.regions) == 0 {
		inst.clip = metalRectPixels(baseClip, c.renderer.scale)
		c.commands = append(c.commands, metalCommand{texture: texture})
		c.instances = append(c.instances, inst)
		return
	}
	for _, region := range c.regions {
		clip := intersectMetalRect(region, baseClip)
		if metalRectEmpty(intersectMetalRect(absolute, clip)) {
			continue
		}
		clipped := inst
		clipped.clip = metalRectPixels(clip, c.renderer.scale)
		c.commands = append(c.commands, metalCommand{texture: texture})
		c.instances = append(c.instances, clipped)
	}
}

func (c *metalWindowCanvas) splitStrokeBands(
	inst metalInstance,
	rect view.Rect,
	radius, stroke float32,
) bool {
	if c == nil || stroke <= 0 {
		return false
	}
	width := rect.Right - rect.Left
	height := rect.Bottom - rect.Top
	if width <= 0 || height <= 0 || width*height*c.renderer.scale*c.renderer.scale < 16384 {
		return false
	}
	pixel := 1 / c.renderer.scale
	outer := stroke*0.5 + pixel
	cornerBand := max(radius, 0) + outer + pixel
	sideBand := outer + pixel
	if cornerBand*2 >= height || sideBand*2 >= width {
		return false
	}
	top := view.Rect{
		Left: rect.Left - outer, Top: rect.Top - outer,
		Right: rect.Right + outer, Bottom: rect.Top + cornerBand,
	}
	bottom := view.Rect{
		Left: rect.Left - outer, Top: rect.Bottom - cornerBand,
		Right: rect.Right + outer, Bottom: rect.Bottom + outer,
	}
	middleTop := rect.Top + cornerBand
	middleBottom := rect.Bottom - cornerBand
	left := view.Rect{
		Left: rect.Left - outer, Top: middleTop,
		Right: rect.Left + sideBand, Bottom: middleBottom,
	}
	right := view.Rect{
		Left: rect.Right - sideBand, Top: middleTop,
		Right: rect.Right + outer, Bottom: middleBottom,
	}
	for _, band := range [...]view.Rect{top, bottom, left, right} {
		if !metalRectEmpty(intersectMetalRect(band, c.state.clip)) {
			band := band
			c.appendInstanceClipped(inst, 0, rect, &band)
		}
	}
	return true
}

func metalRectPixels(rect view.Rect, scale float32) [4]float32 {
	return [4]float32{
		rect.Left * scale,
		rect.Top * scale,
		rect.Right * scale,
		rect.Bottom * scale,
	}
}

func (c *metalWindowCanvas) frameDamage() ([]view.Rect, bool) {
	if c == nil || !c.dirtyKnown || !c.damagePartial {
		return nil, true
	}
	return c.rootRegions, false
}

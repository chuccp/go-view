package softcanvas

import (
	"image"
	"math"

	"github.com/chuccp/go-view/view"
)

type layerFrame struct {
	parent      *image.RGBA
	bounds      view.Rect
	options     view.LayerOptions
	device      view.ProjectiveMatrix
	inverse     view.ProjectiveMatrix
	inverseOK   bool
	clip        view.Rect
	parentAlpha float32
}

// BeginLayer redirects drawing into a transparent isolated surface. The
// layer is composited back in EndLayer with its blend mode and mask.
func (c *Canvas) BeginLayer(bounds view.Rect, options view.LayerOptions) {
	if c == nil || c.image == nil {
		return
	}
	device := c.deviceMatrix()
	inverse, ok := device.Invert()
	c.layerFrames = append(c.layerFrames, layerFrame{
		parent:      c.image,
		bounds:      bounds,
		options:     options,
		device:      device,
		inverse:     inverse,
		inverseOK:   ok,
		clip:        c.state.clip,
		parentAlpha: c.state.alpha,
	})
	c.image = image.NewRGBA(c.image.Bounds())
	if options.SeedBackdrop {
		copy(c.image.Pix, c.layerFrames[len(c.layerFrames)-1].parent.Pix)
	}
}

// EndLayer composites the isolated layer onto its parent with the configured
// blend mode and path/luminance mask.
func (c *Canvas) EndLayer() {
	if c == nil || len(c.layerFrames) == 0 {
		return
	}
	frame := c.layerFrames[len(c.layerFrames)-1]
	c.layerFrames = c.layerFrames[:len(c.layerFrames)-1]
	rendered := c.image
	c.image = frame.parent
	if rendered == nil || c.image == nil {
		return
	}
	deviceBounds := frame.device.TransformRect(frame.bounds)
	bounds := rendered.Bounds().
		Intersect(rectToImage(scaleRect(frame.clip, c.scale))).
		Intersect(rectToImage(deviceBounds))
	if bounds.Empty() {
		return
	}
	maskW := frame.options.MaskBounds.Width()
	maskH := frame.options.MaskBounds.Height()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			offset := rendered.PixOffset(x, y)
			src := view.Color{
				R: rendered.Pix[offset], G: rendered.Pix[offset+1],
				B: rendered.Pix[offset+2], A: rendered.Pix[offset+3],
			}
			if src.A == 0 {
				continue
			}
			if c.state.clipMask != nil {
				if !c.clipMaskAllows(x, y) {
					continue
				}
			}
			if frame.options.Mask != nil {
				coverage := float32(1)
				if frame.inverseOK && maskW > 0 && maskH > 0 {
					localX, localY := frame.inverse.TransformPoint(float32(x)+0.5, float32(y)+0.5)
					coverage = view.MaskCoverage(frame.options.Mask, maskW, maskH, localX, localY)
				} else {
					coverage = 0
				}
				if coverage <= 0 {
					continue
				}
				src.A = uint8(float32(src.A)*coverage + 0.5)
				if src.A == 0 {
					continue
				}
			}
			dstOff := c.image.PixOffset(x, y)
			dst := view.Color{
				R: c.image.Pix[dstOff], G: c.image.Pix[dstOff+1],
				B: c.image.Pix[dstOff+2], A: c.image.Pix[dstOff+3],
			}
			out := view.BlendColor(frame.options.BlendMode, dst, src)
			c.image.Pix[dstOff] = out.R
			c.image.Pix[dstOff+1] = out.G
			c.image.Pix[dstOff+2] = out.B
			c.image.Pix[dstOff+3] = out.A
		}
	}
}

func (c *Canvas) clipMaskAllows(x, y int) bool {
	if c.state.clipMask == nil || c.image == nil {
		return true
	}
	b := c.image.Bounds()
	index := (y-b.Min.Y)*b.Dx() + (x - b.Min.X)
	return index >= 0 && index < len(c.state.clipMask) && c.state.clipMask[index] != 0
}

// ApplyShader applies a validated CustomShader program to the current
// isolated layer in device space.
func (c *Canvas) ApplyShader(bounds view.Rect, shader view.CustomShader) {
	if c == nil || c.image == nil {
		return
	}
	norm := shader.Normalize()
	if len(norm.Operations) == 0 {
		return
	}
	device := c.deviceMatrix()
	inverse, inverseOK := device.Invert()
	deviceBounds := device.TransformRect(bounds)
	region := c.image.Bounds().
		Intersect(rectToImage(scaleRect(c.state.clip, c.scale))).
		Intersect(rectToImage(deviceBounds))
	if region.Empty() {
		return
	}
	for _, op := range norm.Operations {
		src := cloneRGBA(c.image)
		for y := region.Min.Y; y < region.Max.Y; y++ {
			for x := region.Min.X; x < region.Max.X; x++ {
				if c.state.clipMask != nil && !c.clipMaskAllows(x, y) {
					continue
				}
				localX, localY := float32(x)+0.5, float32(y)+0.5
				if inverseOK {
					localX, localY = inverse.TransformPoint(localX, localY)
				}
				c.applyShaderPixel(src, x, y, localX, localY, bounds, op)
			}
		}
	}
}

func (c *Canvas) applyShaderPixel(
	src *image.RGBA,
	x, y int,
	localX, localY float32,
	bounds view.Rect,
	op view.ShaderOperation,
) {
	read := func(sx, sy int) view.Color {
		b := src.Bounds()
		if sx < b.Min.X {
			sx = b.Min.X
		} else if sx >= b.Max.X {
			sx = b.Max.X - 1
		}
		if sy < b.Min.Y {
			sy = b.Min.Y
		} else if sy >= b.Max.Y {
			sy = b.Max.Y - 1
		}
		off := src.PixOffset(sx, sy)
		return view.Color{
			R: src.Pix[off], G: src.Pix[off+1],
			B: src.Pix[off+2], A: src.Pix[off+3],
		}
	}
	write := func(color view.Color) {
		off := c.image.PixOffset(x, y)
		c.image.Pix[off] = color.R
		c.image.Pix[off+1] = color.G
		c.image.Pix[off+2] = color.B
		c.image.Pix[off+3] = color.A
	}
	tint := op.Color
	if tint.A == 0 {
		tint = view.Color{R: 0, G: 0, B: 0, A: 255}
	}
	tintColor := func(in view.Color, amount float32) view.Color {
		a := clamp01(amount)
		in.R = uint8(float32(in.R)*(1-a) + float32(tint.R)*a + 0.5)
		in.G = uint8(float32(in.G)*(1-a) + float32(tint.G)*a + 0.5)
		in.B = uint8(float32(in.B)*(1-a) + float32(tint.B)*a + 0.5)
		return in
	}
	switch op.Kind {
	case view.ShaderVignette:
		cx, cy := bounds.Left+bounds.Width()/2, bounds.Top+bounds.Height()/2
		rx, ry := bounds.Width()/2, bounds.Height()/2
		if rx <= 0 || ry <= 0 {
			return
		}
		dx, dy := (localX-cx)/rx, (localY-cy)/ry
		dist := float32(math.Hypot(float64(dx), float64(dy)))
		inner := float32(0.35)
		if op.Radius > 0 {
			inner = max(0, 1-op.Radius/max(rx, ry))
		}
		falloff := clamp01((dist - inner) / max(1-inner, 0.001))
		write(tintColor(read(x, y), op.Strength*falloff))
	case view.ShaderScanlines:
		freq := op.Frequency
		if freq <= 0 {
			freq = 0.25
		}
		phase := (localY*freq + op.Phase) * 2 * float32(math.Pi)
		wave := 0.5 + 0.5*float32(math.Sin(float64(phase)))
		write(tintColor(read(x, y), op.Strength*0.5*wave))
	case view.ShaderPixelate:
		block := op.Radius
		if block <= 0 {
			block = 4
		}
		blockPx := int(math.Round(float64(block * c.scale)))
		if blockPx < 1 {
			blockPx = 1
		}
		centerX := (x/blockPx)*blockPx + blockPx/2
		centerY := (y/blockPx)*blockPx + blockPx/2
		write(read(centerX, centerY))
	case view.ShaderChromaticAberration:
		offset := op.Radius * c.scale
		if offset <= 0 {
			offset = op.Strength * 4 * c.scale
		}
		shift := int(math.Round(float64(offset)))
		r := read(x+shift, y).R
		g := read(x, y).G
		b := read(x-shift, y).B
		a := read(x, y).A
		write(view.Color{R: r, G: g, B: b, A: a})
	case view.ShaderTint:
		write(tintColor(read(x, y), op.Strength))
	}
}

func cloneRGBA(source *image.RGBA) *image.RGBA {
	out := image.NewRGBA(source.Bounds())
	copy(out.Pix, source.Pix)
	return out
}

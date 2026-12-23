package softcanvas

import (
	"image"

	"github.com/chuccp/go-view/internal/filterpixels"
	"github.com/chuccp/go-view/view"
)

type filterFrame struct {
	parent  *image.RGBA
	bounds  view.Rect
	filters []view.Filter
}

func (c *Canvas) SupportsContentFilters() bool  { return c != nil }
func (c *Canvas) SupportsBackdropFilters() bool { return c != nil }

// BeginFilter redirects drawing into a transparent surface until EndFilter.
func (c *Canvas) BeginFilter(bounds view.Rect, filters []view.Filter) {
	if c == nil || c.image == nil || len(filters) == 0 {
		return
	}
	c.filterFrames = append(c.filterFrames, filterFrame{
		parent:  c.image,
		bounds:  bounds,
		filters: append([]view.Filter(nil), filters...),
	})
	c.image = image.NewRGBA(c.image.Bounds())
}

// EndFilter filters the isolated result and composites it over its parent.
func (c *Canvas) EndFilter() {
	if c == nil || len(c.filterFrames) == 0 {
		return
	}
	frame := c.filterFrames[len(c.filterFrames)-1]
	c.filterFrames = c.filterFrames[:len(c.filterFrames)-1]
	rendered := c.image
	c.image = frame.parent
	if rendered == nil || c.image == nil {
		return
	}
	matrix := c.deviceMatrix()
	deviceBounds := matrix.TransformRect(frame.bounds)
	applyFilters(rendered, deviceBounds, frame.filters, c.scale)
	bounds := rendered.Bounds().
		Intersect(rectToImage(scaleRect(c.state.clip, c.scale))).
		Intersect(rectToImage(deviceBounds))
	alpha := c.state.alpha
	c.state.alpha = 1
	defer func() { c.state.alpha = alpha }()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			color := rendered.RGBAAt(x, y)
			if color.A == 0 {
				continue
			}
			c.blendPixel(x, y, view.Color{
				R: color.R, G: color.G, B: color.B, A: color.A,
			})
		}
	}
}

// BackdropFilter filters pixels already present in the canvas region.
func (c *Canvas) BackdropFilter(bounds view.Rect, filters []view.Filter) {
	if c == nil || c.image == nil || len(filters) == 0 {
		return
	}
	matrix := c.deviceMatrix()
	deviceBounds := matrix.TransformRect(bounds)
	filtered := image.NewRGBA(c.image.Bounds())
	copyRGBA(filtered, c.image)
	applyFilters(filtered, deviceBounds, filters, c.scale)
	clip := rectToImage(scaleRect(c.state.clip, c.scale)).Intersect(c.image.Bounds())
	region := rectToImage(deviceBounds).Intersect(clip)
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if c.state.clipMask != nil {
				index := (y-c.image.Bounds().Min.Y)*c.image.Bounds().Dx() +
					(x - c.image.Bounds().Min.X)
				if index < 0 || index >= len(c.state.clipMask) || c.state.clipMask[index] == 0 {
					continue
				}
			}
			c.image.SetRGBA(x, y, filtered.RGBAAt(x, y))
		}
	}
}

func applyFilters(img *image.RGBA, bounds view.Rect, filters []view.Filter, scale float32) {
	filterpixels.Apply(img, rectToImage(bounds), filters, scale)
}

func copyRGBA(destination, source *image.RGBA) {
	copy(destination.Pix, source.Pix)
}

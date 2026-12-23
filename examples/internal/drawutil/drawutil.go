// Package drawutil contains small drawing helpers shared by examples.
package drawutil

import (
	"math"

	"github.com/chuccp/go-view/view"
)

// ClampByte rounds value into the uint8 range.
func ClampByte(value float64) uint8 {
	if value <= 0 {
		return 0
	}
	if value >= 255 {
		return 255
	}
	return uint8(value + 0.5)
}

// BlendCircle composites an antialiased circle over the existing pixels. It
// keeps the body silhouette opaque while rounding the inner details.
func BlendCircle(img *view.Image, cx, cy, radius float64, color view.Color) {
	size := img.Width
	for y := range size {
		for x := range size {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			coverage := radius + 0.5 - math.Hypot(dx, dy)
			if coverage <= 0 {
				continue
			}
			if coverage > 1 {
				coverage = 1
			}
			alpha := float32(coverage) * float32(color.A) / 255
			dst := img.At(x, y)
			blend := func(src, dst uint8) uint8 {
				return uint8(float32(src)*alpha + float32(dst)*(1-alpha) + 0.5)
			}
			img.Set(x, y, view.RGBA(blend(color.R, dst.R), blend(color.G, dst.G), blend(color.B, dst.B), 1))
		}
	}
}

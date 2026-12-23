//go:build windows && (amd64 || arm64)

package win32

import (
	"math"
	"unsafe"

	"github.com/chuccp/go-view/view"
)

func (c *gdiCanvas) DrawRect(r view.Rect, p view.Paint) {
	if c == nil || p.Color.A == 0 {
		return
	}
	c.ensureState()
	c.drawTransformedRoundRect(r, 0, p)
}

func (c *gdiCanvas) DrawRoundRect(r view.Rect, radius float32, p view.Paint) {
	if c == nil || p.Color.A == 0 {
		return
	}
	c.ensureState()
	c.drawTransformedRoundRect(r, radius, p)
}

func (c *gdiCanvas) drawTransformedRoundRect(r view.Rect, radius float32, p view.Paint) {
	matrix := c.state.matrix.Multiply(view.ScaleMatrix(c.scale, c.scale))
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	bounds := matrix.TransformRect(r)
	clipL, clipT, clipR, clipB := c.clipPixels()
	x0 := max(int(math.Floor(float64(bounds.Left))), clipL)
	y0 := max(int(math.Floor(float64(bounds.Top))), clipT)
	x1 := min(int(math.Ceil(float64(bounds.Right))), clipR)
	y1 := min(int(math.Ceil(float64(bounds.Bottom))), clipB)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	paint := p.Color.Alpha(c.state.alpha)
	halfStroke := p.StrokeWidth / 2
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			localX, localY := inverse.TransformPoint(float32(x)+0.5, float32(y)+0.5)
			distance := roundRectDistance(
				float64(localX), float64(localY),
				float64(r.Left), float64(r.Top), float64(r.Right), float64(r.Bottom), float64(radius),
			)
			inside := distance <= 0
			if p.StrokeWidth > 0 {
				inside = math.Abs(distance) <= float64(halfStroke)
			} else if radius > 0 {
				inside = distance <= 0
			} else {
				inside = localX >= r.Left && localY >= r.Top && localX < r.Right && localY < r.Bottom
			}
			if inside {
				c.blendPixel(x, y, paint, 1)
			}
		}
	}
}

func (c *gdiCanvas) DrawImage(img *view.Image, r view.Rect, p view.Paint) {
	if c == nil || img == nil || img.Width <= 0 || img.Height <= 0 {
		return
	}
	if len(img.Pix) < img.Width*img.Height*4 {
		return
	}
	c.ensureState()
	matrix := c.state.matrix.Multiply(view.ScaleMatrix(c.scale, c.scale))
	inverse, ok := matrix.Invert()
	if !ok {
		return
	}
	bounds := matrix.TransformRect(r)
	opacity := float32(p.Color.A) / 255
	if p.Color.A == 0 {
		opacity = 1
	}
	if opacity <= 0 {
		return
	}

	opacity *= c.state.alpha
	procGdiFlush.Call()
	clipL, clipT, clipR, clipB := c.clipPixels()
	x0 := int(math.Floor(float64(bounds.Left)))
	y0 := int(math.Floor(float64(bounds.Top)))
	x1 := int(math.Ceil(float64(bounds.Right)))
	y1 := int(math.Ceil(float64(bounds.Bottom)))
	if x0 < clipL {
		x0 = clipL
	}
	if y0 < clipT {
		y0 = clipT
	}
	if x1 > clipR {
		x1 = clipR
	}
	if y1 > clipB {
		y1 = clipB
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}

	width := float64(img.Width)
	height := float64(img.Height)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			localX, localY := inverse.TransformPoint(float32(x)+0.5, float32(y)+0.5)
			if localX < r.Left || localY < r.Top || localX >= r.Right || localY >= r.Bottom {
				continue
			}
			u := (float64(localX-r.Left)/float64(r.Right-r.Left))*width - 0.5
			v := (float64(localY-r.Top)/float64(r.Bottom-r.Top))*height - 0.5
			r0, g0, b0, a0 := sampleImageBilinear(img, u, v)
			if a0 <= 0 {
				continue
			}
			col := view.Color{R: uint8(r0 + 0.5), G: uint8(g0 + 0.5), B: uint8(b0 + 0.5), A: uint8(a0 + 0.5)}
			c.blendPixel(x, y, col, opacity)
		}
	}
}

// sampleImageBilinear returns straight-alpha RGBA at (x,y), where pixel centers
// are at integer coordinates.
func sampleImageBilinear(img *view.Image, x, y float64) (r, g, b, a float64) {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	tx := x - float64(x0)
	ty := y - float64(y0)
	px := [4]int{x0, x0 + 1, x0, x0 + 1}
	py := [4]int{y0, y0, y0 + 1, y0 + 1}
	wx := [4]float64{1 - tx, tx, 1 - tx, tx}
	wy := [4]float64{1 - ty, 1 - ty, ty, ty}
	for i := 0; i < 4; i++ {
		w := wx[i] * wy[i]
		if w == 0 {
			continue
		}
		sx := px[i]
		sy := py[i]
		if sx < 0 {
			sx = 0
		} else if sx >= img.Width {
			sx = img.Width - 1
		}
		if sy < 0 {
			sy = 0
		} else if sy >= img.Height {
			sy = img.Height - 1
		}
		j := (sy*img.Width + sx) * 4
		sa := float64(img.Pix[j+3]) * w
		r += float64(img.Pix[j]) * sa
		g += float64(img.Pix[j+1]) * sa
		b += float64(img.Pix[j+2]) * sa
		a += sa
	}
	if a <= 0 {
		return 0, 0, 0, 0
	}
	return r / a, g / a, b / a, a
}

// drawRoundedSamples rasterizes a signed-distance shape into the DIB. When
// strokeHalf is positive the band |distance| <= strokeHalf is painted.
func (c *gdiCanvas) drawRoundedSamples(dist func(x, y float64) float64, left, top, right, bottom, strokeHalf float64, _ int, col view.Color, stroke bool) {
	procGdiFlush.Call()
	clipL, clipT, clipR, clipB := c.clipPixels()
	x0 := int(math.Floor(left - 1))
	y0 := int(math.Floor(top - 1))
	x1 := int(math.Ceil(right + 1))
	y1 := int(math.Ceil(bottom + 1))
	if x0 < clipL {
		x0 = clipL
	}
	if y0 < clipT {
		y0 = clipT
	}
	if x1 > clipR {
		x1 = clipR
	}
	if y1 > clipB {
		y1 = clipB
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	const samples = 4
	const inv = 1.0 / (samples * samples)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			hits := 0
			for sy := 0; sy < samples; sy++ {
				py := float64(y) + (float64(sy)+0.5)/samples
				for sx := 0; sx < samples; sx++ {
					px := float64(x) + (float64(sx)+0.5)/samples
					d := dist(px, py)
					if stroke {
						if math.Abs(d) <= strokeHalf {
							hits++
						}
					} else if d <= 0 {
						hits++
					}
				}
			}
			if hits > 0 {
				c.blendPixel(x, y, col, float32(hits)*inv)
			}
		}
	}
}

func (c *gdiCanvas) fillRectPixels(left, top, right, bottom float64, col view.Color) {
	procGdiFlush.Call()
	clipL, clipT, clipR, clipB := c.clipPixels()
	x0 := int(math.Round(left))
	y0 := int(math.Round(top))
	x1 := int(math.Round(right))
	y1 := int(math.Round(bottom))
	if x0 < clipL {
		x0 = clipL
	}
	if y0 < clipT {
		y0 = clipT
	}
	if x1 > clipR {
		x1 = clipR
	}
	if y1 > clipB {
		y1 = clipB
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	if col.A == 255 {
		value := uint32(col.R)<<16 | uint32(col.G)<<8 | uint32(col.B)
		stride := int(c.widthPx) * 4
		for y := y0; y < y1; y++ {
			row := (*[1 << 30]uint32)(c.bits)[y*int(c.widthPx)*4/4 : y*int(c.widthPx)*4/4+int(c.widthPx)]
			_ = stride
			for x := x0; x < x1; x++ {
				row[x] = value
			}
		}
		return
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c.blendPixel(x, y, col, 1)
		}
	}
}

func (c *gdiCanvas) clipPixels() (int, int, int, int) {
	clip := c.state.clip
	x0 := int(math.Floor(float64(clip.Left * c.scale)))
	y0 := int(math.Floor(float64(clip.Top * c.scale)))
	x1 := int(math.Ceil(float64(clip.Right * c.scale)))
	y1 := int(math.Ceil(float64(clip.Bottom * c.scale)))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > int(c.widthPx) {
		x1 = int(c.widthPx)
	}
	if y1 > int(c.heightPx) {
		y1 = int(c.heightPx)
	}
	if x1 < x0 {
		x1 = x0
	}
	if y1 < y0 {
		y1 = y0
	}
	return x0, y0, x1, y1
}

func (c *gdiCanvas) blendPixel(x, y int, col view.Color, coverage float32) {
	if x < 0 || y < 0 || x >= int(c.widthPx) || y >= int(c.heightPx) {
		return
	}
	alpha := float32(col.A) / 255 * coverage
	if alpha <= 0 {
		return
	}
	ptr := (*uint32)(unsafe.Pointer(uintptr(c.bits) + uintptr((y*int(c.widthPx)+x)*4)))
	if alpha >= 1 {
		*ptr = uint32(col.R)<<16 | uint32(col.G)<<8 | uint32(col.B)
		return
	}
	dst := *ptr
	dr := float32((dst >> 16) & 0xff)
	dg := float32((dst >> 8) & 0xff)
	db := float32(dst & 0xff)
	r := uint32(float32(col.R)*alpha + dr*(1-alpha) + 0.5)
	g := uint32(float32(col.G)*alpha + dg*(1-alpha) + 0.5)
	b := uint32(float32(col.B)*alpha + db*(1-alpha) + 0.5)
	*ptr = r<<16 | g<<8 | b
}

package view

// RoundedRectRadiiCanvas is an optional accelerated path for rectangular
// fills and clips with independent elliptical corners.
type RoundedRectRadiiCanvas interface {
	DrawRoundRectRadii(rect Rect, radii CornerRadii, paint Paint)
	ClipRoundRectRadii(rect Rect, radii CornerRadii)
}

// NormalizeCornerRadii clamps each corner to half the available box and scales
// adjacent radii down when their sum exceeds a side.
func NormalizeCornerRadii(bounds Rect, radii CornerRadii) CornerRadii {
	width, height := max(bounds.Width(), 0), max(bounds.Height(), 0)
	radii.TopLeftX = clampFloat(radii.TopLeftX, 0, width/2)
	radii.TopLeftY = clampFloat(radii.TopLeftY, 0, height/2)
	radii.TopRightX = clampFloat(radii.TopRightX, 0, width/2)
	radii.TopRightY = clampFloat(radii.TopRightY, 0, height/2)
	radii.BottomRightX = clampFloat(radii.BottomRightX, 0, width/2)
	radii.BottomRightY = clampFloat(radii.BottomRightY, 0, height/2)
	radii.BottomLeftX = clampFloat(radii.BottomLeftX, 0, width/2)
	radii.BottomLeftY = clampFloat(radii.BottomLeftY, 0, height/2)
	if sum := radii.TopLeftX + radii.TopRightX; sum > width && sum > 0 {
		factor := width / sum
		radii.TopLeftX *= factor
		radii.TopRightX *= factor
	}
	if sum := radii.BottomLeftX + radii.BottomRightX; sum > width && sum > 0 {
		factor := width / sum
		radii.BottomLeftX *= factor
		radii.BottomRightX *= factor
	}
	if sum := radii.TopLeftY + radii.BottomLeftY; sum > height && sum > 0 {
		factor := height / sum
		radii.TopLeftY *= factor
		radii.BottomLeftY *= factor
	}
	if sum := radii.TopRightY + radii.BottomRightY; sum > height && sum > 0 {
		factor := height / sum
		radii.TopRightY *= factor
		radii.BottomRightY *= factor
	}
	return radii
}

// RoundedRectRadiiPath builds a cubic path with independent elliptical corners.
func RoundedRectRadiiPath(bounds Rect, radii CornerRadii) *Path {
	radii = NormalizeCornerRadii(bounds, radii)
	const control = float32(0.5522848)
	path := NewPath()
	path.MoveTo(bounds.Left+radii.TopLeftX, bounds.Top)
	path.LineTo(bounds.Right-radii.TopRightX, bounds.Top)
	path.CubicTo(
		bounds.Right-radii.TopRightX*(1-control), bounds.Top,
		bounds.Right, bounds.Top+radii.TopRightY*(1-control),
		bounds.Right, bounds.Top+radii.TopRightY,
	)
	path.LineTo(bounds.Right, bounds.Bottom-radii.BottomRightY)
	path.CubicTo(
		bounds.Right, bounds.Bottom-radii.BottomRightY*(1-control),
		bounds.Right-radii.BottomRightX*(1-control), bounds.Bottom,
		bounds.Right-radii.BottomRightX, bounds.Bottom,
	)
	path.LineTo(bounds.Left+radii.BottomLeftX, bounds.Bottom)
	path.CubicTo(
		bounds.Left+radii.BottomLeftX*(1-control), bounds.Bottom,
		bounds.Left, bounds.Bottom-radii.BottomLeftY*(1-control),
		bounds.Left, bounds.Bottom-radii.BottomLeftY,
	)
	path.LineTo(bounds.Left, bounds.Top+radii.TopLeftY)
	path.CubicTo(
		bounds.Left, bounds.Top+radii.TopLeftY*(1-control),
		bounds.Left+radii.TopLeftX*(1-control), bounds.Top,
		bounds.Left+radii.TopLeftX, bounds.Top,
	)
	path.Close()
	return path
}

// DrawRoundRectRadii fills or strokes a rectangle with independent corner
// radii, using a native canvas extension when present and a retained path
// fallback otherwise.
func DrawRoundRectRadii(c Canvas, bounds Rect, radii CornerRadii, paint Paint) {
	if c == nil || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	if native, ok := c.(RoundedRectRadiiCanvas); ok {
		native.DrawRoundRectRadii(bounds, radii, paint)
		return
	}
	path := RoundedRectRadiiPath(bounds, radii)
	if paint.StrokeWidth > 0 {
		StrokePath(c, path, paint)
	} else {
		FillPath(c, path, paint)
	}
}

// RoundedRectContainsPoint reports whether a point is inside a rounded box.
// It uses the same normalized corner geometry as painting and clipping.
func RoundedRectContainsPoint(bounds Rect, radii CornerRadii, x, y float32) bool {
	if x < bounds.Left || x >= bounds.Right || y < bounds.Top || y >= bounds.Bottom {
		return false
	}
	radii = NormalizeCornerRadii(bounds, radii)
	var rx, ry, cx, cy float32
	switch {
	case x < bounds.Left+radii.TopLeftX && y < bounds.Top+radii.TopLeftY:
		rx, ry = radii.TopLeftX, radii.TopLeftY
		cx, cy = bounds.Left+rx, bounds.Top+ry
	case x >= bounds.Right-radii.TopRightX && y < bounds.Top+radii.TopRightY:
		rx, ry = radii.TopRightX, radii.TopRightY
		cx, cy = bounds.Right-rx, bounds.Top+ry
	case x >= bounds.Right-radii.BottomRightX && y >= bounds.Bottom-radii.BottomRightY:
		rx, ry = radii.BottomRightX, radii.BottomRightY
		cx, cy = bounds.Right-rx, bounds.Bottom-ry
	case x < bounds.Left+radii.BottomLeftX && y >= bounds.Bottom-radii.BottomLeftY:
		rx, ry = radii.BottomLeftX, radii.BottomLeftY
		cx, cy = bounds.Left+rx, bounds.Bottom-ry
	default:
		return true
	}
	if rx <= 0 || ry <= 0 {
		return true
	}
	nx := (x - cx) / rx
	ny := (y - cy) / ry
	return nx*nx+ny*ny <= 1.0001
}

// ClipRoundRectRadii applies an independent-radius rounded clip. Renderers
// without clip-path support conservatively clip to the rectangle bounds.
func ClipRoundRectRadii(c Canvas, bounds Rect, radii CornerRadii) {
	if c == nil {
		return
	}
	if native, ok := c.(RoundedRectRadiiCanvas); ok {
		native.ClipRoundRectRadii(bounds, radii)
		return
	}
	c.ClipRoundRect(bounds, maxRadius(radii))
}

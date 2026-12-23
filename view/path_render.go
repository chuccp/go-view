package view

import (
	"cmp"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"

	"golang.org/x/image/vector"
)

// FillPath fills path with paint. Canvas implementations that implement
// PathCanvas draw natively; others rasterize in software and draw an image.
func FillPath(c Canvas, path *Path, paint Paint) {
	FillPathScaled(c, path, paint, 1)
}

// FillPathScaled is FillPath with a device-pixel scale for the software
// rasterizer. Native path canvases ignore scale.
func FillPathScaled(c Canvas, path *Path, paint Paint, scale float32) {
	if c == nil || path.IsEmpty() {
		return
	}
	if native, ok := c.(PathCanvas); ok {
		native.FillPath(path, paint)
		return
	}
	drawPathSoftware(c, path, paint, false, scale)
}

// StrokePath strokes path using paint.StrokeWidth, LineCap and LineJoin.
func StrokePath(c Canvas, path *Path, paint Paint) {
	StrokePathScaled(c, path, paint, 1)
}

// StrokePathScaled is StrokePath with a device-pixel scale for the software
// rasterizer. Native path canvases ignore scale.
func StrokePathScaled(c Canvas, path *Path, paint Paint, scale float32) {
	if c == nil || path.IsEmpty() {
		return
	}
	if native, ok := c.(PathCanvas); ok {
		native.StrokePath(path, paint)
		return
	}
	drawPathSoftware(c, path, paint, true, scale)
}

// DrawLinearGradient fills rect with a linear gradient.
func DrawLinearGradient(c Canvas, rect Rect, gradient *LinearGradient) {
	DrawLinearGradientScaled(c, rect, gradient, 1)
}

// DrawLinearGradientScaled is DrawLinearGradient with a device-pixel scale for
// the software rasterizer. Native gradient canvases ignore scale.
func DrawLinearGradientScaled(c Canvas, rect Rect, gradient *LinearGradient, scale float32) {
	if c == nil || gradient == nil || rect.Width() <= 0 || rect.Height() <= 0 {
		return
	}
	if native, ok := c.(GradientCanvas); ok {
		native.DrawLinearGradient(rect, gradient, 1)
		return
	}
	width, height, useScale := rasterSize(rect, scale)
	if width <= 0 || height <= 0 {
		return
	}
	source := gradientImage(width, height, rect, useScale, gradient)
	img := NewImageFromRGBA(width, height, source.Pix)
	if img != nil {
		c.DrawImage(img, rect, Paint{})
	}
}

func drawPathSoftware(c Canvas, path *Path, paint Paint, stroke bool, scale float32) {
	bounds, ok := path.Bounds()
	if !ok {
		return
	}
	width := float32(1)
	if stroke {
		width = paint.StrokeWidth
		if width <= 0 {
			width = 1
		}
		bounds = bounds.Inflate(width/2 + 1)
	}
	imageWidth, imageHeight, useScale := rasterSize(bounds, scale)
	if imageWidth <= 0 || imageHeight <= 0 {
		return
	}
	dst := image.NewNRGBA(image.Rect(0, 0, imageWidth, imageHeight))
	var rasterizer vector.Rasterizer
	rasterizer.Reset(imageWidth, imageHeight)
	rasterizer.DrawOp = draw.Over

	transform := func(point Point) (float32, float32) {
		return (point.X - bounds.Left) * useScale, (point.Y - bounds.Top) * useScale
	}
	if stroke {
		addStrokeOutline(&rasterizer, path, width, paint.LineCap, paint.LineJoin, useScale, transform)
	} else {
		addFillPath(&rasterizer, path, transform)
	}

	var source image.Image
	if paint.Gradient != nil {
		source = gradientImage(imageWidth, imageHeight, bounds, useScale, paint.Gradient)
	} else {
		if paint.Color.A == 0 {
			return
		}
		source = image.NewUniform(color.NRGBA{
			R: paint.Color.R, G: paint.Color.G, B: paint.Color.B, A: paint.Color.A,
		})
	}
	rasterizer.Draw(dst, dst.Bounds(), source, image.Point{})
	img := NewImageFromRGBA(imageWidth, imageHeight, dst.Pix)
	if img != nil {
		c.DrawImage(img, bounds, Paint{})
	}
}

// rasterSize converts a DIP rectangle to pixel dimensions, capping very large
// software rasters.
func rasterSize(bounds Rect, scale float32) (width, height int, useScale float32) {
	if scale <= 0 {
		scale = 1
	}
	const maxSide = 4096
	const maxPixels = 8 * 1024 * 1024
	width = int(math.Ceil(float64(bounds.Width() * scale)))
	height = int(math.Ceil(float64(bounds.Height() * scale)))
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	factor := float32(1)
	if width > maxSide {
		factor = min(factor, float32(maxSide)/float32(width))
	}
	if height > maxSide {
		factor = min(factor, float32(maxSide)/float32(height))
	}
	if width*height > maxPixels {
		factor = min(factor, float32(math.Sqrt(float64(maxPixels)/float64(width*height))))
	}
	if factor < 1 {
		scale *= factor
		width = int(math.Ceil(float64(bounds.Width() * scale)))
		height = int(math.Ceil(float64(bounds.Height() * scale)))
		if width < 1 {
			width = 1
		}
		if height < 1 {
			height = 1
		}
	}
	return width, height, scale
}

func addFillPath(rasterizer *vector.Rasterizer, path *Path, transform func(Point) (float32, float32)) {
	started := false
	for _, segment := range path.Segments() {
		switch segment.Op {
		case PathMoveTo:
			x, y := transform(segment.Points[0])
			rasterizer.MoveTo(x, y)
			started = true
		case PathLineTo:
			if !started {
				rasterizer.MoveTo(0, 0)
				started = true
			}
			x, y := transform(segment.Points[0])
			rasterizer.LineTo(x, y)
		case PathQuadTo:
			cx, cy := transform(segment.Points[0])
			x, y := transform(segment.Points[1])
			rasterizer.QuadTo(cx, cy, x, y)
		case PathCubicTo:
			c1x, c1y := transform(segment.Points[0])
			c2x, c2y := transform(segment.Points[1])
			x, y := transform(segment.Points[2])
			rasterizer.CubeTo(c1x, c1y, c2x, c2y, x, y)
		case PathClose:
			rasterizer.ClosePath()
		}
	}
}

type flatContour struct {
	points []Point
	closed bool
}

func flattenPath(path *Path, tolerance float32) []flatContour {
	if path == nil || tolerance <= 0 {
		tolerance = 0.25
	}
	var contours []flatContour
	var current flatContour
	pen := Point{}
	start := Point{}
	flush := func() {
		if len(current.points) > 0 {
			contours = append(contours, current)
		}
		current = flatContour{}
	}
	appendPoint := func(point Point) {
		if len(current.points) == 0 {
			current.points = append(current.points, point)
			return
		}
		last := current.points[len(current.points)-1]
		if absf(last.X-point.X) > 0.001 || absf(last.Y-point.Y) > 0.001 {
			current.points = append(current.points, point)
		}
	}
	for _, segment := range path.Segments() {
		switch segment.Op {
		case PathMoveTo:
			flush()
			pen = segment.Points[0]
			start = pen
			appendPoint(pen)
		case PathLineTo:
			pen = segment.Points[0]
			appendPoint(pen)
		case PathQuadTo:
			control := segment.Points[0]
			end := segment.Points[1]
			flattenQuad(&current.points, pen, control, end, tolerance, 0)
			pen = end
		case PathCubicTo:
			c1 := segment.Points[0]
			c2 := segment.Points[1]
			end := segment.Points[2]
			flattenCubic(&current.points, pen, c1, c2, end, tolerance, 0)
			pen = end
		case PathClose:
			current.closed = true
			if len(current.points) > 0 && !pointsEqual(current.points[len(current.points)-1], start) {
				appendPoint(start)
			}
			pen = start
		}
	}
	flush()
	return contours
}

func flattenQuad(out *[]Point, p0, p1, p2 Point, tolerance float32, depth int) {
	if depth >= 16 || quadFlatness(p0, p1, p2) <= tolerance {
		appendFlat(out, p2)
		return
	}
	mid := func(a, b Point) Point { return Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2} }
	a := mid(p0, p1)
	b := mid(p1, p2)
	c := mid(a, b)
	flattenQuad(out, p0, a, c, tolerance, depth+1)
	flattenQuad(out, c, b, p2, tolerance, depth+1)
}

func flattenCubic(out *[]Point, p0, p1, p2, p3 Point, tolerance float32, depth int) {
	if depth >= 16 || cubicFlatness(p0, p1, p2, p3) <= tolerance {
		appendFlat(out, p3)
		return
	}
	mid := func(a, b Point) Point { return Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2} }
	a := mid(p0, p1)
	b := mid(p1, p2)
	c := mid(p2, p3)
	d := mid(a, b)
	e := mid(b, c)
	f := mid(d, e)
	flattenCubic(out, p0, a, d, f, tolerance, depth+1)
	flattenCubic(out, f, e, c, p3, tolerance, depth+1)
}

func appendFlat(out *[]Point, point Point) {
	if len(*out) == 0 {
		*out = append(*out, point)
		return
	}
	last := (*out)[len(*out)-1]
	if absf(last.X-point.X) > 0.001 || absf(last.Y-point.Y) > 0.001 {
		*out = append(*out, point)
	}
}

func quadFlatness(p0, p1, p2 Point) float32 {
	return pointLineDistance(p1, p0, p2)
}

func cubicFlatness(p0, p1, p2, p3 Point) float32 {
	return max(pointLineDistance(p1, p0, p3), pointLineDistance(p2, p0, p3))
}

func pointLineDistance(point, a, b Point) float32 {
	dx, dy := b.X-a.X, b.Y-a.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 0.0001 {
		return float32(math.Hypot(float64(point.X-a.X), float64(point.Y-a.Y)))
	}
	return absf(dx*(a.Y-point.Y)-(a.X-point.X)*dy) / length
}

func pointsEqual(a, b Point) bool {
	return absf(a.X-b.X) < 0.001 && absf(a.Y-b.Y) < 0.001
}

func addStrokeOutline(
	rasterizer *vector.Rasterizer,
	path *Path,
	width float32,
	lineCap LineCap,
	lineJoin LineJoin,
	scale float32,
	transform func(Point) (float32, float32),
) {
	half := width / 2
	contours := flattenPath(path, max(0.25/scale, 0.1))
	for _, contour := range contours {
		points := contour.points
		if len(points) == 1 {
			addCirclePolygon(rasterizer, points[0], half, transform)
			continue
		}
		for i := 0; i+1 < len(points); i++ {
			addThickSegment(rasterizer, points[i], points[i+1], half, transform)
		}
		if contour.closed && len(points) > 1 {
			addThickSegment(rasterizer, points[len(points)-1], points[0], half, transform)
		}
		if lineCap == LineCapSquare && !contour.closed {
			addSquareCap(rasterizer, points[len(points)-1], points[len(points)-2], half, transform)
			addSquareCap(rasterizer, points[0], points[1], half, transform)
		}
		if lineCap == LineCapRound {
			if !contour.closed {
				addCirclePolygon(rasterizer, points[0], half, transform)
				addCirclePolygon(rasterizer, points[len(points)-1], half, transform)
			}
		}
		// Round joins (and a round approximation for miter/bevel) fill the
		// wedge between adjacent thick segments.
		_ = lineJoin
		for i := 1; i+1 < len(points); i++ {
			addCirclePolygon(rasterizer, points[i], half, transform)
		}
		if contour.closed {
			addCirclePolygon(rasterizer, points[0], half, transform)
			addCirclePolygon(rasterizer, points[len(points)-1], half, transform)
		}
	}
}

func addThickSegment(rasterizer *vector.Rasterizer, a, b Point, half float32, transform func(Point) (float32, float32)) {
	dx, dy := b.X-a.X, b.Y-a.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 0.0001 {
		return
	}
	nx, ny := -dy/length*half, dx/length*half
	p0 := Point{X: a.X + nx, Y: a.Y + ny}
	p1 := Point{X: b.X + nx, Y: b.Y + ny}
	p2 := Point{X: b.X - nx, Y: b.Y - ny}
	p3 := Point{X: a.X - nx, Y: a.Y - ny}
	addPolygon(rasterizer, []Point{p0, p1, p2, p3}, transform)
}

func addSquareCap(rasterizer *vector.Rasterizer, end, previous Point, half float32, transform func(Point) (float32, float32)) {
	dx, dy := end.X-previous.X, end.Y-previous.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 0.0001 {
		return
	}
	dx, dy = dx/length*half, dy/length*half
	nx, ny := -dy, dx
	p0 := Point{X: end.X + nx, Y: end.Y + ny}
	p1 := Point{X: end.X + nx + dx, Y: end.Y + ny + dy}
	p2 := Point{X: end.X - nx + dx, Y: end.Y - ny + dy}
	p3 := Point{X: end.X - nx, Y: end.Y - ny}
	addPolygon(rasterizer, []Point{p0, p1, p2, p3}, transform)
}

func addCirclePolygon(rasterizer *vector.Rasterizer, center Point, radius float32, transform func(Point) (float32, float32)) {
	const steps = 16
	points := make([]Point, 0, steps)
	for i := 0; i < steps; i++ {
		angle := float64(i) * 2 * math.Pi / steps
		points = append(points, Point{
			X: center.X + radius*float32(math.Cos(angle)),
			Y: center.Y + radius*float32(math.Sin(angle)),
		})
	}
	addPolygon(rasterizer, points, transform)
}

func addPolygon(rasterizer *vector.Rasterizer, points []Point, transform func(Point) (float32, float32)) {
	if len(points) < 3 {
		return
	}
	x, y := transform(points[0])
	rasterizer.MoveTo(x, y)
	for _, point := range points[1:] {
		x, y = transform(point)
		rasterizer.LineTo(x, y)
	}
	rasterizer.ClosePath()
}

// gradientImage renders a gradient over bounds into a straight-alpha image.
func gradientImage(width, height int, bounds Rect, scale float32, gradient *LinearGradient) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	stops := append([]GradientStop(nil), gradient.Stops...)
	slices.SortStableFunc(stops, func(a, b GradientStop) int { return cmp.Compare(a.Offset, b.Offset) })
	if len(stops) == 0 {
		return dst
	}
	for i := range stops {
		stops[i].Offset = clampFloat(stops[i].Offset, 0, 1)
	}
	dx := gradient.To.X - gradient.From.X
	dy := gradient.To.Y - gradient.From.Y
	lengthSquared := dx*dx + dy*dy
	for y := 0; y < height; y++ {
		dipY := bounds.Top + (float32(y)+0.5)/scale
		for x := 0; x < width; x++ {
			dipX := bounds.Left + (float32(x)+0.5)/scale
			t := float32(0)
			if lengthSquared > 0.000001 {
				t = ((dipX-gradient.From.X)*dx + (dipY-gradient.From.Y)*dy) / lengthSquared
			}
			c := sampleStops(stops, t)
			offset := y*dst.Stride + x*4
			dst.Pix[offset] = c.R
			dst.Pix[offset+1] = c.G
			dst.Pix[offset+2] = c.B
			dst.Pix[offset+3] = c.A
		}
	}
	return dst
}

func sampleStops(stops []GradientStop, t float32) Color {
	if len(stops) == 0 {
		return Transparent
	}
	t = clampFloat(t, 0, 1)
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
		return lerpColor(stops[i-1].Color, stops[i].Color, local)
	}
	return stops[len(stops)-1].Color
}

func lerpColor(a, b Color, t float32) Color {
	lerp := func(x, y uint8) uint8 {
		return uint8(clampFloat(float32(x)+(float32(y)-float32(x))*t, 0, 255))
	}
	return Color{R: lerp(a.R, b.R), G: lerp(a.G, b.G), B: lerp(a.B, b.B), A: lerp(a.A, b.A)}
}

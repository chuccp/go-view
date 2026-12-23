// Package tessellate converts vector paths into triangles for GPU backends.
//
// Fill uses a horizontal trapezoid sweep with nonzero winding. It handles
// multiple contours, holes, curves and self-intersections without requiring
// polygon ear clipping. Stroke expands flattened contours into thick segments,
// joins and caps. Overlapping stroke geometry is intentional: GPU path passes
// render into a transparent layer without blending, so each sample keeps one
// color instead of accumulating alpha.
package tessellate

import (
	"cmp"
	"math"
	"slices"

	"github.com/chuccp/go-view/internal/util"
	"github.com/chuccp/go-view/view"
)

// Triangle is one clockwise-or-counterclockwise triangle in path coordinates.
type Triangle [3]view.Point

// MaxTriangles bounds one path's tessellation. Callers fall back to software
// rasterization when a path exceeds it.
const MaxTriangles = 200_000

const (
	flattenTolerance = 0.2
	fillBandHeight   = 8.0
	geometryEpsilon  = 0.0001
	miterLimit       = 10.0
	roundSteps       = 16
)

type contour struct {
	points []view.Point
	closed bool
}

type edge struct {
	x0, y0 float32
	x1, y1 float32
	dir    int32
}

type intersection struct {
	x0, x1 float32
	dir    int32
}

type fillBand struct {
	top, bottom float32
}

// Fill tessellates path using the nonzero winding rule.
func Fill(path *view.Path) []Triangle {
	contours := flattenPath(path)
	if len(contours) == 0 {
		return nil
	}
	edges, ys := buildFillEdges(contours)
	if len(edges) == 0 {
		return nil
	}
	bands := buildFillBands(uniqueSorted(ys))
	if len(bands) == 0 {
		return nil
	}
	triangles := make([]Triangle, 0, len(bands)*4)
	active := make([]intersection, 0, len(edges))
	for _, band := range bands {
		active = active[:0]
		for _, e := range edges {
			if e.y1 <= band.top+geometryEpsilon || e.y0 >= band.bottom-geometryEpsilon {
				continue
			}
			active = append(active, intersection{
				x0:  edgeXAt(e, band.top),
				x1:  edgeXAt(e, band.bottom),
				dir: e.dir,
			})
		}
		if len(active) < 2 {
			continue
		}
		var ok bool
		triangles, ok = appendFillBand(triangles, active, band)
		if !ok {
			return nil
		}
	}
	return triangles
}

func buildFillEdges(contours []contour) ([]edge, []float32) {
	edges := make([]edge, 0, 64)
	ys := make([]float32, 0, 64)
	for _, contour := range contours {
		points := contour.points
		if len(points) < 3 {
			continue
		}
		for i := range points {
			a := points[i]
			b := points[(i+1)%len(points)]
			if util.Abs(a.Y-b.Y) <= geometryEpsilon {
				continue
			}
			e := edge{}
			if a.Y < b.Y {
				e.x0, e.y0, e.x1, e.y1, e.dir = a.X, a.Y, b.X, b.Y, 1
			} else {
				e.x0, e.y0, e.x1, e.y1, e.dir = b.X, b.Y, a.X, a.Y, -1
			}
			edges = append(edges, e)
			ys = append(ys, e.y0, e.y1)
		}
	}
	return edges, ys
}

func buildFillBands(ys []float32) []fillBand {
	bands := make([]fillBand, 0, len(ys))
	for i := 0; i+1 < len(ys); i++ {
		low, high := ys[i], ys[i+1]
		if high-low <= geometryEpsilon {
			continue
		}
		steps := int(math.Ceil(float64(high-low) / fillBandHeight))
		if steps < 1 {
			steps = 1
		}
		for step := 0; step < steps; step++ {
			top := low + (high-low)*float32(step)/float32(steps)
			bottom := low + (high-low)*float32(step+1)/float32(steps)
			if bottom-top > geometryEpsilon {
				bands = append(bands, fillBand{top: top, bottom: bottom})
			}
		}
	}
	return bands
}

func appendFillBand(triangles []Triangle, active []intersection, band fillBand) ([]Triangle, bool) {
	slices.SortStableFunc(active, func(a, b intersection) int {
		return cmp.Compare(a.x0+a.x1, b.x0+b.x1)
	})
	winding := int32(0)
	start := -1
	for i, item := range active {
		winding += item.dir
		if winding != 0 && start < 0 {
			start = i
			continue
		}
		if winding == 0 && start >= 0 {
			triangles = appendTrapezoid(triangles, active[start], item, band.top, band.bottom)
			if len(triangles) > MaxTriangles {
				return nil, false
			}
			start = -1
		}
	}
	if start >= 0 && start+1 < len(active) {
		triangles = appendTrapezoid(triangles, active[start], active[len(active)-1], band.top, band.bottom)
		if len(triangles) > MaxTriangles {
			return nil, false
		}
	}
	return triangles, true
}

// Stroke tessellates a stroked path.
func Stroke(path *view.Path, width float32, cap view.LineCap, join view.LineJoin) []Triangle {
	if width <= 0 {
		width = 1
	}
	contours := flattenPath(path)
	if len(contours) == 0 {
		return nil
	}
	half := width / 2
	triangles := make([]Triangle, 0, 128)
	for _, contour := range contours {
		points := contour.points
		if len(points) == 0 {
			continue
		}
		if len(points) == 1 {
			if cap == view.LineCapRound {
				triangles = appendCircle(triangles, points[0], half)
			}
			continue
		}
		n := len(points)
		closed := contour.closed
		segments := n - 1
		if closed {
			segments = n
		}
		for i := 0; i < segments; i++ {
			triangles = appendSegment(triangles, points[i], points[(i+1)%n], half)
			if len(triangles) > MaxTriangles {
				return nil
			}
		}
		if closed {
			triangles = appendJoin(triangles, points[n-1], points[0], points[1], half, join)
			for i := 1; i < n; i++ {
				triangles = appendJoin(triangles, points[i-1], points[i], points[(i+1)%n], half, join)
			}
		} else {
			for i := 1; i < n-1; i++ {
				triangles = appendJoin(triangles, points[i-1], points[i], points[i+1], half, join)
			}
			switch cap {
			case view.LineCapRound:
				triangles = appendCircle(triangles, points[0], half)
				triangles = appendCircle(triangles, points[n-1], half)
			case view.LineCapSquare:
				triangles = appendSquareCap(triangles, points[0], points[1], half)
				triangles = appendSquareCap(triangles, points[n-1], points[n-2], half)
			}
		}
		if len(triangles) > MaxTriangles {
			return nil
		}
	}
	return triangles
}

func appendTrapezoid(out []Triangle, left, right intersection, top, bottom float32) []Triangle {
	if util.Abs(right.x0-left.x0) <= geometryEpsilon && util.Abs(right.x1-left.x1) <= geometryEpsilon {
		return out
	}
	lt := view.Point{X: left.x0, Y: top}
	rt := view.Point{X: right.x0, Y: top}
	rb := view.Point{X: right.x1, Y: bottom}
	lb := view.Point{X: left.x1, Y: bottom}
	out = append(out, Triangle{lt, rt, rb}, Triangle{lt, rb, lb})
	return out
}

func edgeXAt(e edge, y float32) float32 {
	span := e.y1 - e.y0
	if util.Abs(span) <= geometryEpsilon {
		return e.x0
	}
	return e.x0 + (y-e.y0)*(e.x1-e.x0)/span
}

func appendSegment(out []Triangle, a, b view.Point, half float32) []Triangle {
	dx, dy := b.X-a.X, b.Y-a.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length <= geometryEpsilon {
		return out
	}
	nx, ny := -dy/length*half, dx/length*half
	p0 := view.Point{X: a.X + nx, Y: a.Y + ny}
	p1 := view.Point{X: b.X + nx, Y: b.Y + ny}
	p2 := view.Point{X: b.X - nx, Y: b.Y - ny}
	p3 := view.Point{X: a.X - nx, Y: a.Y - ny}
	return append(out, Triangle{p0, p1, p2}, Triangle{p0, p2, p3})
}

func appendJoin(out []Triangle, prev, current, next view.Point, half float32, join view.LineJoin) []Triangle {
	d0, ok0 := normalize(current.X-prev.X, current.Y-prev.Y)
	d1, ok1 := normalize(next.X-current.X, next.Y-current.Y)
	if !ok0 || !ok1 {
		return out
	}
	n0x, n0y := -d0.Y*half, d0.X*half
	n1x, n1y := -d1.Y*half, d1.X*half
	switch join {
	case view.LineJoinRound:
		return appendCircle(out, current, half)
	case view.LineJoinMiter:
		cross := d0.X*d1.Y - d0.Y*d1.X
		if util.Abs(cross) <= geometryEpsilon {
			return out
		}
		out = appendMiter(out, current, d0, d1, n0x, n0y, n1x, n1y, half, 1)
		out = appendMiter(out, current, d0, d1, n0x, n0y, n1x, n1y, half, -1)
		return out
	default:
		p0 := view.Point{X: current.X + n0x, Y: current.Y + n0y}
		p1 := view.Point{X: current.X + n1x, Y: current.Y + n1y}
		out = append(out, Triangle{current, p0, p1})
		q0 := view.Point{X: current.X - n0x, Y: current.Y - n0y}
		q1 := view.Point{X: current.X - n1x, Y: current.Y - n1y}
		out = append(out, Triangle{current, q0, q1})
		return out
	}
}

func appendMiter(
	out []Triangle,
	current, d0, d1 view.Point,
	n0x, n0y, n1x, n1y, half float32,
	side float32,
) []Triangle {
	p0 := view.Point{X: current.X + n0x*side, Y: current.Y + n0y*side}
	p1 := view.Point{X: current.X + n1x*side, Y: current.Y + n1y*side}
	cross := d0.X*d1.Y - d0.Y*d1.X
	dx, dy := p1.X-p0.X, p1.Y-p0.Y
	t := (dx*d1.Y - dy*d1.X) / cross
	miter := view.Point{X: p0.X + d0.X*t, Y: p0.Y + d0.Y*t}
	mx, my := miter.X-current.X, miter.Y-current.Y
	if mx*mx+my*my > (miterLimit*half)*(miterLimit*half) {
		return append(out, Triangle{current, p0, p1})
	}
	return append(out, Triangle{p0, miter, p1})
}

func appendSquareCap(out []Triangle, end, adjacent view.Point, half float32) []Triangle {
	dx, dy := end.X-adjacent.X, end.Y-adjacent.Y
	d, ok := normalize(dx, dy)
	if !ok {
		return out
	}
	nx, ny := -d.Y*half, d.X*half
	ex, ey := end.X+d.X*half, end.Y+d.Y*half
	p0 := view.Point{X: end.X + nx, Y: end.Y + ny}
	p1 := view.Point{X: ex + nx, Y: ey + ny}
	p2 := view.Point{X: ex - nx, Y: ey - ny}
	p3 := view.Point{X: end.X - nx, Y: end.Y - ny}
	return append(out, Triangle{p0, p1, p2}, Triangle{p0, p2, p3})
}

func appendCircle(out []Triangle, center view.Point, radius float32) []Triangle {
	if radius <= geometryEpsilon {
		return out
	}
	points := make([]view.Point, roundSteps)
	for i := range points {
		angle := 2 * math.Pi * float64(i) / roundSteps
		points[i] = view.Point{
			X: center.X + radius*float32(math.Cos(angle)),
			Y: center.Y + radius*float32(math.Sin(angle)),
		}
	}
	for i := range points {
		next := points[(i+1)%len(points)]
		out = append(out, Triangle{center, points[i], next})
	}
	return out
}

func normalize(x, y float32) (view.Point, bool) {
	length := float32(math.Hypot(float64(x), float64(y)))
	if length <= geometryEpsilon {
		return view.Point{}, false
	}
	return view.Point{X: x / length, Y: y / length}, true
}

func flattenPath(path *view.Path) []contour {
	if path == nil || path.IsEmpty() {
		return nil
	}
	builder := pathBuilder{}
	for _, segment := range path.Segments() {
		switch segment.Op {
		case view.PathMoveTo:
			p := segment.Points[0]
			builder.moveTo(p.X, p.Y)
		case view.PathLineTo:
			p := segment.Points[0]
			builder.lineTo(p.X, p.Y)
		case view.PathQuadTo:
			c, p := segment.Points[0], segment.Points[1]
			builder.quadTo(c.X, c.Y, p.X, p.Y)
		case view.PathCubicTo:
			c1, c2, p := segment.Points[0], segment.Points[1], segment.Points[2]
			builder.cubicTo(c1.X, c1.Y, c2.X, c2.Y, p.X, p.Y)
		case view.PathClose:
			builder.close()
		}
	}
	builder.flush()
	for i := range builder.contours {
		contour := &builder.contours[i]
		if contour.closed && len(contour.points) > 1 &&
			pointsEqual(contour.points[0], contour.points[len(contour.points)-1]) {
			contour.points = contour.points[:len(contour.points)-1]
		}
	}
	return builder.contours
}

type pathBuilder struct {
	contours []contour
	current  contour
	pen      view.Point
	start    view.Point
	has      bool
}

func (b *pathBuilder) moveTo(x, y float32) {
	b.flush()
	b.pen = view.Point{X: x, Y: y}
	b.start = b.pen
	b.current = contour{points: []view.Point{b.pen}}
	b.has = true
}

func (b *pathBuilder) lineTo(x, y float32) {
	if !b.has {
		b.moveTo(x, y)
		return
	}
	b.ensureOpen()
	b.pen = view.Point{X: x, Y: y}
	b.appendPoint(b.pen)
}

func (b *pathBuilder) quadTo(cx, cy, x, y float32) {
	if !b.has {
		b.moveTo(cx, cy)
	}
	b.ensureOpen()
	control := view.Point{X: cx, Y: cy}
	end := view.Point{X: x, Y: y}
	b.flattenQuad(b.pen, control, end, 0)
	b.pen = end
}

func (b *pathBuilder) cubicTo(c1x, c1y, c2x, c2y, x, y float32) {
	if !b.has {
		b.moveTo(c1x, c1y)
	}
	b.ensureOpen()
	control1 := view.Point{X: c1x, Y: c1y}
	control2 := view.Point{X: c2x, Y: c2y}
	end := view.Point{X: x, Y: y}
	b.flattenCubic(b.pen, control1, control2, end, 0)
	b.pen = end
}

func (b *pathBuilder) close() {
	if !b.has || len(b.current.points) == 0 {
		return
	}
	if !pointsEqual(b.current.points[len(b.current.points)-1], b.start) {
		b.current.points = append(b.current.points, b.start)
	}
	b.current.closed = true
	b.pen = b.start
}

func (b *pathBuilder) ensureOpen() {
	if b.current.closed {
		b.flush()
		b.current = contour{points: []view.Point{b.pen}}
	}
}

func (b *pathBuilder) appendPoint(point view.Point) {
	if len(b.current.points) > 0 && pointsEqual(b.current.points[len(b.current.points)-1], point) {
		return
	}
	b.current.points = append(b.current.points, point)
}

func (b *pathBuilder) flush() {
	if len(b.current.points) > 0 {
		b.contours = append(b.contours, b.current)
	}
	b.current = contour{}
	b.has = false
}

func (b *pathBuilder) flattenQuad(p0, p1, p2 view.Point, depth int) {
	if depth >= 16 || pointLineDistance(p1, p0, p2) <= flattenTolerance {
		b.appendPoint(p2)
		return
	}
	mid := func(a, c view.Point) view.Point {
		return view.Point{X: (a.X + c.X) / 2, Y: (a.Y + c.Y) / 2}
	}
	a := mid(p0, p1)
	c := mid(p1, p2)
	m := mid(a, c)
	b.flattenQuad(p0, a, m, depth+1)
	b.flattenQuad(m, c, p2, depth+1)
}

func (b *pathBuilder) flattenCubic(p0, p1, p2, p3 view.Point, depth int) {
	if depth >= 16 ||
		max(pointLineDistance(p1, p0, p3), pointLineDistance(p2, p0, p3)) <= flattenTolerance {
		b.appendPoint(p3)
		return
	}
	mid := func(a, c view.Point) view.Point {
		return view.Point{X: (a.X + c.X) / 2, Y: (a.Y + c.Y) / 2}
	}
	a := mid(p0, p1)
	c := mid(p1, p2)
	d := mid(p2, p3)
	e := mid(a, c)
	f := mid(c, d)
	m := mid(e, f)
	b.flattenCubic(p0, a, e, m, depth+1)
	b.flattenCubic(m, f, d, p3, depth+1)
}

func pointLineDistance(point, a, b view.Point) float32 {
	dx, dy := b.X-a.X, b.Y-a.Y
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length <= geometryEpsilon {
		return float32(math.Hypot(float64(point.X-a.X), float64(point.Y-a.Y)))
	}
	return util.Abs(dx*(a.Y-point.Y)-(a.X-point.X)*dy) / length
}

func pointsEqual(a, b view.Point) bool {
	return util.Abs(a.X-b.X) <= geometryEpsilon && util.Abs(a.Y-b.Y) <= geometryEpsilon
}

func uniqueSorted(values []float32) []float32 {
	if len(values) == 0 {
		return nil
	}
	slices.Sort(values)
	out := values[:1]
	for _, value := range values[1:] {
		if value-out[len(out)-1] > geometryEpsilon {
			out = append(out, value)
		}
	}
	return out
}

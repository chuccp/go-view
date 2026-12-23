package view

import "math"

// Point is a position in DIPs.
type Point struct {
	X, Y float32
}

// PathOp is one segment in a Path.
type PathOp uint8

const (
	PathMoveTo PathOp = iota
	PathLineTo
	PathQuadTo
	PathCubicTo
	PathClose
)

// PathSegment is one drawing command. Points holds the parameters:
// MoveTo/LineTo use Points[0]; QuadTo uses the control point then the end
// point; CubicTo uses two control points then the end point.
type PathSegment struct {
	Op     PathOp
	Points [3]Point
}

// Path is a resolution-independent outline. It is immutable by convention
// once handed to a Canvas; builder methods mutate and return the path.
type Path struct {
	segments []PathSegment
	pen      Point
	start    Point
	hasStart bool
	revision uint64
}

// NewPath creates an empty path.
func NewPath() *Path { return &Path{revision: 1} }

// Segments returns the path's commands.
func (p *Path) Segments() []PathSegment {
	if p == nil {
		return nil
	}
	return p.segments
}

// IsEmpty reports whether the path has no commands.
func (p *Path) IsEmpty() bool { return p == nil || len(p.segments) == 0 }

// Revision identifies immutable path content for renderer resource caches.
func (p *Path) Revision() uint64 {
	if p == nil {
		return 0
	}
	return p.revision
}

func (p *Path) bumpRevision() {
	if p != nil {
		p.revision++
	}
}

// MoveTo starts a new subpath.
func (p *Path) MoveTo(x, y float32) *Path {
	if p == nil {
		return nil
	}
	p.segments = append(p.segments, PathSegment{Op: PathMoveTo, Points: [3]Point{{X: x, Y: y}}})
	p.pen = Point{X: x, Y: y}
	p.start = p.pen
	p.hasStart = true
	p.bumpRevision()
	return p
}

// LineTo appends a line to the current point.
func (p *Path) LineTo(x, y float32) *Path {
	if p == nil {
		return nil
	}
	if len(p.segments) == 0 {
		return p.MoveTo(x, y)
	}
	p.segments = append(p.segments, PathSegment{Op: PathLineTo, Points: [3]Point{{X: x, Y: y}}})
	p.pen = Point{X: x, Y: y}
	p.bumpRevision()
	return p
}

// QuadTo appends a quadratic curve.
func (p *Path) QuadTo(cx, cy, x, y float32) *Path {
	if p == nil {
		return nil
	}
	if len(p.segments) == 0 {
		p.MoveTo(cx, cy)
	}
	p.segments = append(p.segments, PathSegment{Op: PathQuadTo, Points: [3]Point{{X: cx, Y: cy}, {X: x, Y: y}}})
	p.pen = Point{X: x, Y: y}
	p.bumpRevision()
	return p
}

// CubicTo appends a cubic Bezier curve.
func (p *Path) CubicTo(c1x, c1y, c2x, c2y, x, y float32) *Path {
	if p == nil {
		return nil
	}
	if len(p.segments) == 0 {
		p.MoveTo(c1x, c1y)
	}
	p.segments = append(p.segments, PathSegment{
		Op:     PathCubicTo,
		Points: [3]Point{{X: c1x, Y: c1y}, {X: c2x, Y: c2y}, {X: x, Y: y}},
	})
	p.pen = Point{X: x, Y: y}
	p.bumpRevision()
	return p
}

// Close closes the current subpath.
func (p *Path) Close() *Path {
	if p == nil || len(p.segments) == 0 {
		return p
	}
	p.segments = append(p.segments, PathSegment{Op: PathClose})
	if p.hasStart {
		p.pen = p.start
	}
	p.bumpRevision()
	return p
}

// ContainsPoint reports whether a point is inside the path using an
// even-odd rule. Curves are flattened at a bounded tolerance for hit testing.
func (p *Path) ContainsPoint(x, y float32) bool {
	if p == nil || len(p.segments) == 0 {
		return false
	}
	var polygons [][]Point
	var polygon []Point
	cursor := Point{}
	start := Point{}
	appendCurve := func(control []Point, end Point, cubic bool) {
		const steps = 12
		for step := 1; step <= steps; step++ {
			t := float32(step) / steps
			u := 1 - t
			var point Point
			if cubic {
				point = Point{
					X: u*u*u*cursor.X + 3*u*u*t*control[0].X +
						3*u*t*t*control[1].X + t*t*t*end.X,
					Y: u*u*u*cursor.Y + 3*u*u*t*control[0].Y +
						3*u*t*t*control[1].Y + t*t*t*end.Y,
				}
			} else {
				point = Point{
					X: u*u*cursor.X + 2*u*t*control[0].X + t*t*end.X,
					Y: u*u*cursor.Y + 2*u*t*control[0].Y + t*t*end.Y,
				}
			}
			polygon = append(polygon, point)
		}
		cursor = end
	}
	for _, segment := range p.segments {
		switch segment.Op {
		case PathMoveTo:
			if len(polygon) > 0 {
				polygons = append(polygons, polygon)
				polygon = nil
			}
			cursor = segment.Points[0]
			start = cursor
			polygon = append(polygon, cursor)
		case PathLineTo:
			cursor = segment.Points[0]
			polygon = append(polygon, cursor)
		case PathQuadTo:
			appendCurve([]Point{segment.Points[0]}, segment.Points[1], false)
		case PathCubicTo:
			appendCurve([]Point{segment.Points[0], segment.Points[1]}, segment.Points[2], true)
		case PathClose:
			if len(polygon) > 0 {
				if polygon[len(polygon)-1] != start {
					polygon = append(polygon, start)
				}
				polygons = append(polygons, polygon)
				polygon = nil
			}
			cursor = start
		}
	}
	if len(polygon) > 1 {
		polygons = append(polygons, polygon)
	}
	inside := false
	for _, polygon := range polygons {
		for index, from := range polygon {
			to := polygon[(index+1)%len(polygon)]
			if (from.Y > y) == (to.Y > y) {
				continue
			}
			intersection := (to.X-from.X)*(y-from.Y)/(to.Y-from.Y) + from.X
			if x < intersection {
				inside = !inside
			}
		}
	}
	return inside
}

// AddRect appends a rectangle.
func (p *Path) AddRect(r Rect) *Path {
	if p == nil {
		return nil
	}
	p.MoveTo(r.Left, r.Top)
	p.LineTo(r.Right, r.Top)
	p.LineTo(r.Right, r.Bottom)
	p.LineTo(r.Left, r.Bottom)
	p.Close()
	return p
}

// AddRoundRect appends a rounded rectangle.
func (p *Path) AddRoundRect(r Rect, radius float32) *Path {
	if p == nil {
		return nil
	}
	radius = max(0, min(radius, min(r.Width(), r.Height())/2))
	if radius <= 0 {
		return p.AddRect(r)
	}
	p.MoveTo(r.Left+radius, r.Top)
	p.LineTo(r.Right-radius, r.Top)
	p.QuadTo(r.Right, r.Top, r.Right, r.Top+radius)
	p.LineTo(r.Right, r.Bottom-radius)
	p.QuadTo(r.Right, r.Bottom, r.Right-radius, r.Bottom)
	p.LineTo(r.Left+radius, r.Bottom)
	p.QuadTo(r.Left, r.Bottom, r.Left, r.Bottom-radius)
	p.LineTo(r.Left, r.Top+radius)
	p.QuadTo(r.Left, r.Top, r.Left+radius, r.Top)
	p.Close()
	return p
}

// AddEllipse appends an ellipse using four cubic segments.
func (p *Path) AddEllipse(cx, cy, rx, ry float32) *Path {
	if p == nil {
		return nil
	}
	if rx <= 0 || ry <= 0 {
		return p
	}
	const kappa = 0.5522847498307936
	kx, ky := rx*kappa, ry*kappa
	p.MoveTo(cx+rx, cy)
	p.CubicTo(cx+rx, cy+ky, cx+kx, cy+ry, cx, cy+ry)
	p.CubicTo(cx-kx, cy+ry, cx-rx, cy+ky, cx-rx, cy)
	p.CubicTo(cx-rx, cy-ky, cx-kx, cy-ry, cx, cy-ry)
	p.CubicTo(cx+kx, cy-ry, cx+rx, cy-ky, cx+rx, cy)
	p.Close()
	return p
}

// AddCircle appends a circle.
func (p *Path) AddCircle(cx, cy, radius float32) *Path {
	return p.AddEllipse(cx, cy, radius, radius)
}

// AddArc appends an elliptical arc. Angles are radians; a positive sweep goes
// clockwise in screen coordinates. The arc is split into cubic segments.
func (p *Path) AddArc(cx, cy, rx, ry, start, sweep float32) *Path {
	return p.AddRotatedArc(cx, cy, rx, ry, 0, start, sweep)
}

// AddRotatedArc is AddArc for an ellipse rotated by rotation radians.
func (p *Path) AddRotatedArc(cx, cy, rx, ry, rotation, start, sweep float32) *Path {
	if p == nil || rx <= 0 || ry <= 0 || sweep == 0 {
		return p
	}
	if sweep > 2*math.Pi {
		sweep = 2 * math.Pi
	} else if sweep < -2*math.Pi {
		sweep = -2 * math.Pi
	}
	steps := int(math.Ceil(math.Abs(float64(sweep)) / (math.Pi / 2)))
	if steps < 1 {
		steps = 1
	}
	delta := sweep / float32(steps)
	for i := 0; i < steps; i++ {
		a := start + float32(i)*delta
		b := a + delta
		p.addArcSegment(cx, cy, rx, ry, rotation, a, b)
	}
	return p
}

func (p *Path) addArcSegment(cx, cy, rx, ry, rotation, a, b float32) {
	cosR, sinR := float32(math.Cos(float64(rotation))), float32(math.Sin(float64(rotation)))
	point := func(theta float32) Point {
		cosT, sinT := float32(math.Cos(float64(theta))), float32(math.Sin(float64(theta)))
		x := rx * cosT
		y := ry * sinT
		return Point{
			X: cx + x*cosR - y*sinR,
			Y: cy + x*sinR + y*cosR,
		}
	}
	derivative := func(theta float32) Point {
		cosT, sinT := float32(math.Cos(float64(theta))), float32(math.Sin(float64(theta)))
		dx := -rx * sinT
		dy := ry * cosT
		return Point{
			X: dx*cosR - dy*sinR,
			Y: dx*sinR + dy*cosR,
		}
	}
	delta := b - a
	alpha := 4.0 / 3.0 * float32(math.Tan(float64(delta)/4.0))
	p0 := point(a)
	p3 := point(b)
	d0 := derivative(a)
	d3 := derivative(b)
	p1 := Point{X: p0.X + d0.X*alpha, Y: p0.Y + d0.Y*alpha}
	p2 := Point{X: p3.X - d3.X*alpha, Y: p3.Y - d3.Y*alpha}
	if len(p.segments) == 0 {
		p.MoveTo(p0.X, p0.Y)
	} else {
		p.LineTo(p0.X, p0.Y)
	}
	p.CubicTo(p1.X, p1.Y, p2.X, p2.Y, p3.X, p3.Y)
}

// Bounds returns the bounding box of the path's points, including control
// points. It is a safe overestimate of a curve's extent.
func (p *Path) Bounds() (Rect, bool) {
	if p == nil || len(p.segments) == 0 {
		return Rect{}, false
	}
	minX, minY := float32(math.MaxFloat32), float32(math.MaxFloat32)
	maxX, maxY := -float32(math.MaxFloat32), -float32(math.MaxFloat32)
	for _, segment := range p.segments {
		count := 0
		switch segment.Op {
		case PathMoveTo, PathLineTo:
			count = 1
		case PathQuadTo:
			count = 2
		case PathCubicTo:
			count = 3
		}
		for i := 0; i < count; i++ {
			point := segment.Points[i]
			minX = min(minX, point.X)
			minY = min(minY, point.Y)
			maxX = max(maxX, point.X)
			maxY = max(maxY, point.Y)
		}
	}
	if minX > maxX || minY > maxY {
		return Rect{}, false
	}
	return Rect{Left: minX, Top: minY, Right: maxX, Bottom: maxY}, true
}

// Clone returns a deep copy.
func (p *Path) Clone() *Path {
	if p == nil {
		return nil
	}
	clone := &Path{
		segments: append([]PathSegment(nil), p.segments...),
		pen:      p.pen,
		start:    p.start,
		hasStart: p.hasStart,
		revision: 1,
	}
	return clone
}

// Matrix is a 2D affine transform:
//
//	x' = A*x + C*y + E
//	y' = B*x + D*y + F
type Matrix struct {
	A, B, C, D, E, F float32
}

// Transform returns a transformed copy of the path.
func (p *Path) Transform(m Matrix) *Path {
	if p == nil {
		return nil
	}
	clone := p.Clone()
	for i := range clone.segments {
		for j := range clone.segments[i].Points {
			point := clone.segments[i].Points[j]
			clone.segments[i].Points[j] = Point{
				X: m.A*point.X + m.C*point.Y + m.E,
				Y: m.B*point.X + m.D*point.Y + m.F,
			}
		}
	}
	clone.bumpRevision()
	return clone
}

package view

import (
	"math"
	"strconv"
)

func parseSVGPathData(data string) *Path {
	b := &svgPathBuilder{scanner: &svgPathScanner{data: data}, path: NewPath()}
	for {
		b.scanner.skip()
		if b.scanner.done() {
			break
		}
		if next := b.scanner.peek(); isPathCommand(next) {
			b.command = next
			b.scanner.index++
		} else if b.command == 0 {
			break
		}
		var ok bool
		switch b.command {
		case 'M', 'm':
			ok = b.move()
		case 'L', 'l':
			ok = b.line()
		case 'H', 'h':
			ok = b.horizontal()
		case 'V', 'v':
			ok = b.vertical()
		case 'C', 'c':
			ok = b.cubic()
		case 'S', 's':
			ok = b.smoothCubic()
		case 'Q', 'q':
			ok = b.quad()
		case 'T', 't':
			ok = b.smoothQuad()
		case 'A', 'a':
			ok = b.arc()
		case 'Z', 'z':
			b.closePath()
			ok = true
		default:
			return b.path
		}
		if !ok {
			return b.path
		}
	}
	return b.path
}

type svgPathBuilder struct {
	scanner          *svgPathScanner
	path             *Path
	command          byte
	current          Point
	start            Point
	lastCubicControl Point
	lastQuadControl  Point
	hasCubic         bool
	hasQuad          bool
}

func (b *svgPathBuilder) relative() bool {
	return b.command >= 'a' && b.command <= 'z'
}

func (b *svgPathBuilder) move() bool {
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		x += b.current.X
		y += b.current.Y
	}
	b.path.MoveTo(x, y)
	b.current = Point{X: x, Y: y}
	b.start = b.current
	b.hasCubic, b.hasQuad = false, false
	b.command = 'L'
	if b.relative() {
		b.command = 'l'
	}
	return true
}

func (b *svgPathBuilder) line() bool {
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		x += b.current.X
		y += b.current.Y
	}
	b.path.LineTo(x, y)
	b.current = Point{X: x, Y: y}
	b.hasCubic, b.hasQuad = false, false
	return true
}

func (b *svgPathBuilder) horizontal() bool {
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		x += b.current.X
	}
	b.path.LineTo(x, b.current.Y)
	b.current.X = x
	b.hasCubic, b.hasQuad = false, false
	return true
}

func (b *svgPathBuilder) vertical() bool {
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		y += b.current.Y
	}
	b.path.LineTo(b.current.X, y)
	b.current.Y = y
	b.hasCubic, b.hasQuad = false, false
	return true
}

func (b *svgPathBuilder) cubic() bool {
	c1x, ok := b.scanner.number()
	if !ok {
		return false
	}
	c1y, ok := b.scanner.number()
	if !ok {
		return false
	}
	c2x, ok := b.scanner.number()
	if !ok {
		return false
	}
	c2y, ok := b.scanner.number()
	if !ok {
		return false
	}
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		c1x, c1y = c1x+b.current.X, c1y+b.current.Y
		c2x, c2y = c2x+b.current.X, c2y+b.current.Y
		x, y = x+b.current.X, y+b.current.Y
	}
	b.path.CubicTo(c1x, c1y, c2x, c2y, x, y)
	b.lastCubicControl = Point{X: c2x, Y: c2y}
	b.current = Point{X: x, Y: y}
	b.hasCubic, b.hasQuad = true, false
	return true
}

func (b *svgPathBuilder) smoothCubic() bool {
	c2x, ok := b.scanner.number()
	if !ok {
		return false
	}
	c2y, ok := b.scanner.number()
	if !ok {
		return false
	}
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		c2x, c2y = c2x+b.current.X, c2y+b.current.Y
		x, y = x+b.current.X, y+b.current.Y
	}
	c1x, c1y := b.current.X, b.current.Y
	if b.hasCubic {
		c1x = 2*b.current.X - b.lastCubicControl.X
		c1y = 2*b.current.Y - b.lastCubicControl.Y
	}
	b.path.CubicTo(c1x, c1y, c2x, c2y, x, y)
	b.lastCubicControl = Point{X: c2x, Y: c2y}
	b.current = Point{X: x, Y: y}
	b.hasCubic, b.hasQuad = true, false
	return true
}

func (b *svgPathBuilder) quad() bool {
	qx, ok := b.scanner.number()
	if !ok {
		return false
	}
	qy, ok := b.scanner.number()
	if !ok {
		return false
	}
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		qx, qy = qx+b.current.X, qy+b.current.Y
		x, y = x+b.current.X, y+b.current.Y
	}
	b.path.QuadTo(qx, qy, x, y)
	b.lastQuadControl = Point{X: qx, Y: qy}
	b.current = Point{X: x, Y: y}
	b.hasQuad, b.hasCubic = true, false
	return true
}

func (b *svgPathBuilder) smoothQuad() bool {
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		x += b.current.X
		y += b.current.Y
	}
	qx, qy := b.current.X, b.current.Y
	if b.hasQuad {
		qx = 2*b.current.X - b.lastQuadControl.X
		qy = 2*b.current.Y - b.lastQuadControl.Y
	}
	b.path.QuadTo(qx, qy, x, y)
	b.lastQuadControl = Point{X: qx, Y: qy}
	b.current = Point{X: x, Y: y}
	b.hasQuad, b.hasCubic = true, false
	return true
}

func (b *svgPathBuilder) arc() bool {
	rx, ok := b.scanner.number()
	if !ok {
		return false
	}
	ry, ok := b.scanner.number()
	if !ok {
		return false
	}
	rotation, ok := b.scanner.number()
	if !ok {
		return false
	}
	largeArc, ok := b.scanner.number()
	if !ok {
		return false
	}
	sweep, ok := b.scanner.number()
	if !ok {
		return false
	}
	x, ok := b.scanner.number()
	if !ok {
		return false
	}
	y, ok := b.scanner.number()
	if !ok {
		return false
	}
	if b.relative() {
		x += b.current.X
		y += b.current.Y
	}
	appendSVGArc(b.path, b.current, Point{X: x, Y: y}, rx, ry, rotation, largeArc != 0, sweep != 0)
	b.current = Point{X: x, Y: y}
	b.hasCubic, b.hasQuad = false, false
	return true
}

func (b *svgPathBuilder) closePath() {
	b.path.Close()
	b.current = b.start
	b.hasCubic, b.hasQuad = false, false
}

type svgPathScanner struct {
	data  string
	index int
}

func (s *svgPathScanner) done() bool { return s == nil || s.index >= len(s.data) }

func (s *svgPathScanner) peek() byte {
	if s == nil || s.index >= len(s.data) {
		return 0
	}
	return s.data[s.index]
}

func (s *svgPathScanner) skip() {
	for s != nil && s.index < len(s.data) {
		switch s.data[s.index] {
		case ' ', '\t', '\n', '\r', ',':
			s.index++
		default:
			return
		}
	}
}

func (s *svgPathScanner) number() (float32, bool) {
	s.skip()
	start := s.index
	if s.index < len(s.data) && (s.data[s.index] == '+' || s.data[s.index] == '-') {
		s.index++
	}
	digits := false
	for s.index < len(s.data) && s.data[s.index] >= '0' && s.data[s.index] <= '9' {
		s.index++
		digits = true
	}
	if s.index < len(s.data) && s.data[s.index] == '.' {
		s.index++
		for s.index < len(s.data) && s.data[s.index] >= '0' && s.data[s.index] <= '9' {
			s.index++
			digits = true
		}
	}
	if !digits {
		return 0, false
	}
	if s.index < len(s.data) && (s.data[s.index] == 'e' || s.data[s.index] == 'E') {
		save := s.index
		s.index++
		if s.index < len(s.data) && (s.data[s.index] == '+' || s.data[s.index] == '-') {
			s.index++
		}
		exponentDigits := false
		for s.index < len(s.data) && s.data[s.index] >= '0' && s.data[s.index] <= '9' {
			s.index++
			exponentDigits = true
		}
		if !exponentDigits {
			s.index = save
		}
	}
	value, err := strconv.ParseFloat(s.data[start:s.index], 32)
	if err != nil {
		return 0, false
	}
	return float32(value), true
}

func isPathCommand(value byte) bool {
	switch value {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'S', 's', 'Q', 'q', 'T', 't', 'A', 'a', 'Z', 'z':
		return true
	}
	return false
}

// appendSVGArc converts an SVG endpoint arc to center parameterization and
// appends cubic segments.
func appendSVGArc(path *Path, start, end Point, rx, ry, rotation float32, largeArc, sweep bool) {
	if rx == 0 || ry == 0 {
		path.LineTo(end.X, end.Y)
		return
	}
	rx, ry = absf(rx), absf(ry)
	phi := float64(rotation) * math.Pi / 180
	cosPhi, sinPhi := float32(math.Cos(phi)), float32(math.Sin(phi))
	dx := (start.X - end.X) / 2
	dy := (start.Y - end.Y) / 2
	x1 := cosPhi*dx + sinPhi*dy
	y1 := -sinPhi*dx + cosPhi*dy
	lambda := x1*x1/(rx*rx) + y1*y1/(ry*ry)
	if lambda > 1 {
		scale := float32(math.Sqrt(float64(lambda)))
		rx *= scale
		ry *= scale
	}
	numerator := rx*rx*ry*ry - rx*rx*y1*y1 - ry*ry*x1*x1
	denominator := rx*rx*y1*y1 + ry*ry*x1*x1
	coefficient := float32(0)
	if denominator > 0 {
		coefficient = float32(math.Sqrt(math.Max(0, float64(numerator/denominator))))
	}
	if largeArc == sweep {
		coefficient = -coefficient
	}
	cx1 := coefficient * rx * y1 / ry
	cy1 := -coefficient * ry * x1 / rx
	cx := cosPhi*cx1 - sinPhi*cy1 + (start.X+end.X)/2
	cy := sinPhi*cx1 + cosPhi*cy1 + (start.Y+end.Y)/2
	vectorAngle := func(ux, uy, vx, vy float32) float32 {
		dot := ux*vx + uy*vy
		length := float32(math.Hypot(float64(ux), float64(uy))) * float32(math.Hypot(float64(vx), float64(vy)))
		if length == 0 {
			return 0
		}
		angle := float32(math.Acos(float64(clampFloat(dot/length, -1, 1))))
		if ux*vy-uy*vx < 0 {
			angle = -angle
		}
		return angle
	}
	u := Point{X: (x1 - cx1) / rx, Y: (y1 - cy1) / ry}
	v := Point{X: (-x1 - cx1) / rx, Y: (-y1 - cy1) / ry}
	startAngle := vectorAngle(1, 0, u.X, u.Y)
	delta := vectorAngle(u.X, u.Y, v.X, v.Y)
	if !sweep && delta > 0 {
		delta -= 2 * math.Pi
	} else if sweep && delta < 0 {
		delta += 2 * math.Pi
	}
	path.AddRotatedArc(cx, cy, rx, ry, float32(phi), startAngle, delta)
}

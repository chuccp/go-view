//go:build windows

package win32

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"unsafe"

	"github.com/chuccp/go-view/internal/util"
	"github.com/chuccp/go-view/view"
)

const (
	d2dFillModeWinding  = 1
	d2dFigureBeginFill  = 0
	d2dFigureEndOpen    = 0
	d2dFigureEndClosed  = 1
	d2dCapFlat          = 0
	d2dCapSquare        = 1
	d2dCapRound         = 2
	d2dJoinMiter        = 0
	d2dJoinBevel        = 1
	d2dJoinRound        = 2
	d2dGamma22          = 0
	d2dExtendModeClamp  = 0
	d2dGeometryOpen     = 17
	d2dGeometryBegin    = 5
	d2dGeometryAddLines = 6
	d2dGeometryEnd      = 8
	d2dGeometryClose    = 9
	d2dGeometryAddBez   = 11
	d2dGeometryAddQuad  = 12
)

type d2dBezierSegment struct {
	point1 d2dPointF
	point2 d2dPointF
	point3 d2dPointF
}

type d2dQuadraticBezierSegment struct {
	point1 d2dPointF
	point2 d2dPointF
}

type d2dGradientStop struct {
	position float32
	color    d2dColorF
}

type d2dLinearGradientBrushProperties struct {
	startPoint d2dPointF
	endPoint   d2dPointF
}

type d2dStrokeStyleProperties struct {
	startCap   uint32
	endCap     uint32
	dashCap    uint32
	lineJoin   uint32
	miterLimit float32
	dashStyle  uint32
	dashOffset float32
}

type d2dStrokeKey struct {
	cap  uint32
	join uint32
}

type d2dPathKey struct {
	path     *view.Path
	revision uint64
}

type d2dPathEntry struct {
	geometry uintptr
	bounds   view.Rect
}

func d2dPackPoint(point d2dPointF) uintptr {
	return *(*uintptr)(unsafe.Pointer(&point))
}

func (c *d2dCanvas) canvasPoint(point view.Point) d2dPointF {
	return d2dPointF{x: point.X, y: point.Y}
}

func (c *d2dCanvas) pathGeometry(path *view.Path) (*d2dPathEntry, bool) {
	if c == nil || path == nil || path.IsEmpty() || d2dFactory == 0 {
		return nil, false
	}
	key := d2dPathKey{
		path: path, revision: path.Revision(),
	}
	if entry := c.paths[key]; entry != nil {
		return entry, true
	}
	for staleKey, entry := range c.paths {
		if staleKey.path == path && staleKey.revision != key.revision {
			releaseCOM(entry.geometry)
			delete(c.paths, staleKey)
		}
	}
	bounds, ok := path.Bounds()
	if !ok {
		return nil, false
	}
	var geometry uintptr
	if _, err := comCall(d2dFactory, 10, uintptr(unsafe.Pointer(&geometry))); err != nil || geometry == 0 {
		return nil, false
	}
	var sink uintptr
	if _, err := comCall(geometry, d2dGeometryOpen, uintptr(unsafe.Pointer(&sink))); err != nil || sink == 0 {
		releaseCOM(geometry)
		return nil, false
	}
	callCOM(sink, 3, d2dFillModeWinding)

	open := false
	pen := view.Point{}
	start := view.Point{}
	begin := func() {
		if open {
			return
		}
		point := c.canvasPoint(pen)
		callCOM(sink, d2dGeometryBegin, d2dPackPoint(point), d2dFigureBeginFill)
		open = true
	}
	for _, segment := range path.Segments() {
		switch segment.Op {
		case view.PathMoveTo:
			if open {
				callCOM(sink, d2dGeometryEnd, d2dFigureEndOpen)
			}
			pen = segment.Points[0]
			start = pen
			point := c.canvasPoint(pen)
			callCOM(sink, d2dGeometryBegin, d2dPackPoint(point), d2dFigureBeginFill)
			open = true
		case view.PathLineTo:
			begin()
			pen = segment.Points[0]
			point := c.canvasPoint(pen)
			callCOM(sink, d2dGeometryAddLines, uintptr(unsafe.Pointer(&point)), 1)
			runtime.KeepAlive(point)
		case view.PathQuadTo:
			begin()
			quad := d2dQuadraticBezierSegment{
				point1: c.canvasPoint(segment.Points[0]),
				point2: c.canvasPoint(segment.Points[1]),
			}
			callCOM(sink, d2dGeometryAddQuad, uintptr(unsafe.Pointer(&quad)))
			pen = segment.Points[1]
			runtime.KeepAlive(quad)
		case view.PathCubicTo:
			begin()
			cubic := d2dBezierSegment{
				point1: c.canvasPoint(segment.Points[0]),
				point2: c.canvasPoint(segment.Points[1]),
				point3: c.canvasPoint(segment.Points[2]),
			}
			callCOM(sink, d2dGeometryAddBez, uintptr(unsafe.Pointer(&cubic)))
			pen = segment.Points[2]
			runtime.KeepAlive(cubic)
		case view.PathClose:
			if open {
				callCOM(sink, d2dGeometryEnd, d2dFigureEndClosed)
				open = false
			}
			pen = start
		}
	}
	if open {
		callCOM(sink, d2dGeometryEnd, d2dFigureEndOpen)
	}
	callCOM(sink, d2dGeometryClose)
	releaseCOM(sink)
	entry := &d2dPathEntry{
		geometry: geometry,
		bounds:   bounds,
	}
	if c.paths == nil {
		c.paths = make(map[d2dPathKey]*d2dPathEntry)
	}
	if len(c.paths) >= 256 {
		for oldKey, old := range c.paths {
			releaseCOM(old.geometry)
			delete(c.paths, oldKey)
			break
		}
	}
	c.paths[key] = entry
	return entry, true
}

func (c *d2dCanvas) FillPath(path *view.Path, paint view.Paint) {
	if c == nil || c.target == 0 {
		return
	}
	c.ensureState()
	entry, ok := c.pathGeometry(path)
	clip := c.state.matrix.TransformRect(entry.bounds)
	if !ok || !c.ensureClip(clip) {
		return
	}
	brush, release := c.paintBrush(paint.Gradient, paint.Color, c.state.alpha)
	if brush == 0 {
		return
	}
	if release {
		defer releaseCOM(brush)
	}
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	_, _ = comCall(c.target, 23, entry.geometry, brush, 0)
}

func (c *d2dCanvas) StrokePath(path *view.Path, paint view.Paint) {
	if c == nil || c.target == 0 {
		return
	}
	c.ensureState()
	width := paint.StrokeWidth
	if width <= 0 {
		width = 1
	}
	entry, ok := c.pathGeometry(path)
	if !ok {
		return
	}
	inflate := width * 6
	if inflate < 4 {
		inflate = 4
	}
	bounds := c.state.matrix.TransformRect(entry.bounds.Inflate(inflate + 1))
	if !c.ensureClip(bounds) {
		return
	}
	brush, release := c.paintBrush(paint.Gradient, paint.Color, c.state.alpha)
	if brush == 0 {
		return
	}
	if release {
		defer releaseCOM(brush)
	}
	style := c.strokeStyle(paint.LineCap, paint.LineJoin)
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	if d2dDrawGeometryFunc != nil {
		d2dDrawGeometryFunc(c.target, entry.geometry, brush, width, style)
	}
}

func (c *d2dCanvas) DrawLinearGradient(rect view.Rect, gradient *view.LinearGradient, alpha float32) {
	if c == nil || c.target == 0 || rect.Width() <= 0 || rect.Height() <= 0 {
		return
	}
	c.ensureState()
	alpha = util.Clamp01(alpha)
	if alpha <= 0 || gradient == nil || len(gradient.Stops) == 0 {
		return
	}
	draw := d2dRectF{left: rect.Left, top: rect.Top, right: rect.Right, bottom: rect.Bottom}
	bounds := c.state.matrix.TransformRect(rect)
	if !c.ensureClip(bounds) {
		return
	}
	brush, release := c.paintBrush(gradient, view.Color{A: 255}, alpha*c.state.alpha)
	if brush == 0 {
		return
	}
	if release {
		defer releaseCOM(brush)
	}
	transformed := c.beginDrawTransform()
	defer c.endDrawTransform(transformed)
	_, _ = comCall(c.target, 17, uintptr(unsafe.Pointer(&draw)), brush)
	runtime.KeepAlive(draw)
}

// paintBrush returns a brush and whether the caller must release it. Solid
// brushes are cached; gradient brushes are created for one draw.
func (c *d2dCanvas) paintBrush(gradient *view.LinearGradient, color view.Color, alpha float32) (uintptr, bool) {
	if gradient != nil {
		if len(gradient.Stops) == 0 {
			return 0, false
		}
		if len(gradient.Stops) == 1 {
			single := gradient.Stops[0].Color
			single.A = scaleAlpha(single.A, alpha)
			if single.A == 0 {
				return 0, false
			}
			return c.brush(single), false
		}
		return c.gradientBrush(gradient, alpha), true
	}
	if color.A == 0 {
		return 0, false
	}
	color.A = scaleAlpha(color.A, alpha)
	if color.A == 0 {
		return 0, false
	}
	return c.brush(color), false
}

func (c *d2dCanvas) gradientBrush(gradient *view.LinearGradient, alpha float32) uintptr {
	if c == nil || c.target == 0 || gradient == nil || len(gradient.Stops) == 0 {
		return 0
	}
	stops := append([]view.GradientStop(nil), gradient.Stops...)
	slices.SortStableFunc(stops, func(a, b view.GradientStop) int { return cmp.Compare(a.Offset, b.Offset) })
	key := d2dGradientContentKey(stops, alpha)
	if collection := c.gradients[key]; collection != 0 {
		return c.createGradientBrush(collection, gradient)
	}
	entries := make([]d2dGradientStop, len(stops))
	for i, stop := range stops {
		color := stop.Color
		color.A = scaleAlpha(color.A, alpha)
		entries[i] = d2dGradientStop{
			position: util.Clamp01(stop.Offset),
			color: d2dColorF{
				r: float32(color.R) / 255,
				g: float32(color.G) / 255,
				b: float32(color.B) / 255,
				a: float32(color.A) / 255,
			},
		}
	}
	var collection uintptr
	if _, err := comCall(
		c.target,
		9,
		uintptr(unsafe.Pointer(&entries[0])),
		uintptr(len(entries)),
		d2dGamma22,
		d2dExtendModeClamp,
		uintptr(unsafe.Pointer(&collection)),
	); err != nil || collection == 0 {
		return 0
	}
	runtime.KeepAlive(entries)
	if c.gradients == nil {
		c.gradients = make(map[uint64]uintptr)
	}
	if len(c.gradients) >= 64 {
		for oldKey, old := range c.gradients {
			releaseCOM(old)
			delete(c.gradients, oldKey)
			break
		}
	}
	c.gradients[key] = collection
	return c.createGradientBrush(collection, gradient)
}

func (c *d2dCanvas) createGradientBrush(collection uintptr, gradient *view.LinearGradient) uintptr {
	properties := d2dLinearGradientBrushProperties{
		startPoint: c.canvasPoint(gradient.From),
		endPoint:   c.canvasPoint(gradient.To),
	}
	var brush uintptr
	if _, err := comCall(c.target, 10, uintptr(unsafe.Pointer(&properties)), 0, collection, uintptr(unsafe.Pointer(&brush))); err != nil {
		return 0
	}
	runtime.KeepAlive(properties)
	return brush
}

func d2dGradientContentKey(stops []view.GradientStop, alpha float32) uint64 {
	hash := uint64(1469598103934665603)
	mix := func(value uint64) {
		hash ^= value
		hash *= 1099511628211
	}
	mix(uint64(math.Float32bits(alpha)))
	for _, stop := range stops {
		mix(uint64(math.Float32bits(stop.Offset)))
		mix(uint64(stop.Color.R)<<24 | uint64(stop.Color.G)<<16 |
			uint64(stop.Color.B)<<8 | uint64(stop.Color.A))
	}
	return hash
}

func (c *d2dCanvas) strokeStyle(cap view.LineCap, join view.LineJoin) uintptr {
	if c == nil || d2dFactory == 0 {
		return 0
	}
	capStyle := uint32(d2dCapFlat)
	switch cap {
	case view.LineCapRound:
		capStyle = d2dCapRound
	case view.LineCapSquare:
		capStyle = d2dCapSquare
	}
	joinStyle := uint32(d2dJoinMiter)
	switch join {
	case view.LineJoinRound:
		joinStyle = d2dJoinRound
	case view.LineJoinBevel:
		joinStyle = d2dJoinBevel
	}
	key := d2dStrokeKey{cap: capStyle, join: joinStyle}
	if style := c.strokeStyles[key]; style != 0 {
		return style
	}
	properties := d2dStrokeStyleProperties{
		startCap:   capStyle,
		endCap:     capStyle,
		dashCap:    capStyle,
		lineJoin:   joinStyle,
		miterLimit: 10,
		dashStyle:  0,
	}
	var style uintptr
	if _, err := comCall(d2dFactory, 11, uintptr(unsafe.Pointer(&properties)), 0, 0, uintptr(unsafe.Pointer(&style))); err != nil || style == 0 {
		return 0
	}
	c.strokeStyles[key] = style
	return style
}

func offsetRect(rect view.Rect, dx, dy float32) view.Rect {
	rect.Left += dx
	rect.Right += dx
	rect.Top += dy
	rect.Bottom += dy
	return rect
}

func scaleAlpha(alpha uint8, factor float32) uint8 {
	value := float32(alpha) * util.Clamp01(factor)
	if value <= 0 {
		return 0
	}
	if value >= 255 {
		return 255
	}
	return uint8(value + 0.5)
}

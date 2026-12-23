//go:build darwin

package cocoa

import (
	"cmp"
	"runtime"
	"slices"

	"github.com/chuccp/go-view/internal/util"
	"github.com/chuccp/go-view/view"
)

const (
	cgLineCapButt   uint32 = 0
	cgLineCapRound  uint32 = 1
	cgLineCapSquare uint32 = 2

	cgLineJoinMiter uint32 = 0
	cgLineJoinRound uint32 = 1
	cgLineJoinBevel uint32 = 2

	cgGradientDrawBeforeStart uint32 = 1
	cgGradientDrawAfterEnd    uint32 = 2
)

// FillPath draws path using CoreGraphics.
func (c canvas) FillPath(path *view.Path, paint view.Paint) {
	c.drawCGPath(path, paint, false)
}

// StrokePath strokes path using CoreGraphics.
func (c canvas) StrokePath(path *view.Path, paint view.Paint) {
	c.drawCGPath(path, paint, true)
}

func (c canvas) drawCGPath(path *view.Path, paint view.Paint, stroke bool) {
	if c.context == 0 || path == nil || path.IsEmpty() || cgPathCreateMutable == nil {
		return
	}
	cgPath := createCGPath(path)
	if cgPath == 0 {
		return
	}
	defer cgPathRelease(cgPath)
	if paint.Gradient != nil {
		c.drawCGPathGradient(cgPath, paint, stroke)
		return
	}
	c.drawCGPathSolid(cgPath, paint, stroke)
}

func createCGPath(path *view.Path) uintptr {
	if path == nil || path.IsEmpty() || cgPathCreateMutable == nil {
		return 0
	}
	cgPath := cgPathCreateMutable()
	if cgPath == 0 {
		return 0
	}
	for _, segment := range path.Segments() {
		switch segment.Op {
		case view.PathMoveTo:
			point := segment.Points[0]
			cgPathMoveToPoint(cgPath, nil, float64(point.X), float64(point.Y))
		case view.PathLineTo:
			point := segment.Points[0]
			cgPathAddLineToPoint(cgPath, nil, float64(point.X), float64(point.Y))
		case view.PathQuadTo:
			control, point := segment.Points[0], segment.Points[1]
			cgPathAddQuadCurveToPoint(
				cgPath, nil,
				float64(control.X), float64(control.Y),
				float64(point.X), float64(point.Y),
			)
		case view.PathCubicTo:
			control1, control2, point := segment.Points[0], segment.Points[1], segment.Points[2]
			cgPathAddCurveToPoint(
				cgPath, nil,
				float64(control1.X), float64(control1.Y),
				float64(control2.X), float64(control2.Y),
				float64(point.X), float64(point.Y),
			)
		case view.PathClose:
			cgPathCloseSubpath(cgPath)
		}
	}
	return cgPath
}

func (c canvas) drawCGPathSolid(cgPath uintptr, paint view.Paint, stroke bool) {
	if paint.Color.A == 0 {
		return
	}
	color := createColor(paint.Color.R, paint.Color.G, paint.Color.B, paint.Color.A)
	if color == 0 {
		return
	}
	if stroke {
		cgContextSetStrokeColorWithColor(c.context, color)
		c.setCGStroke(paint)
	} else {
		cgContextSetFillColorWithColor(c.context, color)
	}
	cgColorRelease(color)
	cgContextAddPath(c.context, cgPath)
	if stroke {
		cgContextStrokePath(c.context)
	} else {
		cgContextFillPath(c.context)
	}
}

func (c canvas) drawCGPathGradient(cgPath uintptr, paint view.Paint, stroke bool) {
	gradientPaint := paint.Gradient
	if gradientPaint == nil || len(gradientPaint.Stops) == 0 {
		return
	}
	if len(gradientPaint.Stops) == 1 {
		solid := paint
		solid.Gradient = nil
		solid.Color = gradientPaint.Stops[0].Color
		c.drawCGPathSolid(cgPath, solid, stroke)
		return
	}
	gradient := createCGGradient(gradientPaint)
	if gradient == 0 {
		return
	}
	defer cgGradientRelease(gradient)
	cgContextSaveGState(c.context)
	cgContextAddPath(c.context, cgPath)
	if stroke {
		c.setCGStroke(paint)
		cgContextReplacePathWithStrokedPath(c.context)
	}
	cgContextClip(c.context)
	cgContextDrawLinearGradient(
		c.context,
		gradient,
		cgPoint{X: float64(gradientPaint.From.X), Y: float64(gradientPaint.From.Y)},
		cgPoint{X: float64(gradientPaint.To.X), Y: float64(gradientPaint.To.Y)},
		cgGradientDrawBeforeStart|cgGradientDrawAfterEnd,
	)
	cgContextRestoreGState(c.context)
}

func (c canvas) setCGStroke(paint view.Paint) {
	width := paint.StrokeWidth
	if width <= 0 {
		width = 1
	}
	cgContextSetLineWidth(c.context, float64(width))
	cgContextSetLineCap(c.context, cgCapStyle(paint.LineCap))
	cgContextSetLineJoin(c.context, cgJoinStyle(paint.LineJoin))
	cgContextSetMiterLimit(c.context, 10)
}

// DrawLinearGradient fills rect using a CoreGraphics gradient.
func (c canvas) DrawLinearGradient(rect view.Rect, gradient *view.LinearGradient, alpha float32) {
	if c.context == 0 || rect.Width() <= 0 || rect.Height() <= 0 || gradient == nil || len(gradient.Stops) == 0 {
		return
	}
	alpha = util.Clamp01(alpha)
	if alpha <= 0 {
		return
	}
	if len(gradient.Stops) == 1 {
		color := gradient.Stops[0].Color
		color.A = scaleCGAlpha(color.A, alpha)
		c.DrawRect(rect, view.Paint{Color: color})
		return
	}
	cgGradient := createCGGradient(gradient)
	if cgGradient == 0 {
		return
	}
	defer cgGradientRelease(cgGradient)
	cgContextSaveGState(c.context)
	cgContextClipToRect(c.context, cgRect{
		Origin: cgPoint{X: float64(rect.Left), Y: float64(rect.Top)},
		Size:   cgSize{Width: float64(rect.Right - rect.Left), Height: float64(rect.Bottom - rect.Top)},
	})
	if alpha < 1 {
		cgContextSetAlpha(c.context, float64(alpha))
	}
	cgContextDrawLinearGradient(
		c.context,
		cgGradient,
		cgPoint{X: float64(gradient.From.X), Y: float64(gradient.From.Y)},
		cgPoint{X: float64(gradient.To.X), Y: float64(gradient.To.Y)},
		cgGradientDrawBeforeStart|cgGradientDrawAfterEnd,
	)
	cgContextRestoreGState(c.context)
}

func createCGGradient(gradient *view.LinearGradient) uintptr {
	if gradient == nil || len(gradient.Stops) == 0 || cgGradientCreateWithColorComponents == nil {
		return 0
	}
	stops := append([]view.GradientStop(nil), gradient.Stops...)
	slices.SortStableFunc(stops, func(a, b view.GradientStop) int { return cmp.Compare(a.Offset, b.Offset) })
	components := make([]float64, 0, len(stops)*4)
	locations := make([]float64, len(stops))
	for i, stop := range stops {
		locations[i] = float64(util.Clamp01(stop.Offset))
		color := stop.Color
		components = append(components,
			float64(color.R)/255,
			float64(color.G)/255,
			float64(color.B)/255,
			float64(color.A)/255,
		)
	}
	space := cgColorSpaceCreateDeviceRGB()
	if space == 0 {
		return 0
	}
	defer cgColorSpaceRelease(space)
	result := cgGradientCreateWithColorComponents(space, &components[0], &locations[0], uintptr(len(locations)))
	runtime.KeepAlive(components)
	runtime.KeepAlive(locations)
	return result
}

func cgCapStyle(cap view.LineCap) uint32 {
	switch cap {
	case view.LineCapRound:
		return cgLineCapRound
	case view.LineCapSquare:
		return cgLineCapSquare
	default:
		return cgLineCapButt
	}
}

func cgJoinStyle(join view.LineJoin) uint32 {
	switch join {
	case view.LineJoinRound:
		return cgLineJoinRound
	case view.LineJoinBevel:
		return cgLineJoinBevel
	default:
		return cgLineJoinMiter
	}
}

func scaleCGAlpha(alpha uint8, factor float32) uint8 {
	value := float32(alpha) * util.Clamp01(factor)
	if value <= 0 {
		return 0
	}
	if value >= 255 {
		return 255
	}
	return uint8(value + 0.5)
}

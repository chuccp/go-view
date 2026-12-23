package view

import "math"

func (s *SVG) Draw(c Canvas, rect Rect, current Color, scale float32) {
	if s == nil || c == nil || len(s.shapes) == 0 || rect.Width() <= 0 || rect.Height() <= 0 {
		return
	}
	if scale <= 0 {
		scale = 1
	}
	box := s.ViewBox
	boxWidth, boxHeight := box.Width(), box.Height()
	if boxWidth <= 0 || boxHeight <= 0 {
		return
	}
	fit := min(rect.Width()/boxWidth, rect.Height()/boxHeight)
	if fit <= 0 {
		return
	}
	matrix := Matrix{
		A: fit,
		D: fit,
		E: rect.Left + (rect.Width()-boxWidth*fit)/2 - box.Left*fit,
		F: rect.Top + (rect.Height()-boxHeight*fit)/2 - box.Top*fit,
	}
	for _, shape := range s.shapes {
		drawSVGShape(c, shape, matrix, current, scale)
	}
}

func drawSVGShape(c Canvas, shape svgShape, viewMatrix Matrix, current Color, scale float32) {
	style := shape.style
	shapeMatrix := composeSVGMatrices(viewMatrix, shape.matrix)
	geometry := shape.path.Transform(shapeMatrix)
	viewBounds, _ := shape.path.Bounds()
	opacity := style.opacity
	if opacity <= 0 {
		return
	}
	if !style.fill.none {
		if paint, ok := svgBrushPaint(style.fill, style.fillOpacity*opacity, current, viewBounds, shapeMatrix); ok {
			FillPathScaled(c, geometry, paint, scale)
		}
	}
	if !style.stroke.none && style.strokeWidth > 0 {
		if paint, ok := svgBrushPaint(style.stroke, style.strokeOpacity*opacity, current, viewBounds, shapeMatrix); ok {
			scaleFactor := shapeMatrix.A*shapeMatrix.D - shapeMatrix.B*shapeMatrix.C
			if scaleFactor < 0 {
				scaleFactor = -scaleFactor
			}
			paint.StrokeWidth = style.strokeWidth * float32(math.Sqrt(float64(scaleFactor)))
			paint.LineCap = style.lineCap
			paint.LineJoin = style.lineJoin
			StrokePathScaled(c, geometry, paint, scale)
		}
	}
}

func svgBrushPaint(brush svgBrush, opacity float32, current Color, viewBounds Rect, matrix Matrix) (Paint, bool) {
	if brush.none || opacity <= 0 {
		return Paint{}, false
	}
	if brush.gradient != nil {
		gradient := resolveSVGGradient(brush.gradient, viewBounds, matrix)
		if gradient == nil {
			return Paint{}, false
		}
		stops := make([]GradientStop, len(gradient.Stops))
		for i, stop := range gradient.Stops {
			stops[i] = GradientStop{Offset: stop.Offset, Color: stop.Color.Alpha(opacity)}
		}
		gradient.Stops = stops
		return Paint{Gradient: gradient}, true

	}
	color := brush.color
	if brush.current {
		color = current
	}
	color = color.Alpha(opacity)
	return Paint{Color: color}, true
}

func resolveSVGGradient(gradient *svgGradient, bounds Rect, matrix Matrix) *LinearGradient {
	if gradient == nil || len(gradient.stops) == 0 {
		return nil
	}
	from := Point{X: gradient.x1, Y: gradient.y1}
	to := Point{X: gradient.x2, Y: gradient.y2}
	if gradient.units != "userSpaceOnUse" {
		fx1, fy1 := gradient.x1, gradient.y1
		fx2, fy2 := gradient.x2, gradient.y2
		if gradient.pctX1 {
			fx1 /= 100
		}
		if gradient.pctY1 {
			fy1 /= 100
		}
		if gradient.pctX2 {
			fx2 /= 100
		}
		if gradient.pctY2 {
			fy2 /= 100
		}
		from = Point{X: bounds.Left + fx1*bounds.Width(), Y: bounds.Top + fy1*bounds.Height()}
		to = Point{X: bounds.Left + fx2*bounds.Width(), Y: bounds.Top + fy2*bounds.Height()}
	} else {
		if gradient.pctX1 {
			from.X = bounds.Left + gradient.x1/100*bounds.Width()
		}
		if gradient.pctY1 {
			from.Y = bounds.Top + gradient.y1/100*bounds.Height()
		}
		if gradient.pctX2 {
			to.X = bounds.Left + gradient.x2/100*bounds.Width()
		}
		if gradient.pctY2 {
			to.Y = bounds.Top + gradient.y2/100*bounds.Height()
		}
	}
	transformedFrom := Point{X: matrix.A*from.X + matrix.C*from.Y + matrix.E, Y: matrix.B*from.X + matrix.D*from.Y + matrix.F}
	transformedTo := Point{X: matrix.A*to.X + matrix.C*to.Y + matrix.E, Y: matrix.B*to.X + matrix.D*to.Y + matrix.F}
	return &LinearGradient{From: transformedFrom, To: transformedTo, Stops: append([]GradientStop(nil), gradient.stops...)}
}

// Icon draws an SVG at the view's size, using its text color for

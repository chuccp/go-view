package view

import "math"

// strokeLine draws a line as a run of small rectangles. The public Canvas
// stays small; widgets such as window controls use this for diagonals.
func strokeLine(c Canvas, x1, y1, x2, y2, width float32, color Color) {
	if c == nil || width <= 0 || color.A == 0 {
		return
	}
	dx, dy := x2-x1, y2-y1
	steps := int(max(absf(dx), absf(dy)) * 2)
	if steps < 1 {
		steps = 1
	}
	half := width / 2
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		x := x1 + dx*t
		y := y1 + dy*t
		c.DrawRect(
			Rect{Left: x - half, Top: y - half, Right: x + half, Bottom: y + half},
			Paint{Color: color},
		)
	}
}

// strokeOutline draws a rectangle outline using four filled bars.
func strokeOutline(c Canvas, r Rect, width float32, color Color) {
	if c == nil || width <= 0 || color.A == 0 {
		return
	}
	p := Paint{Color: color}
	c.DrawRect(Rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Top + width}, p)
	c.DrawRect(Rect{Left: r.Left, Top: r.Bottom - width, Right: r.Right, Bottom: r.Bottom}, p)
	c.DrawRect(Rect{Left: r.Left, Top: r.Top + width, Right: r.Left + width, Bottom: r.Bottom - width}, p)
	c.DrawRect(Rect{Left: r.Right - width, Top: r.Top + width, Right: r.Right, Bottom: r.Bottom - width}, p)
}

// drawDashedRoundRect approximates a dashed rounded outline with short
// straight strokes. Canvas intentionally stays small and has no line-dash
// primitive, so widgets can request a dashed border without renderer changes.
func drawDashedRoundRect(c Canvas, r Rect, radius, dash, gap float32, paint Paint) {
	if c == nil || r.Width() <= 0 || r.Height() <= 0 || paint.Color.A == 0 {
		return
	}
	radius = clampFloat(radius, 0, min(r.Width(), r.Height())/2)
	points := roundedOutlinePoints(r, radius)
	if len(points) < 2 {
		return
	}
	period := dash + gap
	distance := float32(0)
	drawing := true
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		segment := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
		if segment <= 0 {
			continue
		}
		position := distance
		distance += segment
		phase := float32(math.Mod(float64(position), float64(period)))
		nextDrawing := phase < dash
		if drawing && nextDrawing {
			strokeLine(c, a.X, a.Y, b.X, b.Y, paint.StrokeWidth, paint.Color)
		}
		drawing = nextDrawing
	}
}

func roundedOutlinePoints(r Rect, radius float32) []Point {
	const step = 2
	points := make([]Point, 0, 256)
	appendLine := func(x1, y1, x2, y2 float32) {
		dx, dy := x2-x1, y2-y1
		length := float32(math.Hypot(float64(dx), float64(dy)))
		count := max(int(math.Ceil(float64(length/step))), 1)
		for i := 0; i <= count; i++ {
			t := float32(i) / float32(count)
			points = append(points, Point{X: x1 + dx*t, Y: y1 + dy*t})
		}
	}
	appendArc := func(cx, cy, start, end float32) {
		length := absf(end-start) * radius
		count := max(int(math.Ceil(float64(length/step))), 3)
		for i := 0; i <= count; i++ {
			t := start + (end-start)*float32(i)/float32(count)
			points = append(points, Point{
				X: cx + radius*float32(math.Cos(float64(t))),
				Y: cy + radius*float32(math.Sin(float64(t))),
			})
		}
	}
	if radius <= 0 {
		appendLine(r.Left, r.Top, r.Right, r.Top)
		appendLine(r.Right, r.Top, r.Right, r.Bottom)
		appendLine(r.Right, r.Bottom, r.Left, r.Bottom)
		appendLine(r.Left, r.Bottom, r.Left, r.Top)
		return points
	}
	const halfPi = float32(math.Pi / 2)
	appendLine(r.Left+radius, r.Top, r.Right-radius, r.Top)
	appendArc(r.Right-radius, r.Top+radius, -halfPi, 0)
	appendLine(r.Right, r.Top+radius, r.Right, r.Bottom-radius)
	appendArc(r.Right-radius, r.Bottom-radius, 0, halfPi)
	appendLine(r.Right-radius, r.Bottom, r.Left+radius, r.Bottom)
	appendArc(r.Left+radius, r.Bottom-radius, halfPi, 2*halfPi)
	appendLine(r.Left, r.Bottom-radius, r.Left, r.Top+radius)
	appendArc(r.Left+radius, r.Top+radius, 2*halfPi, 3*halfPi)
	return points
}

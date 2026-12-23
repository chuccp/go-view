package view

// ChartType selects the chart representation.
type ChartType uint8

const (
	ChartBar ChartType = iota
	ChartLine
)

// ChartSeries is one named chart data series.
type ChartSeries struct {
	Name   string
	Color  Color
	Values []float32
}

// Chart draws simple bar or line series.
type Chart struct {
	*View
	series []ChartSeries
	labels []string
	max    float32
	kind   ChartType
}

// NewChart creates a bar chart.
func NewChart(ctx Context) *Chart {
	c := &Chart{}
	c.View = NewCustomView(ctx, c)
	c.SetMinimumHeight(160)
	c.SetAccessibilityRole(AccessibilityGroup)
	return c
}

// SetSeries replaces chart data.
func (c *Chart) SetSeries(series ...ChartSeries) *Chart {
	if c == nil {
		return nil
	}
	c.series = append([]ChartSeries(nil), series...)
	c.Invalidate()
	return c
}

// SetLabels sets x-axis labels.
func (c *Chart) SetLabels(labels ...string) *Chart {
	if c == nil {
		return nil
	}
	c.labels = append([]string(nil), labels...)
	c.Invalidate()
	return c
}

// SetMax sets the value-axis maximum. Zero selects automatic max.
func (c *Chart) SetMax(maximum float32) *Chart {
	if c != nil {
		c.max = maximum
		c.Invalidate()
	}
	return c
}

// SetType changes bar/line rendering.
func (c *Chart) SetType(kind ChartType) *Chart {
	if c != nil {
		c.kind = kind
		c.Invalidate()
	}
	return c
}

func (c *Chart) chartMax() float32 {
	if c.max > 0 {
		return c.max
	}
	var maximum float32
	for _, series := range c.series {
		for _, value := range series.Values {
			maximum = max(maximum, value)
		}
	}
	if maximum <= 0 {
		maximum = 1
	}
	return maximum
}

// DrawContent implements Drawer.
func (c *Chart) DrawContent(v *View, canvas Canvas, bounds Rect) {
	if c == nil || v == nil || canvas == nil || len(c.series) == 0 {
		return
	}
	theme := v.Theme()
	plot := bounds.Inset(Insets{Left: 8, Top: 8, Right: 8, Bottom: 24})
	if plot.Width() <= 0 || plot.Height() <= 0 {
		return
	}
	paint := Paint{Color: theme.TextMuted, TextSize: max(10, v.resolvedFontSize()-2)}
	for line := 0; line <= 4; line++ {
		y := plot.Top + plot.Height()*float32(line)/4
		canvas.DrawRect(Rect{Left: plot.Left, Top: y, Right: plot.Right, Bottom: y + 1}, Paint{Color: theme.Border.Alpha(0.35)})
	}
	pointCount := 0
	for _, series := range c.series {
		pointCount = max(pointCount, len(series.Values))
	}
	if pointCount == 0 {
		return
	}
	slot := plot.Width() / float32(pointCount)
	maximum := c.chartMax()
	for seriesIndex, series := range c.series {
		color := series.Color
		if color.A == 0 {
			color = theme.Accent
		}
		if c.kind == ChartLine {
			var previous Rect
			for index, value := range series.Values {
				x := plot.Left + slot*(float32(index)+0.5)
				y := plot.Bottom - plot.Height()*clampFloat(value/maximum, 0, 1)
				point := Rect{Left: x - 3, Top: y - 3, Right: x + 3, Bottom: y + 3}
				canvas.DrawRoundRect(point, 3, Paint{Color: color})
				if index > 0 {
					drawChartSegment(canvas, previous, point, color)
				}
				previous = point
			}
			continue
		}
		groupWidth := slot * 0.72
		barWidth := groupWidth / float32(len(c.series))
		for index, value := range series.Values {
			height := plot.Height() * clampFloat(value/maximum, 0, 1)
			left := plot.Left + slot*float32(index) + slot*0.14 + barWidth*float32(seriesIndex)
			canvas.DrawRoundRect(Rect{
				Left: left, Top: plot.Bottom - height,
				Right: left + max(barWidth-2, 1), Bottom: plot.Bottom,
			}, 3, Paint{Color: color})
		}
	}
	for index, label := range c.labels {
		if index >= pointCount {
			break
		}
		x := plot.Left + slot*(float32(index)+0.5)
		size := canvas.MeasureText(label, paint)
		canvas.DrawText(label, x-size.Width/2, bounds.Bottom-6, paint)
	}
}

func drawChartSegment(canvas Canvas, from, to Rect, color Color) {
	x1 := (from.Left + from.Right) / 2
	y1 := (from.Top + from.Bottom) / 2
	x2 := (to.Left + to.Right) / 2
	y2 := (to.Top + to.Bottom) / 2
	steps := int(max(absf(x2-x1), absf(y2-y1)))
	if steps <= 0 {
		return
	}
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		x := x1 + (x2-x1)*t
		y := y1 + (y2-y1)*t
		canvas.DrawRect(Rect{Left: x - 0.75, Top: y - 0.75, Right: x + 0.75, Bottom: y + 0.75}, Paint{Color: color})
	}
}

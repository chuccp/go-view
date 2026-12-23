package view

type Icon struct {
	*View
	svg      *SVG
	color    Color
	colorSet bool
}

// NewIcon creates an SVG icon view. Call SetSize or let layout stretch it.
func NewIcon(ctx Context, svg *SVG) *Icon {
	icon := &Icon{svg: svg}
	icon.View = NewCustomView(ctx, icon)
	icon.SetMinimumWidth(16)
	icon.SetMinimumHeight(16)
	return icon
}

// SetSVG replaces the icon.
func (i *Icon) SetSVG(svg *SVG) *Icon {
	if i != nil {
		i.svg = svg
		i.Invalidate()
	}
	return i
}

// SetColor fixes the color used for currentColor.
func (i *Icon) SetColor(color Color) *Icon {
	if i != nil {
		i.color = color
		i.colorSet = true
		i.Invalidate()
	}
	return i
}

// ClearColor returns to the view's text color.
func (i *Icon) ClearColor() *Icon {
	if i != nil {
		i.colorSet = false
		i.Invalidate()
	}
	return i
}

// MeasureContent reports the intrinsic icon size when no size is set.
func (i *Icon) MeasureContent(v *View, _ Canvas, _, _ MeasureSpec) Size {
	if i == nil || i.svg == nil {
		return Size{Width: 16, Height: 16}
	}
	width, height := i.svg.Width, i.svg.Height
	if width <= 0 {
		width = i.svg.ViewBox.Width()
	}
	if height <= 0 {
		height = i.svg.ViewBox.Height()
	}
	if width <= 0 {
		width = 16
	}
	if height <= 0 {
		height = 16
	}
	return Size{Width: width, Height: height}
}

// DrawContent renders the SVG.
func (i *Icon) DrawContent(v *View, c Canvas, bounds Rect) {
	if i == nil || i.svg == nil || v == nil || c == nil {
		return
	}
	color := i.color
	if !i.colorSet {
		color = v.resolvedTextColor()
	}
	i.svg.Draw(c, Rect{Right: bounds.Width(), Bottom: bounds.Height()}, color, v.Density())
}

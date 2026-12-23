package view

// FrameLayout stacks children on top of each other.
type FrameLayout struct {
	*ViewGroup
	gravity Gravity
}

// NewFrameLayout creates an empty frame layout.
func NewFrameLayout(ctx Context) *FrameLayout {
	f := &FrameLayout{}
	f.ViewGroup = NewCustomViewGroup(ctx, f)
	return f
}

// SetGravity sets the default child gravity.
func (f *FrameLayout) SetGravity(g Gravity) *FrameLayout {
	f.gravity = g
	f.RequestLayout()
	return f
}

// MeasureContent implements Measurer.
func (f *FrameLayout) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	var out Size
	for _, child := range v.children {
		if child.visibility == Gone || !inLayoutFlow(child) {
			continue
		}
		m := child.lp.Margins
		wSpec := layoutWidthSpec(child, width.Size, m.Horizontal())
		hSpec := layoutHeightSpec(child, height.Size, m.Vertical())
		child.measure(c, wSpec, hSpec)
		out.Width = max(out.Width, child.measuredW+m.Horizontal())
		out.Height = max(out.Height, child.measuredH+m.Vertical())
	}
	return out
}

// LayoutContent implements Layouter.
func (f *FrameLayout) LayoutContent(v *View, bounds Rect) {
	for _, child := range v.children {
		if child.visibility == Gone || !inLayoutFlow(child) {
			child.bounds = Rect{}
			continue
		}
		m := child.lp.Margins
		g := child.lp.Gravity
		if g == 0 {
			g = f.gravity
		}
		x := crossOffset(g, bounds.Width(), child.measuredW, m.Left, m.Right)
		y := crossOffsetVertical(g, bounds.Height(), child.measuredH, m.Top, m.Bottom)
		child.layout(Rect{
			Left:   x,
			Top:    y,
			Right:  x + child.measuredW,
			Bottom: y + child.measuredH,
		})
	}
}

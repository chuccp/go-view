package view

// LinearLayout stacks children in one direction.
type LinearLayout struct {
	*ViewGroup
	orientation Orientation
	gap         float32
	gravity     Gravity
}

// NewLinearLayout creates a vertical or horizontal linear layout.
func NewLinearLayout(ctx Context, orientation Orientation) *LinearLayout {
	l := &LinearLayout{}
	l.ViewGroup = NewCustomViewGroup(ctx, l)
	l.orientation = orientation
	return l
}

// SetOrientation changes the layout direction and requests layout.
func (l *LinearLayout) SetOrientation(o Orientation) *LinearLayout {
	l.orientation = o
	l.RequestLayout()
	return l
}

// SetGap sets the space between children in DIPs.
func (l *LinearLayout) SetGap(dp float32) *LinearLayout {
	l.gap = dp
	l.RequestLayout()
	return l
}

// Gap is a chain alias for SetGap.
func (l *LinearLayout) Gap(dp float32) *LinearLayout { return l.SetGap(dp) }

// SetGravity sets where children are placed inside the layout.
func (l *LinearLayout) SetGravity(g Gravity) *LinearLayout {
	l.gravity = g
	l.RequestLayout()
	return l
}

func axisSpec(available, want, margin float32) MeasureSpec {
	available -= margin
	if available < 0 {
		available = 0
	}
	switch {
	case want > 0:
		return MakeMeasureSpec(want, MeasureExactly)
	case want == MatchParent:
		return MakeMeasureSpec(available, MeasureExactly)
	default:
		return MakeMeasureSpec(available, MeasureAtMost)
	}
}

// MeasureContent implements Measurer.
func (l *LinearLayout) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	availW, availH := width.Size, height.Size

	visible := 0
	var weightTotal, usedMain, cross float32
	for _, child := range v.children {
		if child.visibility != Gone && inLayoutFlow(child) {
			visible++
		}
	}
	if visible > 1 {
		usedMain = l.gap * float32(visible-1)
	}

	// First pass: non-weighted children decide their natural size and the
	// space left for weighted children.
	for _, child := range v.children {
		if child.visibility == Gone || !inLayoutFlow(child) {
			continue
		}
		m := child.lp.Margins
		wSpec := layoutWidthSpec(child, availW, m.Horizontal())
		hSpec := layoutHeightSpec(child, availH, m.Vertical())
		child.measure(c, wSpec, hSpec)
		if child.lp.Weight > 0 {
			weightTotal += child.lp.Weight
			continue
		}
		if l.orientation == Vertical {
			usedMain += child.measuredH + m.Vertical()
			cross = max(cross, child.measuredW+m.Horizontal())
		} else {
			usedMain += child.measuredW + m.Horizontal()
			cross = max(cross, child.measuredH+m.Vertical())
		}
	}

	// Second pass: distribute the remaining main-axis space by weight.
	if weightTotal > 0 {
		availMain := availH
		if l.orientation == Horizontal {
			availMain = availW
		}
		remaining := availMain - usedMain
		if remaining < 0 {
			remaining = 0
		}
		for _, child := range v.children {
			if child.visibility == Gone || !inLayoutFlow(child) || child.lp.Weight <= 0 {
				continue
			}
			share := remaining * child.lp.Weight / weightTotal
			m := child.lp.Margins
			wSpec := layoutWidthSpec(child, availW, m.Horizontal())
			hSpec := layoutHeightSpec(child, availH, m.Vertical())
			if l.orientation == Vertical {
				want := share - m.Vertical()
				if want < 0 {
					want = 0
				}
				hSpec = MakeMeasureSpec(want, MeasureExactly)
			} else {
				want := share - m.Horizontal()
				if want < 0 {
					want = 0
				}
				wSpec = MakeMeasureSpec(want, MeasureExactly)
			}
			child.measure(c, wSpec, hSpec)
			if l.orientation == Vertical {
				usedMain += child.measuredH + m.Vertical()
				cross = max(cross, child.measuredW+m.Horizontal())
			} else {
				usedMain += child.measuredW + m.Horizontal()
				cross = max(cross, child.measuredH+m.Vertical())
			}
		}
	}

	if l.orientation == Vertical {
		return Size{Width: cross, Height: usedMain}
	}
	return Size{Width: usedMain, Height: cross}
}

// LayoutContent implements Layouter.
func (l *LinearLayout) LayoutContent(v *View, bounds Rect) {
	availMain := bounds.Height()
	if l.orientation == Horizontal {
		availMain = bounds.Width()
	}

	var total float32
	first := true
	for _, child := range v.children {
		if child.visibility == Gone || !inLayoutFlow(child) {
			continue
		}
		if !first {
			total += l.gap
		}
		first = false
		if l.orientation == Vertical {
			total += child.measuredH + child.lp.Margins.Vertical()
		} else {
			total += child.measuredW + child.lp.Margins.Horizontal()
		}
	}

	var offset float32
	if total < availMain {
		switch {
		case l.orientation == Vertical && l.gravity&GravityCenterVertical == GravityCenterVertical:
			offset = (availMain - total) / 2
		case l.orientation == Vertical && l.gravity&GravityBottom != 0:
			offset = availMain - total
		case l.orientation == Horizontal && l.gravity&GravityCenterHorizontal == GravityCenterHorizontal:
			offset = (availMain - total) / 2
		case l.orientation == Horizontal && l.gravity&GravityRight != 0:
			offset = availMain - total
		}
	}

	main := offset
	first = true
	for _, child := range v.children {
		if child.visibility == Gone || !inLayoutFlow(child) {
			child.bounds = Rect{}
			continue
		}
		if !first {
			main += l.gap
		}
		first = false
		m := child.lp.Margins
		g := child.lp.Gravity
		if g == 0 {
			g = l.gravity
		}

		var w, h, x, y float32
		if l.orientation == Vertical {
			w, h = child.measuredW, child.measuredH
			main += m.Top
			x = crossOffset(g, bounds.Width(), w, m.Left, m.Right)
			y = main
		} else {
			w, h = child.measuredW, child.measuredH
			main += m.Left
			x = main
			y = crossOffsetVertical(g, bounds.Height(), h, m.Top, m.Bottom)
		}
		child.layout(Rect{Left: x, Top: y, Right: x + w, Bottom: y + h})
		if l.orientation == Vertical {
			main += h + m.Bottom
		} else {
			main += w + m.Right
		}
	}
}

func crossOffset(g Gravity, available, size, marginStart, marginEnd float32) float32 {
	switch {
	case g&GravityCenterHorizontal == GravityCenterHorizontal:
		return (available-size)/2 + (marginStart-marginEnd)/2
	case g&GravityRight != 0:
		return available - size - marginEnd
	default:
		return marginStart
	}
}

func crossOffsetVertical(g Gravity, available, size, marginStart, marginEnd float32) float32 {
	switch {
	case g&GravityCenterVertical == GravityCenterVertical:
		return (available-size)/2 + (marginStart-marginEnd)/2
	case g&GravityBottom != 0:
		return available - size - marginEnd
	default:
		return marginStart
	}
}

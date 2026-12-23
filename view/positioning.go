package view

import "sort"

// SetPositionMode selects normal flow, independent, Window-relative, or
// scroll-clamped placement.
func (v *View) SetPositionMode(mode PositionMode) *View {
	if v == nil {
		return nil
	}
	if v.lp.Position == mode {
		return v
	}
	v.lp.Position = mode
	v.RequestLayout()
	if v.parent != nil {
		v.parent.View.RequestComposition()
	}
	return v
}

// SetPositionOffsets sets optional edges for a positioned View. An unset
// Length leaves that edge unspecified.
func (v *View) SetPositionOffsets(left, top, right, bottom Length) *View {
	if v == nil {
		return nil
	}
	v.lp.PositionOffsets = PositionOffsets{
		Left: left, Top: top, Right: right, Bottom: bottom,
	}
	v.RequestLayout()
	return v
}

// SetPositionArea makes this View the coordinate area used by independent
// positioned descendants. The Window content root is always a positioning
// area.
func (v *View) SetPositionArea(enabled bool) *View {
	if v == nil {
		return nil
	}
	v.lp.PositionArea = enabled
	v.RequestLayout()
	return v
}

// SetLayerOrder changes paint and hit order without changing tree order.
func (v *View) SetLayerOrder(order int) *View {
	if v == nil {
		return nil
	}
	if v.lp.LayerOrder == order {
		return v
	}
	v.lp.LayerOrder = order
	if v.parent != nil {
		v.parent.View.layerChildren = nil
		v.parent.View.RequestComposition()
	} else {
		v.RequestComposition()
	}
	return v
}

// SetArrangementOrder changes the order used by Flex and Grid placement
// without changing tree order.
func (v *View) SetArrangementOrder(order int) *View {
	if v == nil {
		return nil
	}
	if v.lp.ArrangementOrder == order {
		return v
	}
	v.lp.ArrangementOrder = order
	if v.parent != nil {
		v.parent.View.arrangedChildren = nil
	}
	v.RequestLayout()
	return v
}

func inLayoutFlow(v *View) bool {
	return v == nil || v.lp.Position == PositionFlow
}

func subtreeHasFreePosition(v *View) bool {
	if v == nil {
		return false
	}
	if v.lp.Position == PositionIndependent || v.lp.Position == PositionWindow {
		return true
	}
	for _, child := range v.children {
		if subtreeHasFreePosition(child) {
			return true
		}
	}
	return false
}

func subtreeAllowsOutside(v *View) bool {
	if v == nil {
		return false
	}
	if v.lp.Position == PositionIndependent || v.lp.Position == PositionWindow ||
		v.overflowX == OverflowVisible || v.overflowY == OverflowVisible {
		return true
	}
	for _, child := range v.children {
		if subtreeAllowsOutside(child) {
			return true
		}
	}
	return false
}

func isPositioningArea(v *View) bool {
	if v == nil {
		return false
	}
	if v.lp.PositionArea {
		return true
	}
	return v.root != nil && v.root.content == v
}

func (v *View) orderedLayerChildren() []*View {
	if v == nil {
		return nil
	}
	if len(v.layerChildren) == len(v.children) {
		return v.layerChildren
	}
	ordered := append([]*View(nil), v.children...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].lp.LayerOrder < ordered[j].lp.LayerOrder
	})
	v.layerChildren = ordered
	return ordered
}

func (v *View) orderedArrangementChildren() []*View {
	if v == nil {
		return nil
	}
	if len(v.arrangedChildren) == len(v.children) {
		return v.arrangedChildren
	}
	ordered := append([]*View(nil), v.children...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].lp.ArrangementOrder < ordered[j].lp.ArrangementOrder
	})
	v.arrangedChildren = ordered
	return ordered
}

func (v *View) measurePositionedDescendants(c Canvas) {
	if v == nil || !isPositioningArea(v) {
		return
	}
	v.measurePositionedInSubtree(c, v)
}

func (area *View) measurePositionedInSubtree(c Canvas, node *View) {
	for _, child := range node.children {
		switch child.lp.Position {
		case PositionIndependent:
			content := area.contentSize()
			area.measurePositionedChild(c, child, content.Width, content.Height)
		case PositionWindow:
			width, height := area.windowDimensions()
			if width <= 0 {
				width = area.contentSize().Width
			}
			if height <= 0 {
				height = area.contentSize().Height
			}
			area.measurePositionedChild(c, child, width, height)
		case PositionScrollClamped:
			// The nearest ScrollView owns this child.
		case PositionFlow:
			if isPositioningArea(child) {
				continue
			}
			area.measurePositionedInSubtree(c, child)
		}
	}
}

func (v *View) measurePositionedChild(
	c Canvas,
	child *View,
	areaWidth, areaHeight float32,
) {
	if child == nil || child.visibility == Gone {
		return
	}
	margins := child.lp.Margins
	offsets := child.lp.PositionOffsets
	left, hasLeft := positionedOffset(offsets.Left, areaWidth, child)
	right, hasRight := positionedOffset(offsets.Right, areaWidth, child)
	top, hasTop := positionedOffset(offsets.Top, areaHeight, child)
	bottom, hasBottom := positionedOffset(offsets.Bottom, areaHeight, child)

	widthSpec := layoutWidthSpec(child, areaWidth, margins.Horizontal())
	if hasLeft && hasRight && !hasExplicitAxisSize(child, true) {
		width := max(areaWidth-left-right-margins.Horizontal(), 0)
		widthSpec = MakeMeasureSpec(width, MeasureExactly).
			withAvailable(max(areaWidth-margins.Horizontal(), 0))
	}
	heightSpec := layoutHeightSpec(child, areaHeight, margins.Vertical())
	if hasTop && hasBottom && !hasExplicitAxisSize(child, false) {
		height := max(areaHeight-top-bottom-margins.Vertical(), 0)
		heightSpec = MakeMeasureSpec(height, MeasureExactly).
			withAvailable(max(areaHeight-margins.Vertical(), 0))
	}
	child.measure(c, widthSpec, heightSpec)
}

func positionedOffset(length Length, areaExtent float32, v *View) (float32, bool) {
	if !length.isSet() {
		return 0, false
	}
	value, _ := resolveViewLength(length, 0, areaExtent, v)
	return value, true
}

func hasExplicitAxisSize(v *View, horizontal bool) bool {
	if v == nil {
		return false
	}
	if horizontal {
		return v.lp.WidthLength.isSet() || v.lp.Width != WrapContent
	}
	return v.lp.HeightLength.isSet() || v.lp.Height != WrapContent
}

func (v *View) layoutPositionedDescendants() {
	if v == nil || !isPositioningArea(v) {
		return
	}
	v.layoutPositionedInSubtree(v)
}

func (area *View) layoutPositionedInSubtree(node *View) {
	for _, child := range node.children {
		switch child.lp.Position {
		case PositionIndependent:
			content := area.contentSize()
			originX, originY := layoutOrigin(area)
			originX += area.padding.Left
			originY += area.padding.Top
			area.placePositionedChild(child, originX, originY, content.Width, content.Height, false)
		case PositionWindow:
			width, height := area.windowDimensions()
			if width <= 0 {
				width = area.root.width
			}
			if height <= 0 {
				height = area.root.height
			}
			area.placePositionedChild(child, 0, 0, width, height, true)
		case PositionScrollClamped:
			// PositionScrollClamped is resolved by ScrollView.LayoutContent.
		case PositionFlow:
			if isPositioningArea(child) {
				continue
			}
			area.layoutPositionedInSubtree(child)
		}
	}
}

func (v *View) placePositionedChild(
	child *View,
	areaX, areaY, areaWidth, areaHeight float32,
	windowSpace bool,
) {
	if child == nil || child.visibility == Gone {
		return
	}
	margins := child.lp.Margins
	offsets := child.lp.PositionOffsets
	left, hasLeft := positionedOffset(offsets.Left, areaWidth, child)
	right, hasRight := positionedOffset(offsets.Right, areaWidth, child)
	top, hasTop := positionedOffset(offsets.Top, areaHeight, child)
	bottom, hasBottom := positionedOffset(offsets.Bottom, areaHeight, child)

	x := margins.Left
	if hasLeft {
		x = left + margins.Left
	} else if hasRight {
		x = areaWidth - right - child.measuredW - margins.Right
	}
	y := margins.Top
	if hasTop {
		y = top + margins.Top
	} else if hasBottom {
		y = areaHeight - bottom - child.measuredH - margins.Bottom
	}
	v.layoutChildAtVisualPosition(child, areaX+x, areaY+y, windowSpace)
}

func (v *View) layoutChildAtWindowPosition(child *View, x, y float32) {
	v.layoutChildAtVisualPosition(child, x, y, false)
}

func (v *View) layoutChildAtVisualPosition(child *View, x, y float32, windowSpace bool) {
	parent := child.parentView()
	if parent != nil && windowSpace {
		content := parent.absoluteMatrix().
			Multiply(TranslationMatrix(parent.padding.Left, parent.padding.Top))
		if inverse, ok := content.Invert(); ok {
			x, y = inverse.TransformPoint(x, y)
			child.layout(Rect{
				Left: x, Top: y,
				Right: x + child.measuredW, Bottom: y + child.measuredH,
			})
			return
		}
	}
	parentX, parentY := layoutOrigin(parent)
	if parent != nil {
		parentX += parent.padding.Left
		parentY += parent.padding.Top
	}
	left, top := x-parentX, y-parentY
	child.layout(Rect{
		Left: left, Top: top,
		Right: left + child.measuredW, Bottom: top + child.measuredH,
	})
}

// layoutOrigin returns the layout coordinate of v, excluding visual transforms.
func layoutOrigin(v *View) (x, y float32) {
	for current := v; current != nil; current = current.parentView() {
		x += current.bounds.Left
		y += current.bounds.Top
		if parent := current.parentView(); parent != nil {
			x += parent.padding.Left
			y += parent.padding.Top
		}
	}
	return x, y
}

func (s *ScrollView) measureClampedDescendants(c Canvas, viewport Size) {
	if s == nil || s.View == nil {
		return
	}
	var walk func(*View)
	walk = func(node *View) {
		for _, child := range node.children {
			if child.lp.Position == PositionScrollClamped {
				s.measurePositionedChild(c, child, viewport.Width, viewport.Height)
				continue
			}
			if child.lp.Position != PositionFlow || isPositioningArea(child) {
				continue
			}
			if _, nested := child.content.(*ScrollView); nested {
				continue
			}
			walk(child)
		}
	}
	walk(s.View)
}

func (s *ScrollView) layoutClampedDescendants(viewport Rect) {
	if s == nil || s.View == nil {
		return
	}
	originX, originY := layoutOrigin(s.View)
	originX += s.padding.Left
	originY += s.padding.Top
	var walk func(*View)
	walk = func(node *View) {
		for _, child := range node.children {
			if child.lp.Position == PositionScrollClamped {
				margins := child.lp.Margins
				offsets := child.lp.PositionOffsets
				left, hasLeft := positionedOffset(offsets.Left, viewport.Width(), child)
				top, hasTop := positionedOffset(offsets.Top, viewport.Height(), child)
				bottom, hasBottom := positionedOffset(offsets.Bottom, viewport.Height(), child)
				if !hasLeft {
					left = margins.Left
				}
				if !hasTop {
					if hasBottom {
						top = viewport.Height() - bottom - child.measuredH - margins.Bottom
					} else {
						top = margins.Top
					}
				}
				visualX := left - s.ScrollX()
				x := clampFloat(visualX, 0, max(viewport.Width()-child.measuredW, 0))
				visualY := top - s.ScrollY()
				y := clampFloat(visualY, 0, max(viewport.Height()-child.measuredH, 0))
				s.layoutChildAtWindowPosition(child, originX+x, originY+y)
				continue
			}
			if child.lp.Position != PositionFlow || isPositioningArea(child) {
				continue
			}
			if _, nested := child.content.(*ScrollView); nested {
				continue
			}
			walk(child)
		}
	}
	walk(s.View)
}

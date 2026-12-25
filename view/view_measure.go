package view

func (v *View) GetWidth() float32 { return v.measuredW }

// GetHeight returns the measured height in DIPs.
func (v *View) GetHeight() float32 { return v.measuredH }

// RequestLayout records the View's requested layout state and requests a
// future frame. It does not measure, lay out, clear caches or draw.
func (v *View) RequestLayout() {
	if v == nil {
		return
	}
	v.stateVersion.Add(1)
	v.layoutDirty = true
	v.layoutSelfDirty = true
	v.layoutSubtreeDirty = true
	if v.responsiveApplying {
		v.measured = false
		return
	}
	if root := v.uiRoot.Load(); root != nil {
		root.requestDirtyView(v, RefreshLayout)
	} else {
		v.pendingRefresh.Or(uint32(RefreshLayout))
	}
}

// Invalidate records that the View's state needs a future repaint. It does not
// modify display caches or draw immediately.
func (v *View) Invalidate() {
	if v == nil {
		return
	}
	v.stateVersion.Add(1)
	if v.responsiveApplying {
		return
	}
	if root := v.uiRoot.Load(); root != nil {
		root.requestDirtyView(v, RefreshDraw)
	} else {
		v.pendingRefresh.Or(uint32(RefreshDraw))
	}
}

// InvalidateProperties updates placement and render properties without
// re-recording local draw commands.
func (v *View) InvalidateProperties() {
	if v == nil {
		return
	}
	v.stateVersion.Add(1)
	if v.responsiveApplying {
		return
	}
	if root := v.uiRoot.Load(); root != nil {
		root.requestDirtyView(v, RefreshProperty)
	} else {
		v.pendingRefresh.Or(uint32(RefreshProperty))
	}
}

// RequestComposition rebuilds this view's child composition while retaining
// clean local draw commands.
func (v *View) RequestComposition() {
	if v == nil {
		return
	}
	v.stateVersion.Add(1)
	if v.responsiveApplying {
		v.layerChildren = nil
		v.arrangedChildren = nil
		return
	}
	if root := v.uiRoot.Load(); root != nil {
		root.requestDirtyView(v, RefreshComposition)
	} else {
		v.pendingRefresh.Or(uint32(RefreshComposition))
	}
}

// SetRelayoutBoundary controls whether layout invalidation stops at this view.
func (v *View) SetRelayoutBoundary(enabled bool) *View {
	if v != nil {
		v.relayoutBoundary = enabled
	}
	return v
}

// IsRelayoutBoundary reports whether layout invalidation stops at this view.
func (v *View) IsRelayoutBoundary() bool {
	return v != nil && v.relayoutBoundary
}

// requestStateRefresh marks draw or layout state without touching the View
// tree when the producer runs off the UI thread.
func (v *View) requestStateRefresh(layout bool) {
	if v == nil {
		return
	}
	if layout {
		v.RequestLayout()
	} else {
		v.Invalidate()
	}
}

func (v *View) markInteractionChanged() {
	if v == nil {
		return
	}
	v.commitFlags.Or(uint32(commitInteractionChanged))
	v.Invalidate()
}

// IsShown reports whether the view and all its ancestors are Visible.
func (v *View) IsShown() bool {
	return !walkAncestors(v, func(n *View) bool { return n.visibility != Visible })
}

// IsAttached reports whether the view currently belongs to a Window.
func (v *View) IsAttached() bool { return v != nil && v.root != nil }

func (v *View) isDisabled() bool {
	return walkAncestors(v, func(n *View) bool { return !n.enabled })
}

func (v *View) effectiveAlpha() float32 {
	if v.isDisabled() {
		if v != nil && v.visual != nil && v.visual.styleValid {
			return 1
		}
		return 0.5
	}
	return 1
}

func (v *View) parentView() *View {
	if v == nil || v.parent == nil {
		return nil
	}
	return v.parent.View
}

func (v *View) contentSize() Size {
	w := v.measuredW - v.padding.Horizontal()
	h := v.measuredH - v.padding.Vertical()
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return Size{Width: w, Height: h}
}

func (v *View) contentRect() Rect {
	s := v.contentSize()
	return Rect{Right: s.Width, Bottom: s.Height}
}

func (v *View) measure(c Canvas, width, height MeasureSpec) {
	if v == nil {
		return
	}
	if v.visibility == Gone {
		v.measuredW, v.measuredH = 0, 0
		v.measured = true
		v.layoutRequested = false
		return
	}
	v.applyContainerResponsiveRules()
	if v.visibility == Gone {
		v.measuredW, v.measuredH = 0, 0
		v.measured = true
		v.layoutRequested = false
		return
	}
	padW := v.padding.Horizontal()
	padH := v.padding.Vertical()
	contentW := width.subtract(padW)
	contentH := height.subtract(padH)
	if v.constraintArea {
		constraint := Size{}
		valid := true
		constraint.Width, valid = stableConstraintSize(contentW)
		if valid {
			constraint.Height, valid = stableConstraintSize(contentH)
		}
		if valid && (!v.constraintSizeValid || constraint != v.constraintSize) {
			v.constraintSize = constraint
			v.constraintSizeValid = true
			v.invalidateResponsiveDescendants()
			v.measured = false
		} else if !valid {
			v.constraintSizeValid = false
		}
		if valid {
			v.applyContainerRulesInSubtree()
		}
	}
	if v.measured && v.lastWidthSpec == width && v.lastHeightSpec == height {
		return
	}

	var desired Size
	if m, ok := v.content.(Measurer); ok && c != nil {
		desired = m.MeasureContent(v, c, contentW, contentH)
	}
	if desired.Width < 0 {
		desired.Width = 0
	}
	if desired.Height < 0 {
		desired.Height = 0
	}

	fullW := desired.Width + padW
	fullH := desired.Height + padH
	v.measuredW, v.measuredH = v.constrainMeasurement(fullW, fullH, width, height)
	v.lastWidthSpec, v.lastHeightSpec = width, height
	v.measured = true
	v.layoutRequested = false
	v.measurePositionedDescendants(c)
}

func stableConstraintSize(spec MeasureSpec) (float32, bool) {
	if spec.Mode != MeasureUnspecified {
		return max(spec.Size, 0), true
	}
	if spec.Available > 0 {
		return spec.Available, true
	}
	return 0, false
}

func (v *View) invalidateResponsiveDescendants() {
	if v == nil {
		return
	}
	for _, child := range v.children {
		if child == nil {
			continue
		}
		if child.containerRules != nil {
			child.measured = false
		}
		child.invalidateResponsiveDescendants()
	}
}

func (v *View) layout(bounds Rect) {
	if v == nil {
		return
	}
	if !v.layoutDirty && !v.layoutSubtreeDirty && v.bounds == bounds && v.measured {
		return
	}
	v.bounds = bounds
	if v.visual != nil {
		v.cacheResolvedDrawStyle()
	}
	if l, ok := v.content.(Layouter); ok {
		s := v.contentSize()
		l.LayoutContent(v, Rect{Right: s.Width, Bottom: s.Height})
	}
	v.layoutPositionedDescendants()
	if v.parentView() == nil {
		syncNativeFrameDescendants(v)
	}
	v.layoutDirty = false
	v.layoutSelfDirty = false
	v.layoutSubtreeDirty = false
}

// absoluteBounds returns the view's rectangle in window coordinates.
// BoundsInWindow returns the view's bounds in window DIP coordinates. It is
// zero when the view is not attached to a window.
func (v *View) BoundsInWindow() Rect {
	if v == nil || v.root == nil {
		return Rect{}
	}
	return v.absoluteBounds()
}

func (v *View) absoluteBounds() Rect {
	if v == nil {
		return Rect{}
	}
	return v.absoluteMatrix().TransformRect(Rect{
		Right: v.measuredW, Bottom: v.measuredH,
	})
}

func (v *View) hitTest(x, y float32) *View {
	if v == nil || v.visibility != Visible || v.isDisabled() || v.pointerTransparent {
		return nil
	}
	outsideX := x < 0 || x >= v.measuredW
	outsideY := y < 0 || y >= v.measuredH
	inside := !outsideX && !outsideY
	clippedPoint := (outsideX && v.overflowX != OverflowVisible) ||
		(outsideY && v.overflowY != OverflowVisible)
	cx := x - v.padding.Left
	cy := y - v.padding.Top
	pathOutside := v.clipPath != nil && !v.clipPath.ContainsPoint(cx, cy)
	roundedOutside := v.clipRounded &&
		!RoundedRectContainsPoint(v.contentRect(), NormalizeCornerRadii(v.contentRect(), v.clipRadii), cx, cy)
	maskOutside := v.mask != nil && MaskCoverage(v.mask, v.measuredW, v.measuredH, x, y) < 0.01
	if (clippedPoint || pathOutside || roundedOutside || maskOutside) && !subtreeHasFreePosition(v) {
		return nil
	}
	if inside {
		if overlay, ok := v.content.(PointerOverlay); ok && overlay.HitTestPointerOverlay(v, cx, cy) {
			return v
		}
	}
	children := v.orderedLayerChildren()
	for i := len(children) - 1; i >= 0; i-- {
		child := children[i]
		local := TranslationMatrix(child.bounds.Left, child.bounds.Top).
			Multiply(child.localTransformMatrix())
		b := local.TransformRect(Rect{
			Right: child.measuredW, Bottom: child.measuredH,
		})
		outside := cx < b.Left || cy < b.Top || cx >= b.Right || cy >= b.Bottom
		if (clippedPoint || pathOutside || roundedOutside || outside) && !subtreeAllowsOutside(child) {
			continue
		}
		inverse, ok := local.Invert()
		if !ok {
			continue
		}
		localX, localY := inverse.TransformPoint(cx, cy)
		if h := child.hitTest(localX, localY); h != nil {
			return h
		}
	}
	if !inside {
		return nil
	}
	return v
}

func (v *View) hitTestWindow(x, y float32) *View {
	if v == nil {
		return nil
	}
	inverse, ok := v.absoluteMatrix().Invert()
	if !ok {
		return nil
	}
	localX, localY := inverse.TransformPoint(x, y)
	return v.hitTest(localX, localY)
}

func (v *View) containsWindowPoint(x, y float32) bool {
	if v == nil {
		return false
	}
	inverse, ok := v.absoluteMatrix().Invert()
	if !ok {
		return false
	}
	localX, localY := inverse.TransformPoint(x, y)
	return localX >= 0 && localY >= 0 && localX < v.measuredW && localY < v.measuredH
}

// HitTestPoint resolves the deepest visible descendant at local coordinates.
// It is equivalent to the target selection used during pointer dispatch.
func (v *View) HitTestPoint(x, y float32) *View {
	return v.hitTest(x, y)
}

// SetTranslation moves a view visually without changing its layout bounds.
// Translation is included in hit testing, dirty regions and focus drawing.
func (v *View) SetTranslation(x, y float32) *View {
	if v == nil || v.translationX == x && v.translationY == y {
		return v
	}
	if v.autoTransition.Enabled && v.autoTransitionDepth == 0 {
		target := v.transformSnapshot()
		target.TranslationX, target.TranslationY = x, y
		return v.SetTransform(target)
	}
	if v.autoTransitionDepth == 0 {
		v.clearAutoTransitionTarget()
	}
	if v.root != nil {
		v.root.addDirtyViewBounds(v)
	}
	v.translationX, v.translationY = x, y
	v.transform.TranslationX, v.transform.TranslationY = x, y
	v.InvalidateProperties()
	return v
}

// Translation returns the current visual offset in DIPs.
func (v *View) Translation() (x, y float32) {
	if v == nil {
		return 0, 0
	}
	return v.translationX, v.translationY
}

// SetVisualOverflow declares pixels a custom view may draw outside its bounds.
// The bounds themselves continue to participate in layout unchanged.
func (v *View) SetVisualOverflow(insets Insets) *View {
	if v == nil || v.visualOverflow == insets {
		return v
	}
	if v.root != nil {
		v.root.addDirtyViewBounds(v)
	}
	v.visualOverflow = insets
	v.InvalidateProperties()
	return v
}

// VisualOverflow returns the custom overflow declared for this view.
func (v *View) VisualOverflow() Insets {
	if v == nil {
		return Insets{}
	}
	return v.visualOverflow
}

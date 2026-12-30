package view

import "time"

// ScrollView hosts one scrollable child. It clips the child to its content
// area and shares bounded two-axis behavior with ScrollRegion.
type ScrollView struct {
	*ViewGroup
	region              *ScrollRegion
	scrollbar           *Scrollbar
	horizontalScrollbar *Scrollbar
	panning             bool
	panEnabled          bool
	panStart            Point
	panOrigin           Point
	panLast             time.Time
	panVelocity         Point
	updatingMetrics     bool
}

type scrollViewportAware interface {
	setScrollViewport(top, height float32)
}

func enclosingScrollView(v *View) *ScrollView {
	for current := v.parentView(); current != nil; current = current.parentView() {
		if scroll, ok := current.content.(*ScrollView); ok {
			return scroll
		}
	}
	return nil
}

func scrollDocumentY(v *View, scroll *ScrollView, y float32) float32 {
	if v == nil || scroll == nil || scroll.View == nil {
		return y
	}
	current := v
	for current != nil && current.parentView() != scroll.View {
		y += current.bounds.Top + current.padding.Top
		current = current.parentView()
	}
	if current == nil {
		return y
	}
	return y + current.bounds.Top + current.padding.Top + scroll.ScrollY()
}

func revealInScrollView(v *View, top, bottom float32) bool {
	scroll := enclosingScrollView(v)
	if scroll == nil {
		return false
	}
	top = scrollDocumentY(v, scroll, top)
	bottom = scrollDocumentY(v, scroll, bottom)
	scroll.revealY(top, bottom)
	return true
}

// NewScrollView creates a vertical scroll container with a visible scrollbar.
func NewScrollView(ctx Context) *ScrollView {
	options := ScrollbarOptions{Visible: true, Interactive: true, Width: 8}
	s := &ScrollView{
		region:              NewScrollRegion(),
		scrollbar:           NewScrollbar(options),
		horizontalScrollbar: NewScrollbar(options),
	}
	s.ViewGroup = NewCustomViewGroup(ctx, s)
	s.SetFocusable(true)
	s.region.SetOnChanged(func(ScrollMetrics) {
		if s.View == nil || s.updatingMetrics {
			return
		}
		s.RequestLayout()
		// A scroll moves every descendant without changing this viewport's
		// bounds. Partial damage can then leave stale fragments at the old
		// offsets (visible as duplicated/misaligned cards, especially on the
		// software renderer). Scrolling is already a full-viewport change;
		// repaint the entire frame so old and new positions cannot mix.
		if root := s.View.root; root != nil {
			root.markFullDirty()
		}
		s.Invalidate()
	})
	return s
}

// SetScrollbarVisible controls the overlay scrollbar. The default is true.
func (s *ScrollView) SetScrollbarVisible(visible bool) *ScrollView {
	if s != nil {
		options := s.scrollbar.Options()
		options.Visible = visible
		s.scrollbar.SetOptions(options)
		s.horizontalScrollbar.SetOptions(options)
		s.Invalidate()
	}
	return s
}

// SetScrollbar replaces the scrollbar options.
func (s *ScrollView) SetScrollbar(options ScrollbarOptions) *ScrollView {
	if s != nil {
		s.scrollbar = NewScrollbar(options)
		s.horizontalScrollbar = NewScrollbar(options)
		s.Invalidate()
	}
	return s
}

// SetScrollbarWidth sets the scrollbar thickness in DIPs.
func (s *ScrollView) SetScrollbarWidth(dp float32) *ScrollView {
	if s != nil && dp > 0 {
		options := s.scrollbar.Options()
		options.Width = dp
		s.scrollbar.SetOptions(options)
		s.horizontalScrollbar.SetOptions(options)
		s.Invalidate()
	}
	return s
}

// SetScrollStep sets the wheel distance per notch in DIPs.
func (s *ScrollView) SetScrollStep(dp float32) *ScrollView {
	if s != nil {
		s.region.SetStep(dp)
	}
	return s
}

// SetScrollAxes enables vertical, horizontal or two-axis scrolling.
func (s *ScrollView) SetScrollAxes(axes ScrollAxes) *ScrollView {
	if s != nil {
		s.region.SetAxes(axes)
		s.RequestLayout()
		s.Invalidate()
	}
	return s
}

// SetScrollPhysics configures inertia and snap behavior.
func (s *ScrollView) SetScrollPhysics(physics ScrollPhysics) *ScrollView {
	if s != nil {
		s.region.SetPhysics(physics)
		s.RequestLayout()
		s.Invalidate()
	}
	return s
}

// SetPanEnabled controls direct mouse dragging of content. It is disabled by
// default so child clicks retain their normal behavior.
func (s *ScrollView) SetPanEnabled(enabled bool) *ScrollView {
	if s != nil {
		s.panEnabled = enabled
		if !enabled {
			s.panning = false
		}
	}
	return s
}

// ScrollRegion exposes the shared retained scroll state.
func (s *ScrollView) ScrollRegion() *ScrollRegion {
	if s == nil {
		return nil
	}
	return s.region
}

// ScrollMetrics returns the current viewport, content and offsets.
func (s *ScrollView) ScrollMetrics() ScrollMetrics {
	if s == nil || s.region == nil {
		return ScrollMetrics{}
	}
	return s.region.Metrics()
}

// ScrollX returns the current horizontal scroll offset in DIPs.
func (s *ScrollView) ScrollX() float32 {
	if s == nil || s.region == nil {
		return 0
	}
	return s.region.Offset().X
}

// ScrollY returns the current scroll offset in DIPs.
func (s *ScrollView) ScrollY() float32 {
	if s == nil || s.region == nil {
		return 0
	}
	return s.region.Offset().Y
}

// MaxScrollX returns the maximum horizontal scroll offset.
func (s *ScrollView) MaxScrollX() float32 {
	if s == nil || s.region == nil {
		return 0
	}
	return s.region.Metrics().MaxOffset.X
}

// MaxScrollY returns the current maximum vertical scroll offset. It can be
// used by callers to implement "follow only while near the bottom" behaviour.
func (s *ScrollView) MaxScrollY() float32 {
	if s == nil || s.region == nil {
		return 0
	}
	return s.region.Metrics().MaxOffset.Y
}

// ScrollTo scrolls vertically and preserves the horizontal offset.
func (s *ScrollView) ScrollTo(y float32) *ScrollView {
	if s == nil {
		return nil
	}
	return s.ScrollToPosition(s.ScrollX(), y)
}

// ScrollToPosition scrolls both axes, clamped to the content.
func (s *ScrollView) ScrollToPosition(x, y float32) *ScrollView {
	if s == nil || s.region == nil {
		return s
	}
	s.region.ScrollTo(x, y)
	s.RequestLayout()
	return s
}

// ScrollBy scrolls by dy; positive reveals content below.
func (s *ScrollView) ScrollBy(dy float32) *ScrollView {
	return s.ScrollByPosition(0, dy)
}

// ScrollByPosition scrolls relative to both current offsets.
func (s *ScrollView) ScrollByPosition(dx, dy float32) *ScrollView {
	if s == nil || s.region == nil {
		return s
	}
	s.region.ScrollBy(dx, dy)
	s.RequestLayout()
	return s
}

// ScrollXTo scrolls horizontally and preserves the vertical offset.
func (s *ScrollView) ScrollXTo(x float32) *ScrollView {
	if s == nil {
		return nil
	}
	return s.ScrollToPosition(x, s.ScrollY())
}

// ScrollToTop scrolls to the beginning.
func (s *ScrollView) ScrollToTop() *ScrollView { return s.ScrollTo(0) }

// ScrollToBottom scrolls to the end.
func (s *ScrollView) ScrollToBottom() *ScrollView { return s.ScrollTo(s.maxScroll()) }

// SmoothScrollTo animates both offsets and settles on configured snap points.
func (s *ScrollView) SmoothScrollTo(x, y float32) *ScrollView {
	if s == nil || s.region == nil {
		return s
	}
	s.region.SmoothScrollTo(s.View, x, y)
	return s
}

// Fling starts velocity-driven deceleration in DIPs per second.
func (s *ScrollView) Fling(velocityX, velocityY float32) *ScrollView {
	if s == nil || s.region == nil {
		return s
	}
	s.region.Fling(s.View, velocityX, velocityY)
	return s
}

func (s *ScrollView) revealY(top, bottom float32) {
	if s == nil {
		return
	}
	viewport := s.GetHeight()
	scrollY := s.ScrollY()
	if top < scrollY {
		s.ScrollTo(top)
	} else if bottom > scrollY+viewport {
		s.ScrollTo(bottom - viewport)
	}
}

func (s *ScrollView) contentChild() *View {
	if s == nil || s.ViewGroup == nil || s.View == nil || len(s.children) == 0 {
		return nil
	}
	return s.children[0]
}

func (s *ScrollView) maxScroll() float32 {
	if s == nil || s.View == nil || s.region == nil {
		return 0
	}
	return s.region.Metrics().MaxOffset.Y
}

func (s *ScrollView) scrollContentSize() Size {
	if s == nil || s.View == nil {
		return Size{}
	}
	child := s.contentChild()
	if child == nil {
		return Size{}
	}
	return Size{
		Width:  child.measuredW + child.lp.Margins.Horizontal(),
		Height: child.measuredH + child.lp.Margins.Vertical(),
	}
}

func (s *ScrollView) updateScrollMetrics(viewport, content Size) bool {
	if s == nil || s.region == nil {
		return false
	}
	s.updatingMetrics = true
	metrics := s.region.Metrics()
	axes := ScrollAxes(0)
	contentAnchor := Point{X: metrics.Content.Width, Y: metrics.Content.Height}
	viewportAnchor := Point{X: metrics.Viewport.Width, Y: metrics.Viewport.Height}
	const endTolerance float32 = 0.5
	if s.region.axes.horizontal() &&
		metrics.Content.Width > metrics.Viewport.Width &&
		content.Width > metrics.Content.Width+0.001 &&
		metrics.Offset.X >= metrics.MaxOffset.X-endTolerance {
		axes |= ScrollAxisHorizontal
	}
	if s.region.axes.vertical() &&
		metrics.Content.Height > metrics.Viewport.Height &&
		content.Height > metrics.Content.Height+0.001 &&
		metrics.Offset.Y >= metrics.MaxOffset.Y-endTolerance {
		axes |= ScrollAxisVertical
	}
	changed := false
	if axes == 0 {
		changed = s.region.Update(viewport, content)
	} else {
		changed = s.region.UpdatePreservingAnchor(
			viewport, content, contentAnchor, viewportAnchor, axes,
		)
	}
	s.updatingMetrics = false
	return changed
}

// MeasureContent implements Measurer.
func (s *ScrollView) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	child := s.contentChild()
	if child == nil {
		return Size{}
	}
	wSpec := layoutWidthSpec(child, width.Size, 0)
	hSpec := MakeMeasureSpec(1<<20, MeasureAtMost).withAvailable(max(height.Size, 0))
	if child.lp.HeightLength.isSet() {
		value, _ := resolveViewLength(child.lp.HeightLength, 0, height.Size, child)
		hSpec = MakeMeasureSpec(value, MeasureExactly).withAvailable(height.Size)
	} else {
		switch {
		case child.lp.Height > 0:
			hSpec = MakeMeasureSpec(child.lp.Height, MeasureExactly).withAvailable(height.Size)
		case child.lp.Height == MatchParent:
			hSpec = MakeMeasureSpec(height.Size, MeasureExactly).withAvailable(height.Size)
		}
	}
	child.measure(c, wSpec, hSpec)
	s.measureClampedDescendants(c, Size{Width: width.Size, Height: height.Size})
	m := child.lp.Margins
	content := Size{
		Width:  child.measuredW + m.Horizontal(),
		Height: child.measuredH + m.Vertical(),
	}
	return content
}

// LayoutContent implements Layouter.
func (s *ScrollView) LayoutContent(v *View, bounds Rect) {
	if s == nil {
		return
	}
	child := s.contentChild()
	if child == nil {
		s.updateScrollMetrics(Size{Width: bounds.Width(), Height: bounds.Height()}, Size{})
		return
	}
	m := child.lp.Margins
	contentW := child.measuredW + m.Horizontal()
	contentH := child.measuredH + m.Vertical()
	s.updateScrollMetrics(
		Size{Width: bounds.Width(), Height: bounds.Height()},
		Size{Width: contentW, Height: contentH},
	)
	offset := s.region.Offset()
	if viewport, ok := child.content.(scrollViewportAware); ok {
		viewport.setScrollViewport(offset.Y, bounds.Height())
	}
	x := m.Left - offset.X
	y := m.Top - offset.Y
	child.layout(Rect{
		Left:   x,
		Top:    y,
		Right:  x + child.measuredW,
		Bottom: y + child.measuredH,
	})
	s.layoutClampedDescendants(bounds)
	syncNativeFrameDescendants(s.View)
}

// DrawOverlay implements OverlayDrawer, painting the scrollbar above content.
func (s *ScrollView) DrawOverlay(v *View, c Canvas, bounds Rect) {
	if s == nil || v == nil || c == nil {
		return
	}
	child := s.contentChild()
	if child == nil {
		return
	}
	metrics := s.region.Metrics()
	contentW := child.measuredW + child.lp.Margins.Horizontal()
	contentH := child.measuredH + child.lp.Margins.Vertical()
	if s.region.axes.horizontal() {
		s.horizontalScrollbar.Draw(
			c,
			bounds,
			metrics.Offset.X,
			contentW,
			bounds.Width(),
			AxisHorizontal,
		)
	}
	if s.region.axes.vertical() {
		s.scrollbar.Draw(
			c,
			bounds,
			metrics.Offset.Y,
			contentH,
			bounds.Height(),
			AxisVertical,
		)
	}
}

// HitTestPointerOverlay reserves the scrollbar track before child hit testing.
func (s *ScrollView) HitTestPointerOverlay(v *View, x, y float32) bool {
	if s == nil || v == nil {
		return false
	}
	size := v.contentSize()
	bounds := Rect{Right: size.Width, Bottom: size.Height}
	isHit := func(scrollbar *Scrollbar, axis Axis) bool {
		if scrollbar == nil || !scrollbar.Options().Visible {
			return false
		}
		track := scrollbar.trackRect(bounds, axis)
		return x >= track.Left-2 && x <= track.Right+2 &&
			y >= track.Top-2 && y <= track.Bottom+2
	}
	if s.region.axes.vertical() && s.maxScroll() > 0 && isHit(s.scrollbar, AxisVertical) {
		return true
	}
	return s.region.axes.horizontal() &&
		s.MaxScrollX() > 0 &&
		isHit(s.horizontalScrollbar, AxisHorizontal)
}

// OnWheel scrolls the content and stops the event when this view consumed it.
func (s *ScrollView) HandleWheel(v *View, ev *Event) {
	if s == nil || ev == nil {
		return
	}
	dx, dy := s.region.wheelDelta(ev)
	if dx == 0 && dy == 0 {
		return
	}
	parent := nestedScrollHostOf(s.View.parentView())
	var preX, preY float32
	if parent != nil {
		preX, preY, _ = parent.DispatchNestedPreScroll(dx, dy)
	}
	remainingX, remainingY := dx-preX, dy-preY
	consumedX, consumedY := s.region.Consume(remainingX, remainingY)
	unconsumedX, unconsumedY := remainingX-consumedX, remainingY-consumedY
	leftX, leftY := unconsumedX, unconsumedY
	if parent != nil && (unconsumedX != 0 || unconsumedY != 0) {
		leftX, leftY = parent.DispatchNestedScroll(
			consumedX,
			consumedY,
			unconsumedX,
			unconsumedY,
		)
	}
	if consumedX != 0 || consumedY != 0 || preX != 0 || preY != 0 ||
		leftX != unconsumedX || leftY != unconsumedY {
		ev.PreventDefault()
		ev.StopPropagation()
	}
}

// DispatchNestedPreScroll forwards pre-scroll to the next outer host.
func (s *ScrollView) DispatchNestedPreScroll(dx, dy float32) (float32, float32, bool) {
	if s == nil || s.View == nil {
		return 0, 0, false
	}
	if parent := nestedScrollHostOf(s.View.parentView()); parent != nil {
		return parent.DispatchNestedPreScroll(dx, dy)
	}
	return 0, 0, false
}

// DispatchNestedScroll consumes remaining child movement in this region and
// forwards any still-unconsumed portion to an outer host.
func (s *ScrollView) DispatchNestedScroll(
	consumedX, consumedY, unconsumedX, unconsumedY float32,
) (float32, float32) {
	if s == nil || s.region == nil {
		return unconsumedX, unconsumedY
	}
	usedX, usedY := s.region.Consume(unconsumedX, unconsumedY)
	if usedX != 0 || usedY != 0 {
		s.RequestLayout()
	}
	leftX, leftY := unconsumedX-usedX, unconsumedY-usedY
	if s.View != nil && (leftX != 0 || leftY != 0) {
		if parent := nestedScrollHostOf(s.View.parentView()); parent != nil {
			return parent.DispatchNestedScroll(
				consumedX+usedX,
				consumedY+usedY,
				leftX,
				leftY,
			)
		}
	}
	return leftX, leftY
}

// StopNestedScroll forwards termination to an outer host.
func (s *ScrollView) StopNestedScroll() {
	if s != nil && s.View != nil {
		if parent := nestedScrollHostOf(s.View.parentView()); parent != nil {
			parent.StopNestedScroll()
		}
	}
}

// HandleMouseDown starts dragging a scrollbar or, when enabled, panning
// content directly.
func (s *ScrollView) HandleMouseDown(v *View, ev *Event) {
	if s == nil || ev == nil || v == nil {
		return
	}
	if s.handleScrollbarPointer(v, ev, true) {
		return
	}
	if !s.panEnabled || ev.Button != MouseLeft ||
		s.maxScroll() <= 0 && s.MaxScrollX() <= 0 {
		return
	}
	s.region.StopAnimation()
	s.panning = true
	s.panStart = Point{X: ev.ClientX, Y: ev.ClientY}
	s.panOrigin = s.region.Offset()
	s.panLast = time.Now()
	s.panVelocity = Point{}
	v.RequestFocus()
	ev.PreventDefault()
	ev.StopPropagation()
}

// HandleMouseMove continues dragging the scrollbar thumb.
func (s *ScrollView) HandleMouseMove(v *View, ev *Event) {
	if s == nil || ev == nil {
		return
	}
	if s.handleScrollbarPointer(v, ev, false) {
		return
	}
	if !s.panning {
		return
	}
	dx := ev.ClientX - s.panStart.X
	dy := ev.ClientY - s.panStart.Y
	before := s.region.Offset()
	s.ScrollToPosition(s.panOrigin.X-dx, s.panOrigin.Y-dy)
	after := s.region.Offset()
	now := time.Now()
	elapsed := now.Sub(s.panLast).Seconds()
	if elapsed >= 0.001 && elapsed <= 0.25 {
		s.panVelocity = Point{
			X: (after.X - before.X) / float32(elapsed),
			Y: (after.Y - before.Y) / float32(elapsed),
		}
	}
	s.panLast = now
	ev.PreventDefault()
	ev.StopPropagation()
}

// HandleMouseUp ends scrollbar dragging.
func (s *ScrollView) HandleMouseUp(v *View, ev *Event) {
	if s == nil || ev == nil {
		return
	}
	if s.handleScrollbarPointer(v, ev, false) {
		return
	}
	if !s.panning {
		return
	}
	s.panning = false
	velocity := s.panVelocity
	s.panVelocity = Point{}
	s.region.Fling(s.View, velocity.X, velocity.Y)
	ev.PreventDefault()
	ev.StopPropagation()
}

// HandleKeyDown routes keyboard scrolling through the shared region.
func (s *ScrollView) HandleKeyDown(v *View, ev *Event) {
	if s == nil || ev == nil {
		return
	}
	if s.region.HandleKey(ev) {
		s.RequestLayout()
		ev.PreventDefault()
		ev.StopPropagation()
	}
}

func (s *ScrollView) handleScrollbarPointer(v *View, ev *Event, down bool) bool {
	if s == nil || v == nil || ev == nil || s.contentChild() == nil {
		return false
	}
	local := *ev
	bounds := v.BoundsInWindow()
	local.OffsetX = ev.ClientX - bounds.Left
	local.OffsetY = ev.ClientY - bounds.Top
	content := s.contentChild()
	contentWidth := content.measuredW + content.lp.Margins.Horizontal()
	contentHeight := content.measuredH + content.lp.Margins.Vertical()
	size := v.contentSize()
	viewport := Rect{Right: size.Width, Bottom: size.Height}
	offset := s.region.Offset()
	if s.region.axes.vertical() && contentHeight > size.Height {
		if next, handled := s.scrollbar.HandlePointerAxis(
			&local,
			viewport,
			offset.Y,
			size.Height,
			contentHeight,
			AxisVertical,
		); handled {
			ev.PreventDefault()
			ev.StopPropagation()
			s.ScrollToPosition(offset.X, next)
			return true
		}
	}
	if s.region.axes.horizontal() && contentWidth > size.Width {
		if next, handled := s.horizontalScrollbar.HandlePointerAxis(
			&local,
			viewport,
			offset.X,
			size.Width,
			contentWidth,
			AxisHorizontal,
		); handled {
			ev.PreventDefault()
			ev.StopPropagation()
			s.ScrollToPosition(next, offset.Y)
			return true
		}
	}
	if down {
		s.scrollbar.CancelDrag()
		s.horizontalScrollbar.CancelDrag()
	}
	return false
}

// SaveViewState stores the scroll offset.
func (s *ScrollView) SaveViewState(_ *View, state StateWriter) {
	if s == nil || state == nil {
		return
	}
	offset := s.region.Offset()
	state.PutFloat("scrollX", offset.X)
	state.PutFloat("scrollY", offset.Y)
}

// RestoreViewState restores the scroll offset.
func (s *ScrollView) RestoreViewState(v *View, state StateReader) {
	if s == nil || state == nil {
		return
	}
	x, _ := state.GetFloat("scrollX")
	y, hasY := state.GetFloat("scrollY")
	if hasY {
		s.ScrollToPosition(x, y)
		if v != nil {
			v.RequestLayout()
			v.Invalidate()
		}
	}
}

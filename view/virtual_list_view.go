package view

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// VirtualListView is a viewport-scoped, virtualized list or grid.
type VirtualListView struct {
	*ViewGroup

	adapter       VirtualAdapter
	layoutManager VirtualLayoutManager
	decorations   []ItemDecoration
	animator      ItemAnimator
	scrollbar     *Scrollbar
	overscan      int

	pool          *recyclePool
	holders       map[int]*ViewHolder
	boundVersion  map[int]uint64
	itemVersions  map[int]uint64
	payloads      map[int][]any
	animations    map[int]adapterChangeKind
	dataVersion   uint64
	canvas        Canvas
	viewport      Size
	contentExtent Size
	result        LayoutResult
	layoutDirty   bool

	scrollOffset   float32
	scrollStep     float32
	reuseOffset    float32
	reuseVersion   uint64
	reuseReady     bool
	anchor         *ScrollAnchor
	onScroll       func(ScrollState)
	scrollHandle   *AnimationHandle
	prefetchCancel context.CancelFunc
	prefetchOffset float32
	prefetchReady  bool
	prefetchStats  PrefetchStats
}

// NewVirtualListView creates an empty virtual list with a vertical scrollbar.
func NewVirtualListView(ctx Context) *VirtualListView {
	v := &VirtualListView{
		overscan:     1,
		pool:         newRecyclePool(8),
		holders:      make(map[int]*ViewHolder),
		boundVersion: make(map[int]uint64),
		itemVersions: make(map[int]uint64),
		payloads:     make(map[int][]any),
		animations:   make(map[int]adapterChangeKind),
		scrollbar:    NewScrollbar(ScrollbarOptions{Visible: true, Interactive: true}),
		scrollStep:   48,
		layoutDirty:  true,
	}
	v.ViewGroup = NewCustomViewGroup(ctx, v)
	v.SetTag("VirtualListView")
	v.SetFocusable(true)
	v.SetAccessibilityRole(AccessibilityGroup)
	return v
}

// SetAdapter replaces the data adapter.
func (v *VirtualListView) SetAdapter(adapter VirtualAdapter) *VirtualListView {
	if v == nil {
		return nil
	}
	if lifecycle, ok := v.adapter.(AdapterLifecycle); ok {
		lifecycle.OnDetachedFromVirtualList()
	}
	v.recycleAll()
	v.pool.Clear()
	v.cancelPrefetch()
	v.prefetchReady = false
	clear(v.animations)
	v.adapter = adapter
	v.resetDataVersion()
	if lifecycle, ok := adapter.(AdapterLifecycle); ok {
		lifecycle.OnAttachedToVirtualList(v)
	}
	v.RequestLayout()
	v.Invalidate()
	return v
}

// PrefetchStats reports scheduled and cancelled speculative work.
func (v *VirtualListView) PrefetchStats() PrefetchStats {
	if v == nil {
		return PrefetchStats{}
	}
	return v.prefetchStats
}

// Adapter returns the current adapter.
func (v *VirtualListView) Adapter() VirtualAdapter {
	if v == nil {
		return nil
	}
	return v.adapter
}

// SetLayoutManager replaces the layout strategy.
func (v *VirtualListView) SetLayoutManager(manager VirtualLayoutManager) *VirtualListView {
	if v == nil {
		return nil
	}
	v.layoutManager = manager
	v.remeasureVisible()
	v.RequestLayout()
	v.Invalidate()
	return v
}

// LayoutManager returns the active layout strategy.
func (v *VirtualListView) LayoutManager() VirtualLayoutManager {
	if v == nil {
		return nil
	}
	return v.layoutManager
}

// AddItemDecoration appends a decoration.
func (v *VirtualListView) AddItemDecoration(decoration ItemDecoration) *VirtualListView {
	if v != nil && decoration != nil {
		v.decorations = append(v.decorations, decoration)
		v.remeasureVisible()
		v.RequestLayout()
		v.Invalidate()
	}
	return v
}

// SetItemAnimator installs an optional item animator.
func (v *VirtualListView) SetItemAnimator(animator ItemAnimator) *VirtualListView {
	if v != nil {
		if v.animator != nil {
			v.animator.CancelAll()
		}
		v.animator = animator
	}
	return v
}

// SetScrollbar changes overlay scrollbar options.
func (v *VirtualListView) SetScrollbar(options ScrollbarOptions) *VirtualListView {
	if v != nil {
		v.scrollbar = NewScrollbar(options)
		v.Invalidate()
	}
	return v
}

// SetOverscan sets the number of extra items requested around the viewport.
func (v *VirtualListView) SetOverscan(items int) *VirtualListView {
	if v != nil {
		v.overscan = max(items, 0)
		v.remeasureVisible()
		v.RequestLayout()
	}
	return v
}

// SetScrollStep sets the logical distance for one wheel notch.
func (v *VirtualListView) SetScrollStep(step float32) *VirtualListView {
	if v != nil && step > 0 {
		v.scrollStep = step
	}
	return v
}

// SetRecyclePoolSize changes the retained holder count per View type.
func (v *VirtualListView) SetRecyclePoolSize(maxPerViewType int) *VirtualListView {
	if v != nil {
		old := v.pool
		old.Clear()
		v.pool = newRecyclePool(maxPerViewType)
	}
	return v
}

// ClearRecyclePool releases all pooled holders.
func (v *VirtualListView) ClearRecyclePool() {
	if v != nil {
		v.pool.Clear()
	}
}

// RecyclePoolStats reports holder creation and reuse counters.
func (v *VirtualListView) RecyclePoolStats() RecyclePoolStats {
	if v == nil {
		return RecyclePoolStats{}
	}
	return v.pool.Stats()
}

// VisibleRange returns the current viewport range, excluding overscan.
func (v *VirtualListView) VisibleRange() (first, end int) {
	if v == nil {
		return 0, 0
	}
	return v.result.VisibleRange.First, v.result.VisibleRange.Last
}

// ScrollTo sets the main-axis scroll offset.
func (v *VirtualListView) ScrollTo(offset float32) {
	if v == nil {
		return
	}
	v.StopScroll()
	v.setScrollOffset(offset)
}

func (v *VirtualListView) setScrollOffset(offset float32) {
	maxOffset := v.maxScrollOffset()
	offset = min(max(offset, 0), maxOffset)
	if offset == v.scrollOffset {
		return
	}
	v.scrollOffset = offset
	v.layoutDirty = true
	v.RequestLayout()
	v.notifyScrollState()
}

// SmoothScrollTo animates the scroll offset.
func (v *VirtualListView) SmoothScrollTo(offset float32) {
	if v == nil {
		return
	}
	v.StopScroll()
	target := min(max(offset, 0), v.maxScrollOffset())
	start := v.scrollOffset
	if start == target {
		return
	}
	v.scrollHandle = AnimateFrames(v.View, 220*time.Millisecond, func(progress float32) {
		v.setScrollOffset(start + (target-start)*progress)
	})
}

// StopScroll cancels any in-progress smooth scroll.
func (v *VirtualListView) StopScroll() {
	if v != nil && v.scrollHandle != nil {
		v.scrollHandle.Stop()
		v.scrollHandle = nil
	}
}

// ScrollToPosition reveals one item.
func (v *VirtualListView) ScrollToPosition(position int) {
	if v == nil || v.layoutManager == nil {
		return
	}
	v.ScrollTo(v.layoutManager.OffsetForPosition(max(position, 0)))
}

// ScrollState returns a snapshot of the current scroll state.
func (v *VirtualListView) ScrollState() ScrollState {
	if v == nil {
		return ScrollState{}
	}
	axis := AxisVertical
	if v.layoutManager != nil {
		axis = v.layoutManager.Axis()
	}
	return ScrollState{
		Offset:        v.effectiveScrollOffset(),
		Viewport:      v.viewport,
		ContentExtent: v.contentExtent,
		Direction:     axis,
	}
}

// effectiveScrollOffset clamps the desired offset to the current content and
// viewport without discarding it. Parent layouts probe child sizes several
// times before settling; a transient large viewport must not reset scrolling.
func (v *VirtualListView) effectiveScrollOffset() float32 {
	if v == nil {
		return 0
	}
	return min(max(v.scrollOffset, 0), v.maxScrollOffset())
}

// SetOnScrollStateChanged installs a scroll callback.
func (v *VirtualListView) SetOnScrollStateChanged(fn func(ScrollState)) *VirtualListView {
	if v != nil {
		v.onScroll = fn
	}
	return v
}

// GetChildAtPosition returns an attached holder View for position.
func (v *VirtualListView) GetChildAtPosition(position int) ViewRef {
	if v == nil {
		return nil
	}
	if holder := v.holders[position]; holder != nil {
		return holder.View
	}
	return nil
}

// MeasureContent implements Measurer.
func (v *VirtualListView) MeasureContent(
	view *View,
	canvas Canvas,
	width, height MeasureSpec,
) Size {
	if v == nil || canvas == nil || v.adapter == nil || v.layoutManager == nil {
		return Size{}
	}
	v.canvas = canvas
	viewportW := width.Size
	viewportH := height.Size
	if width.Mode == MeasureUnspecified {
		viewportW = max(view.measuredW, 1)
	}
	if height.Mode == MeasureUnspecified {
		viewportH = max(view.measuredH, 1)
	}
	nextViewport := Size{Width: viewportW, Height: viewportH}
	if nextViewport != v.viewport {
		v.layoutDirty = true
	}
	v.viewport = nextViewport
	if viewportW <= 0 || viewportH <= 0 {
		return Size{}
	}
	resultWidth, resultHeight := viewportW, viewportH
	axis := AxisVertical
	if v.layoutManager != nil {
		axis = v.layoutManager.Axis()
	}
	if axis == AxisHorizontal && width.Mode != MeasureExactly {
		if v.contentExtent.Width > 0 {
			resultWidth = min(v.contentExtent.Width, viewportW)
		}
	} else if axis != AxisHorizontal && height.Mode != MeasureExactly &&
		v.contentExtent.Height > 0 {
		resultHeight = min(v.contentExtent.Height, viewportH)
	}
	return Size{Width: resultWidth, Height: resultHeight}
}

// LayoutContent places visible and overscan holders.
func (v *VirtualListView) LayoutContent(view *View, bounds Rect) {
	if v == nil || view == nil || v.layoutManager == nil {
		return
	}
	if v.layoutDirty && v.viewport.Width > 0 && v.viewport.Height > 0 {
		v.layoutNow()
	}
	scrollX, scrollY := float32(0), float32(0)
	axis := v.layoutManager.Axis()
	if axis == AxisHorizontal {
		scrollX = v.effectiveScrollOffset()
	} else {
		scrollY = v.effectiveScrollOffset()
	}
	for _, item := range v.result.Items {
		holder := v.holders[item.Position]
		if holder == nil || holder.View == nil {
			continue
		}
		child := holder.View.BaseView()
		child.layout(Rect{
			Left:   item.ViewBounds.Left - scrollX,
			Top:    item.ViewBounds.Top - scrollY,
			Right:  item.ViewBounds.Right - scrollX,
			Bottom: item.ViewBounds.Bottom - scrollY,
		})
	}
}

// DrawContent paints item decorations behind holders.
func (v *VirtualListView) DrawContent(view *View, canvas Canvas, bounds Rect) {
	if v == nil || canvas == nil {
		return
	}
	state := v.decorationState()
	for _, decoration := range v.decorations {
		decoration.DrawBehindItems(canvas, view, state, v.result.Items)
	}
}

// DrawOverlay paints decorations above holders and the scrollbar.
func (v *VirtualListView) DrawOverlay(view *View, canvas Canvas, bounds Rect) {
	if v == nil || canvas == nil {
		return
	}
	state := v.decorationState()
	for _, decoration := range v.decorations {
		decoration.DrawOverItems(canvas, view, state, v.result.Items)
	}
	mainViewport, mainContent := v.viewport.Height, v.contentExtent.Height
	axis := AxisVertical
	if v.layoutManager != nil {
		axis = v.layoutManager.Axis()
	}
	if axis == AxisHorizontal {
		mainViewport, mainContent = v.viewport.Width, v.contentExtent.Width
	}
	v.scrollbar.Draw(canvas, bounds, v.effectiveScrollOffset(), mainContent, mainViewport, axis)
}

// HitTestPointerOverlay reserves the scrollbar before item hit testing.
func (v *VirtualListView) HitTestPointerOverlay(_ *View, x, y float32) bool {
	if v == nil || v.scrollbar == nil || v.layoutManager == nil {
		return false
	}
	axis := v.layoutManager.Axis()
	viewport, content := v.mainViewport(), v.mainExtent(v.contentExtent)
	if content <= viewport {
		return false
	}
	options := v.scrollbar.Options()
	if !options.Visible {
		return false
	}
	track := v.scrollbar.trackRect(
		Rect{Right: v.viewport.Width, Bottom: v.viewport.Height},
		axis,
	)
	return x >= track.Left && x <= track.Right && y >= track.Top && y <= track.Bottom
}

// HandleWheel scrolls the viewport and bubbles when already at the edge.
func (v *VirtualListView) HandleWheel(_ *View, event *Event) {
	if v == nil || event == nil || event.DeltaY == 0 {
		return
	}
	dx, dy := float32(0), event.DeltaY*v.scrollStep
	if v.layoutManager != nil && v.layoutManager.Axis() == AxisHorizontal {
		dx, dy = event.DeltaX*v.scrollStep, 0
	}
	parent := nestedScrollHostOf(v.parentView())
	var preX, preY float32
	if parent != nil {
		preX, preY, _ = parent.DispatchNestedPreScroll(dx, dy)
	}
	remainingX, remainingY := dx-preX, dy-preY
	before := v.effectiveScrollOffset()
	if v.layoutManager != nil && v.layoutManager.Axis() == AxisHorizontal {
		v.setScrollOffset(before + remainingX)
	} else {
		v.setScrollOffset(before + remainingY)
	}
	consumedX, consumedY := float32(0), float32(0)
	after := v.effectiveScrollOffset()
	if v.layoutManager != nil && v.layoutManager.Axis() == AxisHorizontal {
		consumedX = after - before
	} else {
		consumedY = after - before
	}
	unconsumedX, unconsumedY := remainingX-consumedX, remainingY-consumedY
	if parent != nil && (unconsumedX != 0 || unconsumedY != 0) {
		_, _ = parent.DispatchNestedScroll(consumedX, consumedY, unconsumedX, unconsumedY)
	}
	if consumedX != 0 || consumedY != 0 || preX != 0 || preY != 0 ||
		unconsumedX == 0 && unconsumedY == 0 {
		event.PreventDefault()
		event.StopPropagation()
	}
}

// DispatchNestedPreScroll forwards pre-scroll to the parent nested host.
func (v *VirtualListView) DispatchNestedPreScroll(dx, dy float32) (float32, float32, bool) {
	if parent := nestedScrollHostOf(v.parentView()); parent != nil {
		return parent.DispatchNestedPreScroll(dx, dy)
	}
	return 0, 0, false
}

// DispatchNestedScroll forwards post-scroll to the parent nested host.
func (v *VirtualListView) DispatchNestedScroll(
	consumedX, consumedY, unconsumedX, unconsumedY float32,
) (float32, float32) {
	if parent := nestedScrollHostOf(v.parentView()); parent != nil {
		return parent.DispatchNestedScroll(consumedX, consumedY, unconsumedX, unconsumedY)
	}
	return unconsumedX, unconsumedY
}

// StopNestedScroll stops the parent nested-scroll chain.
func (v *VirtualListView) StopNestedScroll() {
	if parent := nestedScrollHostOf(v.parentView()); parent != nil {
		parent.StopNestedScroll()
	}
}

// HandleMouseDown starts interactive scrollbar dragging.
func (v *VirtualListView) HandleMouseDown(_ *View, event *Event) {
	v.handleScrollbarPointer(event, true)
}

// HandleMouseMove continues interactive scrollbar dragging.
func (v *VirtualListView) HandleMouseMove(_ *View, event *Event) {
	v.handleScrollbarPointer(event, false)
}

// HandleMouseUp ends interactive scrollbar dragging.
func (v *VirtualListView) HandleMouseUp(_ *View, event *Event) {
	v.handleScrollbarPointer(event, false)
}

// HandleKeyDown supports common keyboard scrolling.
func (v *VirtualListView) HandleKeyDown(_ *View, event *Event) {
	if v == nil || event == nil {
		return
	}
	viewport := v.viewport.Height
	if v.layoutManager != nil && v.layoutManager.Axis() == AxisHorizontal {
		viewport = v.viewport.Width
	}
	switch event.Key {
	case KeyPageUp:
		v.ScrollTo(v.effectiveScrollOffset() - viewport*0.8)
	case KeyPageDown:
		v.ScrollTo(v.effectiveScrollOffset() + viewport*0.8)
	case KeyHome:
		v.ScrollTo(0)
	case KeyEnd:
		v.ScrollTo(v.maxScrollOffset())
	default:
		return
	}
	event.PreventDefault()
	event.StopPropagation()
}

// SaveViewState stores the scroll offset and anchor.
func (v *VirtualListView) SaveViewState(_ *View, state StateWriter) {
	if v == nil || state == nil {
		return
	}
	state.PutFloat("offset", v.effectiveScrollOffset())
	if v.anchor != nil {
		state.PutInt("anchor.position", v.anchor.Position)
		state.PutInt("anchor.id", int(v.anchor.StableID))
		state.PutFloat("anchor.offset", v.anchor.Offset)
	}
}

// RestoreViewState restores the saved scroll state.
func (v *VirtualListView) RestoreViewState(view *View, state StateReader) {
	if v == nil || state == nil {
		return
	}
	if offset, ok := state.GetFloat("offset"); ok {
		v.scrollOffset = max(offset, 0)
	}
	position, hasPosition := state.GetInt("anchor.position")
	id, hasID := state.GetInt("anchor.id")
	anchorOffset, _ := state.GetFloat("anchor.offset")
	if hasPosition {
		v.anchor = &ScrollAnchor{Position: position, StableID: NoStableID, Offset: anchorOffset}
		if hasID {
			v.anchor.StableID = int64(id)
		}
	}
	v.layoutDirty = true
	if view != nil {
		view.RequestLayout()
		view.Invalidate()
	}
}

// NotifyItemInserted schedules a full visible-range rebind.
func (v *VirtualListView) NotifyItemInserted(position int) {
	v.invalidateData(adapterChange{kind: adapterChangeInsert, position: position, count: 1})
}

// NotifyItemRemoved schedules a full visible-range rebind.
func (v *VirtualListView) NotifyItemRemoved(position int) {
	v.invalidateData(adapterChange{kind: adapterChangeRemove, position: position, count: 1})
}

// NotifyRangeInserted schedules a batch insert update.
func (v *VirtualListView) NotifyRangeInserted(start, count int) {
	v.invalidateData(adapterChange{kind: adapterChangeInsert, position: start, count: count})
}

// NotifyRangeRemoved schedules a batch remove update.
func (v *VirtualListView) NotifyRangeRemoved(start, count int) {
	v.invalidateData(adapterChange{kind: adapterChangeRemove, position: start, count: count})
}

// NotifyItemChanged rebinds one visible item with optional payloads.
func (v *VirtualListView) NotifyItemChanged(position int, payloads ...any) {
	v.invalidateData(adapterChange{kind: adapterChangeContent, position: position, count: 1, payloads: payloads})
}

// NotifyItemMoved schedules a move update.
func (v *VirtualListView) NotifyItemMoved(from, to int) {
	v.invalidateData(adapterChange{kind: adapterChangeMove, position: from, newPosition: to, count: 1})
}

// NotifyRangeChanged schedules a content range update.
func (v *VirtualListView) NotifyRangeChanged(start, count int) {
	v.invalidateData(adapterChange{kind: adapterChangeContent, position: start, count: count})
}

// NotifyDataSetChanged performs a full rebind.
func (v *VirtualListView) NotifyDataSetChanged() {
	if v == nil {
		return
	}
	if v.animator != nil {
		v.animator.CancelAll()
	}
	v.recycleAll()
	v.pool.Clear()
	v.resetDataVersion()
	v.RequestLayout()
	v.Invalidate()
}

func (v *VirtualListView) invalidateData(change adapterChange) {
	if v == nil {
		return
	}
	count := max(change.count, 1)
	if change.position < 0 || change.kind == adapterChangeMove && change.newPosition < 0 {
		if reporter, ok := v.ctx.(PanicReporter); ok {
			reporter.ReportPanic(fmt.Errorf("virtual list: invalid adapter notification"))
		}
		return
	}
	switch change.kind {
	case adapterChangeInsert:
		v.shiftDataRange(change.position, count, change.kind, 0)
	case adapterChangeRemove:
		v.removeDataRange(change.position, count, change.kind)
	case adapterChangeMove:
		v.moveDataRange(change.position, change.newPosition)
	case adapterChangeContent:
		for position := change.position; position < change.position+count; position++ {
			v.itemVersions[position]++
			delete(v.boundVersion, position)
			v.animations[position] = change.kind
			if len(change.payloads) > 0 {
				v.payloads[position] = append([]any(nil), change.payloads...)
			}
		}
	}
	v.dataVersion++
	v.prefetchReady = false
	v.layoutDirty = true
	if v.layoutManager != nil {
		if grid, ok := v.layoutManager.(*GridLayoutManager); ok {
			grid.invalidateRows()
		}
	}
	v.RequestLayout()
	v.Invalidate()
}

func (v *VirtualListView) layoutNow() {
	if v.layoutManager == nil || v.adapter == nil {
		return
	}
	v.prepareHolderReuse()
	input := LayoutInput{
		Viewport:     v.viewport,
		ScrollOffset: v.effectiveScrollOffset(),
		ItemCount:    max(v.adapter.Count(), 0),
		Overscan:     v.overscan,
		DataVersion:  v.dataVersion,
		Anchor:       v.anchor,
	}
	if span, ok := v.adapter.(SpanSizeAdapter); ok {
		input.SpanSize = span.SpanSize
	}
	result, err := v.layoutManager.Layout(input, v.measureItemAt)
	if err != nil {
		if reporter, ok := v.ctx.(PanicReporter); ok {
			reporter.ReportPanic(err)
		}
		return
	}
	maxOffset := v.mainExtent(result.ContentExtent) - v.mainViewport()
	if maxOffset < 0 {
		maxOffset = 0
	}
	if v.effectiveScrollOffset() > maxOffset {
		input.ScrollOffset = maxOffset
		result, err = v.layoutManager.Layout(input, v.measureItemAt)
		if err != nil {
			return
		}
	}
	v.result = result
	v.contentExtent = result.ContentExtent
	v.keepOnly(result.Items)
	v.captureAnchor(result)
	v.layoutDirty = false
	v.notifyScrollState()
	v.schedulePrefetch()
}

func (v *VirtualListView) schedulePrefetch() {
	if v == nil || v.adapter == nil {
		return
	}
	prefetch, ok := v.adapter.(PrefetchAdapter)
	if !ok {
		return
	}
	count := max(v.adapter.Count(), 0)
	visible := v.result.VisibleRange
	if count == 0 || visible.Last <= visible.First {
		return
	}
	offset := v.effectiveScrollOffset()
	if v.prefetchReady && offset == v.prefetchOffset {
		return
	}
	direction := PrefetchForward
	if offset < v.prefetchOffset {
		direction = PrefetchBackward
	}
	span := max(visible.Last-visible.First, 1)
	request := PrefetchRequest{
		Direction:   direction,
		Visible:     visible,
		Viewport:    v.viewport,
		DataVersion: v.dataVersion,
	}
	if direction == PrefetchForward {
		request.First = min(visible.Last, count)
		request.Last = min(request.First+span, count)
	} else {
		request.Last = max(visible.First, 0)
		request.First = max(request.Last-span, 0)
	}
	if request.First >= request.Last {
		return
	}
	v.cancelPrefetch()
	parent := context.Context(context.Background())
	if v.ctx != nil {
		parent = v.ctx
	}
	ctx, cancel := context.WithCancel(parent)
	v.prefetchCancel = cancel
	v.prefetchOffset = offset
	v.prefetchReady = true
	v.prefetchStats.Submitted++
	prefetch.Prefetch(ctx, request)
}

func (v *VirtualListView) cancelPrefetch() {
	if v != nil && v.prefetchCancel != nil {
		v.prefetchCancel()
		v.prefetchCancel = nil
		v.prefetchStats.Cancelled++
	}
}

// OnDetachedFromWindow cancels speculative work.
func (v *VirtualListView) OnDetachedFromWindow(*View) {
	v.cancelPrefetch()
}

func (v *VirtualListView) prepareHolderReuse() {
	if v.layoutManager == nil || len(v.holders) == 0 ||
		v.mainViewport() <= 0 || len(v.result.Items) == 0 {
		return
	}
	offset := v.effectiveScrollOffset()
	if v.reuseReady && offset == v.reuseOffset && v.dataVersion == v.reuseVersion {
		return
	}
	v.reuseOffset = offset
	v.reuseVersion = v.dataVersion
	v.reuseReady = true
	first := v.layoutManager.PositionForOffset(offset)
	last := v.layoutManager.PositionForOffset(offset + v.mainViewport())
	margin := v.overscan + 2
	first = max(first-margin, 0)
	last = min(last+margin, max(v.adapter.Count()-1, 0))
	for position, holder := range v.holders {
		if position >= first && position <= last {
			continue
		}
		delete(v.holders, position)
		delete(v.boundVersion, position)
		delete(v.payloads, position)
		delete(v.animations, position)
		if observer, ok := v.adapter.(AdapterObserver); ok {
			observer.OnViewDetached(holder)
		}
		v.detachHolder(holder)
		v.releaseHolder(holder)
	}
}

func (v *VirtualListView) measureItemAt(position int, widthSpec, heightSpec MeasureSpec) (ItemMeasurement, error) {
	if v == nil || v.adapter == nil || position < 0 || position >= v.adapter.Count() {
		return ItemMeasurement{}, errors.New("virtual list: item position is out of range")
	}
	holder := v.holders[position]
	if holder == nil {
		viewType := v.adapter.ViewType(position)
		holder = v.pool.Acquire(viewType)
		if holder == nil {
			holder = v.adapter.CreateViewHolder(v.ctx, viewType)
			if holder == nil {
				return ItemMeasurement{}, errors.New("virtual list: adapter returned a nil ViewHolder")
			}
			v.pool.stats.Created++
		}
		if holder.ViewType != viewType {
			return ItemMeasurement{}, errors.New("virtual list: recycled ViewHolder type mismatch")
		}
		v.holders[position] = holder
	}
	stableID := NoStableID
	if stable, ok := v.adapter.(StableIDAdapter); ok {
		stableID = stable.StableID(position)
	}
	holder.Position = position
	holder.StableID = stableID
	bound, boundOK := v.boundVersion[position]
	if !boundOK || bound != v.itemVersions[position] {
		previous := holder.View
		v.adapter.BindViewHolder(holder, position, v.payloads[position]...)
		if previous != nil && holder.View != previous {
			v.detachChild(previous.BaseView())
		}
		delete(v.payloads, position)
		v.boundVersion[position] = v.itemVersions[position]
	}
	if holder.View == nil {
		return ItemMeasurement{}, fmt.Errorf(
			"virtual list: adapter %T returned a ViewHolder without a View at position %d",
			v.adapter,
			position,
		)
	}
	if holder.View.BaseView().parent != v.ViewGroup {
		v.attachHolder(holder)
		if observer, ok := v.adapter.(AdapterObserver); ok {
			observer.OnViewAttached(holder)
		}
	}
	if kind, ok := v.animations[position]; ok && v.animator != nil {
		delete(v.animations, position)
		switch kind {
		case adapterChangeInsert:
			v.animator.AnimateAdd(holder)
		case adapterChangeContent:
			rect := Rect{Right: holder.View.BaseView().measuredW, Bottom: holder.View.BaseView().measuredH}
			v.animator.AnimateChange(holder, rect, rect)
		}
	}
	info := ItemInfo{Position: position, ViewType: holder.ViewType, StableID: stableID}
	inset := v.itemInsets(info)
	child := holder.View.BaseView()
	child.measure(v.canvas, widthSpec.subtract(inset.Horizontal()), heightSpec.subtract(inset.Vertical()))
	return ItemMeasurement{
		ViewSize:        Size{Width: child.measuredW, Height: child.measuredH},
		DecorationInset: inset,
		StableID:        stableID,
	}, nil
}

func (v *VirtualListView) itemInsets(info ItemInfo) Insets {
	var total Insets
	for _, decoration := range v.decorations {
		offset := decoration.ItemOffsets(info, v.viewport)
		total.Left += offset.Left
		total.Top += offset.Top
		total.Right += offset.Right
		total.Bottom += offset.Bottom
	}
	return total
}

func (v *VirtualListView) keepOnly(items []ItemLayout) {
	keep := make(map[int]struct{}, len(items))
	for _, item := range items {
		keep[item.Position] = struct{}{}
	}
	for position, holder := range v.holders {
		if _, ok := keep[position]; ok {
			continue
		}
		delete(v.holders, position)
		delete(v.boundVersion, position)
		delete(v.payloads, position)
		delete(v.animations, position)
		if observer, ok := v.adapter.(AdapterObserver); ok {
			observer.OnViewDetached(holder)
		}
		v.detachHolder(holder)
		v.releaseHolder(holder)
	}
}

func (v *VirtualListView) recycleAll() {
	for position, holder := range v.holders {
		delete(v.holders, position)
		if observer, ok := v.adapter.(AdapterObserver); ok {
			observer.OnViewDetached(holder)
		}
		v.detachHolder(holder)
		v.releaseHolder(holder)
	}
}

func (v *VirtualListView) releaseHolder(holder *ViewHolder) {
	if holder == nil {
		return
	}
	if observer, ok := v.adapter.(AdapterObserver); ok {
		observer.OnViewRecycled(holder)
	}
	holder.Position = -1
	holder.StableID = NoStableID
	v.pool.stats.Attached--
	v.pool.Release(holder)
}

func (v *VirtualListView) attachHolder(holder *ViewHolder) {
	child := holder.View.BaseView()
	child.parent = v.ViewGroup
	v.children = append(v.children, child)
	if v.root != nil {
		// The holder was just built and is being measured in the active layout
		// pass. Its unattached setters recorded pending flags for that same
		// state; replaying them from attachTo would schedule an endless extra
		// layout while the list itself is rebuilding.
		child.pendingRefresh.Store(0)
		child.attachTo(v.root)
	}
	v.pool.stats.Attached++
	v.invalidateSceneComposition()
	v.Invalidate()
}

func (v *VirtualListView) detachHolder(holder *ViewHolder) {
	if holder == nil || holder.View == nil {
		return
	}
	v.detachChild(holder.View.BaseView())
}

func (v *VirtualListView) detachChild(child *View) {
	if v == nil || child == nil {
		return
	}
	for index, candidate := range v.children {
		if candidate == child {
			v.children = append(v.children[:index], v.children[index+1:]...)
			break
		}
	}
	if child.root != nil {
		child.root.forget(child)
	}
	child.detachFromRoot()
	child.parent = nil
	v.invalidateSceneComposition()
	v.Invalidate()
}

func (v *VirtualListView) resetDataVersion() {
	v.dataVersion++
	v.prefetchReady = false
	clear(v.boundVersion)
	clear(v.itemVersions)
	clear(v.payloads)
	clear(v.animations)
	v.anchor = nil
	v.layoutDirty = true
	if v.layoutManager != nil {
		if grid, ok := v.layoutManager.(*GridLayoutManager); ok {
			grid.invalidateRows()
		}
	}
}

func shiftSuffix[T any](src map[int]T, start, delta int) map[int]T {
	if len(src) == 0 || delta == 0 {
		return src
	}
	out := make(map[int]T, len(src))
	for position, value := range src {
		if position >= start {
			position += delta
		}
		out[position] = value
	}
	return out
}

func removeRange[T any](src map[int]T, start, count, delta int) map[int]T {
	if len(src) == 0 {
		return src
	}
	out := make(map[int]T, len(src))
	end := start + count
	for position, value := range src {
		if position >= start && position < end {
			continue
		}
		if position >= end {
			position += delta
		}
		out[position] = value
	}
	return out
}

func movePosition(position, from, to int) int {
	switch {
	case position == from:
		return to
	case from < to && position > from && position <= to:
		return position - 1
	case from > to && position >= to && position < from:
		return position + 1
	default:
		return position
	}
}

func moveRange[T any](src map[int]T, from, to int) map[int]T {
	if len(src) == 0 || from == to {
		return src
	}
	out := make(map[int]T, len(src))
	for position, value := range src {
		out[movePosition(position, from, to)] = value
	}
	return out
}

func (v *VirtualListView) shiftDataRange(start, count int, kind adapterChangeKind, delta int) {
	if delta == 0 {
		delta = count
	}
	v.holders = shiftSuffix(v.holders, start, delta)
	v.boundVersion = shiftSuffix(v.boundVersion, start, delta)
	v.itemVersions = shiftSuffix(v.itemVersions, start, delta)
	v.payloads = shiftSuffix(v.payloads, start, delta)
	v.animations = shiftSuffix(v.animations, start, delta)
	for position := start; position < start+count; position++ {
		delete(v.boundVersion, position)
		delete(v.itemVersions, position)
		delete(v.payloads, position)
		v.animations[position] = kind
	}
}

func (v *VirtualListView) removeDataRange(start, count int, kind adapterChangeKind) {
	end := start + count
	for position := start; position < end; position++ {
		if holder := v.holders[position]; holder != nil {
			delete(v.holders, position)
			if observer, ok := v.adapter.(AdapterObserver); ok {
				observer.OnViewDetached(holder)
			}
			v.detachHolder(holder)
			v.releaseHolder(holder)
		}
	}
	v.holders = removeRange(v.holders, start, count, -count)
	v.boundVersion = removeRange(v.boundVersion, start, count, -count)
	v.itemVersions = removeRange(v.itemVersions, start, count, -count)
	v.payloads = removeRange(v.payloads, start, count, -count)
	v.animations = removeRange(v.animations, start, count, -count)
	if start < max(v.adapter.Count(), 0) {
		v.animations[start] = kind
	}
}

func (v *VirtualListView) moveDataRange(from, to int) {
	if from == to {
		return
	}
	v.holders = moveRange(v.holders, from, to)
	v.boundVersion = moveRange(v.boundVersion, from, to)
	v.itemVersions = moveRange(v.itemVersions, from, to)
	v.payloads = moveRange(v.payloads, from, to)
	v.animations = moveRange(v.animations, from, to)
	v.animations[to] = adapterChangeMove
}

func (v *VirtualListView) captureAnchor(result LayoutResult) {
	if len(result.Items) == 0 {
		v.anchor = nil
		return
	}
	first := result.Items[0]
	v.anchor = &ScrollAnchor{
		Position: first.Position,
		StableID: first.StableID,
		Offset:   v.mainStart(first.ViewBounds),
	}
}

func (v *VirtualListView) decorationState() DecorationState {
	return DecorationState{
		ScrollOffset:  v.effectiveScrollOffset(),
		Viewport:      v.viewport,
		ContentExtent: v.contentExtent,
	}
}

func (v *VirtualListView) maxScrollOffset() float32 {
	return max(v.mainExtent(v.contentExtent)-v.mainViewport(), 0)
}

func (v *VirtualListView) mainExtent(size Size) float32 {
	if v.layoutManager != nil && v.layoutManager.Axis() == AxisHorizontal {
		return size.Width
	}
	return size.Height
}

func (v *VirtualListView) mainViewport() float32 {
	if v.layoutManager != nil && v.layoutManager.Axis() == AxisHorizontal {
		return v.viewport.Width
	}
	return v.viewport.Height
}

func (v *VirtualListView) mainStart(rect Rect) float32 {
	if v.layoutManager != nil && v.layoutManager.Axis() == AxisHorizontal {
		return rect.Left
	}
	return rect.Top
}

func (v *VirtualListView) notifyScrollState() {
	if v.onScroll != nil {
		v.onScroll(v.ScrollState())
	}
}

func (v *VirtualListView) remeasureVisible() {
	v.result = LayoutResult{}
	v.layoutDirty = true
}

func (v *VirtualListView) handleScrollbarPointer(event *Event, down bool) {
	if v == nil || event == nil {
		return
	}
	if v.layoutManager == nil {
		return
	}
	local := *event
	bounds := v.BoundsInWindow()
	local.OffsetX = event.ClientX - bounds.Left
	local.OffsetY = event.ClientY - bounds.Top
	viewport, content := v.mainViewport(), v.mainExtent(v.contentExtent)
	offset, handled := v.scrollbar.HandlePointer(
		&local,
		Rect{Right: v.viewport.Width, Bottom: v.viewport.Height},
		v.effectiveScrollOffset(),
		viewport,
		content,
	)
	if !handled {
		if down {
			v.scrollbar.CancelDrag()
		}
		return
	}
	event.PreventDefault()
	event.StopPropagation()
	v.ScrollTo(offset)
}

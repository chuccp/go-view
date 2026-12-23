package view

import (
	"context"
	"fmt"
	"testing"
)

type virtualTestAdapter struct {
	count             int
	created           int
	reused            int
	bind              int
	ctx               Context
	lifecycleAttached int
	lifecycleDetached int
	viewAttached      int
	viewDetached      int
	viewRecycled      int
}

func (a *virtualTestAdapter) Count() int              { return a.count }
func (*virtualTestAdapter) ViewType(int) ItemViewType { return 0 }
func (a *virtualTestAdapter) CreateViewHolder(ctx Context, _ ItemViewType) *ViewHolder {
	a.ctx = ctx
	return &ViewHolder{Position: -1, StableID: NoStableID}
}
func (a *virtualTestAdapter) BindViewHolder(holder *ViewHolder, position int, _ ...any) {
	if holder.View == nil {
		holder.View = NewTextView(a.ctx)
		a.created++
	} else {
		a.reused++
	}
	holder.View.(*TextView).SetText(fmt.Sprintf("cell %d", position))
	a.bind++
}
func (*virtualTestAdapter) StableID(position int) int64 { return int64(position + 1) }
func (a *virtualTestAdapter) SpanSize(position int) int {
	if position == 0 {
		return 3
	}
	return 1
}
func (a *virtualTestAdapter) OnAttachedToVirtualList(VirtualListNotifier) {
	a.lifecycleAttached++
}
func (a *virtualTestAdapter) OnDetachedFromVirtualList() {
	a.lifecycleDetached++
}
func (a *virtualTestAdapter) OnViewAttached(*ViewHolder) { a.viewAttached++ }
func (a *virtualTestAdapter) OnViewDetached(*ViewHolder) { a.viewDetached++ }
func (a *virtualTestAdapter) OnViewRecycled(*ViewHolder) { a.viewRecycled++ }

type prefetchTestAdapter struct {
	virtualTestAdapter
	requests []PrefetchRequest
	contexts []context.Context
}

type replacingVirtualTestAdapter struct {
	count int
	ctx   Context
}

func (a *replacingVirtualTestAdapter) Count() int              { return a.count }
func (*replacingVirtualTestAdapter) ViewType(int) ItemViewType { return 0 }
func (a *replacingVirtualTestAdapter) CreateViewHolder(ctx Context, _ ItemViewType) *ViewHolder {
	a.ctx = ctx
	return &ViewHolder{Position: -1, StableID: NoStableID}
}
func (a *replacingVirtualTestAdapter) BindViewHolder(holder *ViewHolder, position int, _ ...any) {
	holder.View = NewTextView(a.ctx, fmt.Sprintf("replacement %d", position))
}
func (*replacingVirtualTestAdapter) StableID(position int) int64 { return int64(position + 1) }

func (a *prefetchTestAdapter) Prefetch(ctx context.Context, request PrefetchRequest) {
	a.contexts = append(a.contexts, ctx)
	a.requests = append(a.requests, request)
}

func TestVirtualListViewVirtualizesAndScrolls(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	adapter := &virtualTestAdapter{count: 10000}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewGridLayoutManager(3).SetCellSize(80, 60).SetGap(8)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if list.GetChildAtPosition(0) == nil {
		t.Fatal("first visible item was not attached")
	}
	if attached := len(list.holders); attached == 0 || attached > 24 {
		t.Fatalf("attached holders = %d", attached)
	}
	list.ScrollToPosition(5000)
	host.Paint(canvas)
	cell, ok := list.GetChildAtPosition(5000).(*TextView)
	if !ok || cell.GetText() != "cell 5000" {
		t.Fatalf("cell 5000 = %#v", list.GetChildAtPosition(5000))
	}
	if adapter.reused == 0 {
		t.Fatal("holders were not reused")
	}
	if adapter.lifecycleAttached != 1 || adapter.viewAttached == 0 || adapter.viewDetached == 0 {
		t.Fatalf("lifecycle counters = %+v", adapter)
	}
}

func TestVirtualListPrefetchDirectionAndCancellation(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 160)
	adapter := &prefetchTestAdapter{}
	adapter.count = 500
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(32).SetGap(4)).
		SetOverscan(2).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if len(adapter.requests) != 1 || adapter.requests[0].Direction != PrefetchForward {
		t.Fatalf("initial prefetch = %+v", adapter.requests)
	}
	list.ScrollTo(1000)
	host.Paint(canvas)
	if len(adapter.requests) != 2 || adapter.requests[1].Direction != PrefetchForward {
		t.Fatalf("forward prefetch = %+v", adapter.requests)
	}
	select {
	case <-adapter.contexts[0].Done():
	default:
		t.Fatal("superseded prefetch context was not cancelled")
	}
	list.ScrollTo(400)
	host.Paint(canvas)
	if len(adapter.requests) != 3 || adapter.requests[2].Direction != PrefetchBackward {
		t.Fatalf("backward prefetch = %+v", adapter.requests)
	}
	stats := list.PrefetchStats()
	if stats.Submitted != 3 || stats.Cancelled < 2 {
		t.Fatalf("prefetch stats = %+v", stats)
	}
}

func TestVirtualListViewLinearLayout(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 160)
	adapter := &virtualTestAdapter{count: 500}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(32).SetGap(4)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	first, _ := list.result.VisibleRange.First, list.result.VisibleRange.Last
	if first != 0 || list.result.VisibleRange.Last <= 0 {
		t.Fatalf("visible range = %+v", list.result.VisibleRange)
	}
	list.ScrollTo(320)
	host.Paint(canvas)
	if list.result.VisibleRange.First == 0 {
		t.Fatalf("linear list did not scroll: %+v", list.result.VisibleRange)
	}
}

func TestVirtualListViewNotifiesAndRebinds(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 160)
	adapter := &virtualTestAdapter{count: 20}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(40).SetGap(4)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	before := adapter.bind
	list.NotifyItemChanged(0, "updated")
	host.Paint(canvas)
	if adapter.bind <= before {
		t.Fatal("visible item was not rebound after notification")
	}
	adapter.count = 8
	list.NotifyDataSetChanged()
	host.Paint(canvas)
	if list.result.VisibleRange.Last > 8 {
		t.Fatalf("visible range = %+v", list.result.VisibleRange)
	}
}

func TestVirtualListContentChangeOnlyRebindsTargetHolder(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 160)
	adapter := &virtualTestAdapter{count: 20}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(40).SetGap(4)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	target := list.GetChildAtPosition(1).BaseView()
	before := adapter.bind
	list.NotifyItemChanged(1, "updated")
	host.Paint(canvas)

	if got := adapter.bind - before; got != 1 {
		t.Fatalf("content rebinds = %d, want 1", got)
	}
	if list.GetChildAtPosition(1).BaseView() != target {
		t.Fatal("content change replaced the target holder")
	}
}

func TestVirtualListStructuralNotificationsPreserveHolders(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 200)
	adapter := &virtualTestAdapter{count: 20}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(32).SetGap(4)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	oldFirst := list.GetChildAtPosition(0).BaseView()
	adapter.count++
	list.NotifyItemInserted(0)
	host.Paint(canvas)
	if list.GetChildAtPosition(1).BaseView() != oldFirst {
		t.Fatal("insert did not shift the existing holder")
	}

	oldSecond := list.GetChildAtPosition(2).BaseView()
	adapter.count--
	list.NotifyItemRemoved(1)
	host.Paint(canvas)
	if list.GetChildAtPosition(1).BaseView() != oldSecond {
		t.Fatal("remove did not shift the remaining holder")
	}

	oldThird := list.GetChildAtPosition(3).BaseView()
	list.NotifyItemMoved(3, 0)
	host.Paint(canvas)
	if list.GetChildAtPosition(0).BaseView() != oldThird {
		t.Fatal("move did not preserve the moved holder")
	}
}

func TestVirtualListInsertionAppearsWithoutPointerInteraction(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 200)
	adapter := &virtualTestAdapter{count: 1}
	list := NewVirtualListView(ctx).
		SetLayoutManager(
			NewStaggeredGridLayoutManager(1).
				SetGap(4).
				SetEstimatedItemHeight(32),
		).
		SetOverscan(1).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(&fakeCanvas{})

	adapter.count = 20
	list.NotifyRangeInserted(1, 19)
	canvas := &fakeCanvas{}
	host.Paint(canvas)

	if !fakeCanvasHasText(canvas, "cell 1") {
		t.Fatal("inserted virtual-list rows were not painted without pointer interaction")
	}
	if _, last := list.VisibleRange(); last <= 1 {
		t.Fatalf("visible range after insertion = 0..%d", last)
	}
}

func TestVirtualListExactMeasurementUsesViewportHeight(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 200)
	adapter := &virtualTestAdapter{count: 2}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(32).SetGap(4)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(&fakeCanvas{})
	if list.GetHeight() != 200 {
		t.Fatalf("short virtual list height = %.1f, want exact viewport 200", list.GetHeight())
	}

	adapter.count = 20
	list.NotifyRangeInserted(2, 18)
	canvas := &fakeCanvas{}
	host.Paint(canvas)
	if list.GetHeight() != 200 {
		t.Fatalf("expanded virtual list height = %.1f, want exact viewport 200", list.GetHeight())
	}
	if !fakeCanvasHasText(canvas, "cell 2") {
		t.Fatal("newly inserted rows stayed outside the blank region")
	}
}

func TestVirtualListDetachesReplacedHolderView(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 160)
	adapter := &replacingVirtualTestAdapter{count: 8}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(40).SetGap(4)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(&fakeCanvas{})

	beforeChildren := len(list.children)
	list.NotifyItemChanged(0)
	host.Paint(&fakeCanvas{})

	if len(list.children) != len(list.holders) {
		t.Fatalf(
			"children=%d holders=%d; replaced holder view was not detached",
			len(list.children),
			len(list.holders),
		)
	}
	if len(list.children) > beforeChildren {
		t.Fatalf("holder replacement leaked child views: before=%d after=%d", beforeChildren, len(list.children))
	}
}

func TestVirtualListRebindsHoldersAfterViewportShrink(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 400)
	adapter := &virtualTestAdapter{count: 100}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(32).SetGap(4)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	host.Resize(240, 80)
	host.Paint(canvas)
	before := adapter.bind
	host.Resize(240, 400)
	host.Paint(canvas)

	if adapter.bind <= before {
		t.Fatal("holders released by viewport shrink were not rebound when visible again")
	}
}

func TestVirtualListWheelWorksFromItemChild(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	adapter := &virtualTestAdapter{count: 100}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(30).SetGap(2)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	host.MouseWheel(20, 20, 0, 1)
	if !near(list.ScrollState().Offset, 48) {
		t.Fatalf("wheel offset = %f", list.ScrollState().Offset)
	}
}

func TestVirtualListKeepsWheelOffsetAcrossViewportProbes(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	adapter := &virtualTestAdapter{count: 100}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(30).SetGap(2)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	host.MouseWheel(20, 20, 0, 1)
	if !near(list.ScrollState().Offset, 48) {
		t.Fatalf("wheel offset = %f", list.ScrollState().Offset)
	}

	// Parent containers probe weighted children with several sizes while
	// measuring. A large probe must not discard the user's scroll position.
	list.measure(canvas, MakeMeasureSpec(200, MeasureExactly), MakeMeasureSpec(400, MeasureExactly))
	host.Paint(canvas)
	if !near(list.ScrollState().Offset, 48) {
		t.Fatalf("offset after viewport probes = %f", list.ScrollState().Offset)
	}
}

func TestVirtualListScrollbarDragsFromItemChild(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	adapter := &virtualTestAdapter{count: 100}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(30).SetGap(2)).
		SetAdapter(adapter).
		SetScrollbar(ScrollbarOptions{Visible: true, Interactive: true, Width: 8})
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if target := root.hitTest(195, 10); target != list.View {
		t.Fatalf("scrollbar hit target = %p, want list %p", target, list.View)
	}
	host.MouseDown(195, 10, MouseLeft)
	host.MouseMove(195, 50)
	host.MouseUp(195, 50, MouseLeft)
	if list.ScrollState().Offset <= 0 {
		t.Fatalf("scrollbar drag offset = %f", list.ScrollState().Offset)
	}
}

func TestVirtualListScrollbarReleaseOutsideStopsDrag(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	adapter := &virtualTestAdapter{count: 100}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(30).SetGap(2)).
		SetAdapter(adapter).
		SetScrollbar(ScrollbarOptions{Visible: true, Interactive: true, Width: 8})
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	host.MouseDown(195, 10, MouseLeft)
	host.MouseMove(195, 80)
	host.MouseUp(250, 140, MouseLeft)
	released := list.ScrollState().Offset
	host.MouseMove(195, 30)
	host.MouseMove(195, 90)
	if !near(list.ScrollState().Offset, released) {
		t.Fatalf("offset changed after release: before=%f after=%f", released, list.ScrollState().Offset)
	}
}

func TestGridLayoutManagerSpanSize(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	adapter := &virtualTestAdapter{count: 8}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewGridLayoutManager(3).SetCellSize(80, 60).SetGap(8)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if len(list.result.Items) < 5 {
		t.Fatalf("layout items = %+v", list.result.Items)
	}
	if list.result.Items[0].SpanSize != 3 || list.result.Items[1].SpanSize != 1 {
		t.Fatalf("spans = %d,%d", list.result.Items[0].SpanSize, list.result.Items[1].SpanSize)
	}
	if list.result.Items[0].ViewBounds.Top == list.result.Items[1].ViewBounds.Top {
		t.Fatal("full-span first item did not start its own row")
	}
}

func TestVirtualListViewDecorationOffsetsDoNotStretchItem(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 240, 160)
	adapter := &virtualTestAdapter{count: 20}
	decoration := &virtualTestDecoration{inset: Insets{Left: 4, Top: 3, Right: 6, Bottom: 5}}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(40).SetGap(4)).
		SetAdapter(adapter).
		AddItemDecoration(decoration)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	item := list.result.Items[0]
	if !near(item.ViewBounds.Width(), item.SlotBounds.Width()-10) ||
		!near(item.ViewBounds.Height(), item.SlotBounds.Height()-8) {
		t.Fatalf("view bounds = %+v slot = %+v", item.ViewBounds, item.SlotBounds)
	}
}

func TestGridViewColumnCountUsesVirtualLayoutManager(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 360, 200)
	grid := NewGridView(ctx).SetColumnCount(3).SetCellSize(80, 60).SetGap(8)
	grid.SetAdapter(&gridTestAdapter{count: 9})
	root.SetContent(grid)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	first := grid.result.Items[0]
	second := grid.result.Items[1]
	third := grid.result.Items[2]
	if first.SpanIndex != 0 || second.SpanIndex != 1 || third.SpanIndex != 2 {
		t.Fatalf("span indexes = %d,%d,%d", first.SpanIndex, second.SpanIndex, third.SpanIndex)
	}
	if first.ViewBounds.Top != second.ViewBounds.Top || second.ViewBounds.Top != third.ViewBounds.Top {
		t.Fatalf("first row tops = %f,%f,%f", first.ViewBounds.Top, second.ViewBounds.Top, third.ViewBounds.Top)
	}
}

type virtualTestDecoration struct {
	inset Insets
}

func (d *virtualTestDecoration) ItemOffsets(ItemInfo, Size) Insets { return d.inset }
func (*virtualTestDecoration) DrawBehindItems(Canvas, ViewRef, DecorationState, []ItemLayout) {
}
func (*virtualTestDecoration) DrawOverItems(Canvas, ViewRef, DecorationState, []ItemLayout) {
}

package view

import (
	"fmt"
	"reflect"
	"testing"
)

type nestedScrollTestHost struct {
	*LinearLayout
	preCalls  int
	postCalls int
}

func newNestedScrollTestHost(ctx Context) *nestedScrollTestHost {
	host := &nestedScrollTestHost{}
	host.LinearLayout = NewLinearLayout(ctx, Vertical)
	host.LinearLayout.View.content = host
	return host
}

func (h *nestedScrollTestHost) DispatchNestedPreScroll(dx, dy float32) (float32, float32, bool) {
	h.preCalls++
	return 0, 0, false
}

func (h *nestedScrollTestHost) DispatchNestedScroll(_, _, unconsumedX, unconsumedY float32) (float32, float32) {
	h.postCalls++
	return unconsumedX, unconsumedY
}

func (*nestedScrollTestHost) StopNestedScroll() {}

func TestDiffKeyedSlices(t *testing.T) {
	oldItems := []string{"a", "b", "c"}
	newItems := []string{"b", "c", "d"}
	diff := DiffKeyedSlices(
		oldItems,
		newItems,
		func(value string) string { return value },
		func(left, right string) bool { return left == right },
		nil,
	)
	if len(diff.Removed) != 1 || diff.Removed[0].Position != 0 {
		t.Fatalf("removed = %+v", diff.Removed)
	}
	if len(diff.Inserted) != 1 || diff.Inserted[0].Position != 2 {
		t.Fatalf("inserted = %+v", diff.Inserted)
	}
}

type recordingListNotifier struct {
	calls []string
}

func (n *recordingListNotifier) NotifyItemInserted(position int) {
	n.calls = append(n.calls, "insert:"+itoa(position))
}
func (n *recordingListNotifier) NotifyItemRemoved(position int) {
	n.calls = append(n.calls, "remove:"+itoa(position))
}
func (n *recordingListNotifier) NotifyRangeInserted(start, count int) {
	n.calls = append(n.calls, "range_insert")
}
func (n *recordingListNotifier) NotifyRangeRemoved(start, count int) {
	n.calls = append(n.calls, "range_remove")
}
func (n *recordingListNotifier) NotifyItemChanged(position int, payloads ...any) {
	n.calls = append(n.calls, "change:"+itoa(position))
}
func (n *recordingListNotifier) NotifyItemMoved(from, to int) {
	n.calls = append(n.calls, "move")
}
func (n *recordingListNotifier) NotifyRangeChanged(start, count int) {
	n.calls = append(n.calls, "range_change")
}
func (n *recordingListNotifier) NotifyDataSetChanged() {
	n.calls = append(n.calls, "all")
}

func TestKeyedDiffAppliesNotifications(t *testing.T) {
	diff := DiffKeyedSlices(
		[]string{"a", "b", "c"},
		[]string{"b", "c", "d"},
		func(value string) string { return value },
		func(left, right string) bool { return left == right },
		nil,
	)
	notifier := &recordingListNotifier{}
	diff.ApplyToNotifier(notifier)
	if got, want := notifier.calls, []string{"remove:0", "range_insert"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("notifications = %v, want %v", got, want)
	}
}

func itoa(value int) string {
	return fmt.Sprint(value)
}

func TestSelectionControllerUsesStableIDs(t *testing.T) {
	ctx := &testContext{}
	adapter := &virtualTestAdapter{count: 6}
	list := NewVirtualListView(ctx).SetAdapter(adapter)
	selection := NewSelectionController(list)
	if !selection.Toggle(1) || !selection.Toggle(3) || selection.Count() != 2 {
		t.Fatalf("selection = %#v", selection.SelectedIDs())
	}
	if !reflect.DeepEqual(selection.SelectedIDs(), []int64{2, 4}) {
		t.Fatalf("selected IDs = %v", selection.SelectedIDs())
	}
	selection.SetMode(SelectionSingle)
	selection.Toggle(4)
	if !reflect.DeepEqual(selection.SelectedIDs(), []int64{5}) {
		t.Fatalf("single selection = %v", selection.SelectedIDs())
	}
}

func TestReorderControllerState(t *testing.T) {
	list := NewVirtualListView(&testContext{}).SetAdapter(&virtualTestAdapter{count: 5})
	reorder := NewReorderController(list).OnMove(func(from, to int) bool {
		return from == 1 && to == 3
	})
	if !reorder.Begin(1) {
		t.Fatal("reorder did not begin")
	}
	reorder.UpdateTarget(3)
	if from, target := reorder.State(); from != 1 || target != 3 {
		t.Fatalf("state = %d -> %d", from, target)
	}
	if !reorder.Commit() {
		t.Fatal("reorder did not commit")
	}
}

func TestVirtualListSmoothScrollFallback(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewLinearLayoutManager(AxisVertical).SetItemSize(30).SetGap(2)).
		SetAdapter(&virtualTestAdapter{count: 100})
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	list.SmoothScrollTo(120)
	if !near(list.ScrollState().Offset, 120) {
		t.Fatalf("smooth scroll offset = %f", list.ScrollState().Offset)
	}
}

func TestVirtualListDispatchesNestedScroll(t *testing.T) {
	ctx := &testContext{}
	parent := newNestedScrollTestHost(ctx)
	child := NewVirtualListView(ctx).SetAdapter(&virtualTestAdapter{count: 100})
	parent.AddView(child)
	child.DispatchNestedPreScroll(0, 20)
	if parent.preCalls != 1 {
		t.Fatalf("pre calls = %d", parent.preCalls)
	}
	child.DispatchNestedScroll(0, 10, 0, 10)
	if parent.postCalls != 1 {
		t.Fatalf("post calls = %d", parent.postCalls)
	}
}

type staggeredTestAdapter struct {
	ctx  Context
	rows []float32
}

func (a *staggeredTestAdapter) Count() int              { return len(a.rows) }
func (*staggeredTestAdapter) ViewType(int) ItemViewType { return 0 }
func (a *staggeredTestAdapter) CreateViewHolder(ctx Context, _ ItemViewType) *ViewHolder {
	a.ctx = ctx
	return &ViewHolder{Position: -1, StableID: NoStableID}
}
func (a *staggeredTestAdapter) BindViewHolder(holder *ViewHolder, position int, _ ...any) {
	if holder.View == nil {
		holder.View = NewFrameLayout(a.ctx)
	}
	holder.View.BaseView().SetMinimumHeight(a.rows[position])
}
func (*staggeredTestAdapter) StableID(position int) int64 { return int64(position + 1) }

func TestStaggeredGridVariableHeights(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 420, 240)
	adapter := &staggeredTestAdapter{rows: []float32{60, 90, 50, 120, 70, 140, 80, 40, 100, 75, 55, 110}}
	list := NewVirtualListView(ctx).
		SetLayoutManager(NewStaggeredGridLayoutManager(3).SetGap(6).SetEstimatedItemHeight(80)).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if list.GetChildAtPosition(0) == nil {
		t.Fatal("staggered grid attached no items")
	}
	byColumn := map[int]float32{}
	for _, item := range list.result.Items {
		if previous, ok := byColumn[item.SpanIndex]; ok && item.ViewBounds.Top < previous {
			t.Fatalf("item %d overlaps column %d", item.Position, item.SpanIndex)
		}
		byColumn[item.SpanIndex] = item.ViewBounds.Bottom
	}
	if list.contentExtent.Height <= 80 {
		t.Fatalf("content height = %f", list.contentExtent.Height)
	}
}

func TestStaggeredGridFillsViewportWhenEstimateIsTooLarge(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 360, 500)
	rows := make([]float32, 40)
	for index := range rows {
		rows[index] = 52
	}
	adapter := &staggeredTestAdapter{rows: rows}
	list := NewVirtualListView(ctx).
		SetLayoutManager(
			NewStaggeredGridLayoutManager(1).
				SetGap(6).
				SetEstimatedItemHeight(320),
		).
		SetAdapter(adapter)
	root.SetContent(list)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	first, last := list.VisibleRange()
	if first != 0 || last < 8 {
		t.Fatalf("visible range = %d..%d after oversized estimate", first, last)
	}
	if child := list.GetChildAtPosition(last - 1); child == nil {
		t.Fatalf("last visible position %d has no attached holder", last-1)
	}
	if list.contentExtent.Height >= float32(len(rows))*320 {
		t.Fatalf("content height did not converge to measured rows: %f", list.contentExtent.Height)
	}
}

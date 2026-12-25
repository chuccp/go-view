package view

import "testing"

func TestFlexLayoutGrowAndGap(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 100)

	flex := NewFlexLayout(ctx).SetGap(10)
	first := NewTextView(ctx, "first")
	first.SetSize(50, 20)
	second := NewTextView(ctx, "second")
	second.SetSize(0, 20)
	second.SetFlex(1, 1, 0)
	third := NewTextView(ctx, "third")
	third.SetSize(50, 20)

	flex.AddView(first)
	flex.AddView(second)
	flex.AddView(third)
	root.SetContent(flex)
	root.Process()

	if !near(first.bounds.Left, 0) || !near(second.bounds.Left, 60) || !near(third.bounds.Left, 250) {
		t.Fatalf("flex lefts = %v, %v, %v", first.bounds.Left, second.bounds.Left, third.bounds.Left)
	}
	if !near(second.GetWidth(), 180) {
		t.Fatalf("grow width = %v, want 180", second.GetWidth())
	}
}

func TestFlexLayoutShrinkAndWrapJustify(t *testing.T) {
	ctx := &testContext{}
	shrinkRoot, _ := newTestRoot(ctx, 200, 80)
	shrink := NewFlexLayout(ctx)
	first := NewTextView(ctx, "first")
	first.SetSize(150, 20)
	first.SetFlex(0, 1, FlexBasisAuto)
	second := NewTextView(ctx, "second")
	second.SetSize(150, 20)
	second.SetFlex(0, 1, FlexBasisAuto)
	shrink.AddView(first)
	shrink.AddView(second)
	shrinkRoot.SetContent(shrink)
	shrinkRoot.Process()
	if !near(first.GetWidth(), 100) || !near(second.GetWidth(), 100) || !near(second.bounds.Left, 100) {
		t.Fatalf("shrunk widths/left = %v/%v/%v", first.GetWidth(), second.GetWidth(), second.bounds.Left)
	}

	wrapRoot, _ := newTestRoot(ctx, 100, 100)
	wrapped := NewFlexLayout(ctx).SetWrap(FlexWrapOn).SetJustifyContent(JustifyCenter)
	var items []*TextView
	for _, text := range []string{"a", "b", "c"} {
		item := NewTextView(ctx, text)
		item.SetSize(60, 20)
		items = append(items, item)
		wrapped.AddView(item)
	}
	wrapRoot.SetContent(wrapped)
	wrapRoot.Process()
	for i, item := range items {
		if !near(item.bounds.Left, 20) || !near(item.bounds.Top, float32(i*20)) {
			t.Fatalf("wrapped item %d bounds = %+v", i, item.bounds)
		}
	}
}

func TestFlexLayoutGrowRedistributesAfterMaxWidthClamp(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 60)
	flex := NewFlexLayout(ctx)
	first := NewTextView(ctx, "first")
	first.SetSize(100, 20)
	first.SetMaximumWidth(120)
	first.SetFlex(1, 1, FlexBasisAuto)
	second := NewTextView(ctx, "second")
	second.SetSize(100, 20)
	second.SetFlex(1, 1, FlexBasisAuto)
	flex.AddView(first)
	flex.AddView(second)
	root.SetContent(flex)
	root.Process()

	if !near(first.GetWidth(), 120) || !near(second.GetWidth(), 180) {
		t.Fatalf("constrained grow widths = %v/%v, want 120/180", first.GetWidth(), second.GetWidth())
	}
	if !near(second.bounds.Left, 120) || !near(second.bounds.Right, 300) {
		t.Fatalf("redistributed grow bounds = %+v", second.bounds)
	}
}

func TestFlexLayoutShrinkStopsAtMinWidthAndRedistributes(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 60)
	flex := NewFlexLayout(ctx)
	first := NewTextView(ctx, "first")
	first.SetSize(150, 20)
	first.SetMinimumWidth(120)
	first.SetFlex(0, 1, FlexBasisAuto)
	second := NewTextView(ctx, "second")
	second.SetSize(150, 20)
	second.SetFlex(0, 1, FlexBasisAuto)
	flex.AddView(first)
	flex.AddView(second)
	root.SetContent(flex)
	root.Process()

	if !near(first.GetWidth(), 120) || !near(second.GetWidth(), 80) {
		t.Fatalf("constrained shrink widths = %v/%v, want 120/80", first.GetWidth(), second.GetWidth())
	}
	if !near(second.bounds.Left, 120) || !near(second.bounds.Right, 200) {
		t.Fatalf("redistributed shrink bounds = %+v", second.bounds)
	}
}

func TestFlexLayoutShrinkFreezesAtZeroFloorAndRedistributes(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 100, 60)
	flex := NewFlexLayout(ctx)
	first := NewTextView(ctx, "first")
	first.SetSize(50, 20)
	first.SetFlex(0, 10, FlexBasisAuto)
	second := NewTextView(ctx, "second")
	second.SetSize(200, 20)
	second.SetFlex(0, 1, FlexBasisAuto)
	flex.AddView(first)
	flex.AddView(second)
	root.SetContent(flex)
	root.Process()

	if !near(first.GetWidth(), 0) || !near(second.GetWidth(), 100) {
		t.Fatalf("zero-floor shrink widths = %v/%v, want 0/100", first.GetWidth(), second.GetWidth())
	}
	if !near(second.bounds.Left, 0) || !near(second.bounds.Right, 100) {
		t.Fatalf("zero-floor redistributed bounds = %+v", second.bounds)
	}
}

func TestFlexLayoutAlignSelfStretch(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 100, 60)
	flex := NewFlexLayout(ctx)
	stretched := NewTextView(ctx, "stretch")
	stretched.SetSize(40, 0)
	stretched.SetAlignSelf(AlignSelfStretch)
	flex.AddView(stretched)
	root.SetContent(flex)
	root.Process()

	if !near(stretched.GetHeight(), 60) {
		t.Fatalf("stretched height = %v, want 60", stretched.GetHeight())
	}
}

func TestFlexColumnGrowReservesFixedChildren(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 300)
	flex := NewFlexLayout(ctx).SetDirection(FlexColumn).SetGap(10)
	grow := NewTextView(ctx, "grow")
	grow.SetSize(MatchParent, 0)
	grow.SetFlex(1, 1, 0)
	fixed := NewTextView(ctx, "fixed")
	fixed.SetSize(MatchParent, 40)
	flex.AddView(grow)
	flex.AddView(fixed)
	root.SetContent(flex)
	root.Process()

	if !near(grow.GetHeight(), 250) || !near(fixed.bounds.Top, 260) {
		t.Fatalf("grow=%v fixed=%+v", grow.GetHeight(), fixed.bounds)
	}
}

func TestGridLayoutTracksAndPlacement(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)

	grid := NewGridLayout(ctx).
		SetColumns(GridFixedTrack(100), GridFractionTrack(1)).
		SetRows(GridAutoTrack(), GridAutoTrack()).
		SetGap(10)
	first := NewTextView(ctx, "first")
	first.SetSize(50, 20)
	first.SetGrid(1, 1, 1, 1)
	second := NewTextView(ctx, "second")
	second.SetSize(50, 30)
	second.SetGrid(1, 2, 1, 1)
	third := NewTextView(ctx, "third")
	third.SetSize(50, 40)
	third.SetGrid(2, 1, 1, 2)
	grid.AddView(first)
	grid.AddView(second)
	grid.AddView(third)

	root.SetContent(grid)
	root.Process()

	if !near(grid.columnSizes[0], 100) || !near(grid.columnSizes[1], 190) {
		t.Fatalf("column sizes = %v", grid.columnSizes)
	}
	if !near(second.bounds.Left, 110) || !near(third.bounds.Top, 100) {
		t.Fatalf("placement first=%+v second=%+v third=%+v", first.bounds, second.bounds, third.bounds)
	}
}

func TestGridLayoutAutoPlacementWithSpan(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 220, 160)
	grid := NewGridLayout(ctx).
		SetColumns(GridFractionTrack(1), GridFractionTrack(1)).
		SetGap(10)

	span := NewTextView(ctx, "span")
	span.SetSize(0, 20)
	span.SetGrid(1, 1, 1, 2)
	next := NewTextView(ctx, "next")
	next.SetSize(50, 20)
	last := NewTextView(ctx, "last")
	last.SetSize(50, 20)
	grid.AddView(span)
	grid.AddView(next)
	grid.AddView(last)
	root.SetContent(grid)
	root.Process()

	if !near(next.bounds.Top, 85) || !near(next.bounds.Left, 0) ||
		!near(last.bounds.Top, 85) || !near(last.bounds.Left, 115) {
		t.Fatalf("auto placement next=%+v last=%+v", next.bounds, last.bounds)
	}
}

func TestGridAutoTracksIgnoreMatchParentDuringIntrinsicSizing(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 80)
	grid := NewGridLayout(ctx).SetColumns(GridAutoTrack(), GridAutoTrack())
	first := NewTextView(ctx, "first")
	first.SetSize(MatchParent, 20)
	first.SetGrid(1, 1, 1, 1)
	second := NewTextView(ctx, "second")
	second.SetSize(20, 20)
	second.SetGrid(1, 2, 1, 1)
	grid.AddView(first)
	grid.AddView(second)
	root.SetContent(grid)
	root.Process()

	total := grid.columnSizes[0] + grid.columnSizes[1]
	if !near(total, 200) || grid.columnSizes[0] >= 200 ||
		!near(second.bounds.Left, grid.columnSizes[0]) {
		t.Fatalf("auto columns = %v, second left = %v", grid.columnSizes, second.bounds.Left)
	}
}

func TestInflateFlexAndGridLayouts(t *testing.T) {
	res := loadTestResources(t, map[string]string{
		"layout/main.xml": `<LinearLayout orientation="vertical">
			<FlexLayout direction="row" wrap="wrap" justify="space-between"
				alignItems="stretch" gap="8">
				<TextView id="@+id/flex-a" layout_height="10" layout_flex="1 1 0" />
				<TextView id="@+id/flex-b" layout_width="60" layout_height="10" layout_alignSelf="center" />
			</FlexLayout>
			<GridLayout columns="96dp, 1fr" rows="auto, minmax(24dp, 1fr)"
				rowGap="6" columnGap="8">
				<TextView id="@+id/grid-a" layout_width="40" layout_height="10"
					layout_gridRow="1" layout_gridColumn="1" layout_gridRowSpan="1" layout_gridColumnSpan="1" />
				<TextView id="@+id/grid-b" layout_width="40" layout_height="10" layout_gridColumn="2" />
			</GridLayout>
		</LinearLayout>`,
	})
	ctx := &testContext{res: res}
	root, err := res.Inflate(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	column := root.content.(*LinearLayout)
	flex := column.children[0]
	if _, ok := flex.content.(*FlexLayout); !ok || flex.tag != "FlexLayout" {
		t.Fatalf("flex type/tag = %T/%q", flex.content, flex.tag)
	}
	flexLayout := flex.content.(*FlexLayout)
	if flexLayout.direction != FlexRow || flexLayout.wrap != FlexWrapOn ||
		flexLayout.justify != JustifySpaceBetween || flexLayout.alignItems != Stretch {
		t.Fatalf("flex config = %+v", flexLayout)
	}
	flexA := flex.children[0]
	if flexA.lp.Flex == nil || !near(flexA.lp.Flex.Grow, 1) ||
		!near(flexA.lp.Flex.Shrink, 1) || !near(flexA.lp.Flex.Basis, 0) {
		t.Fatalf("flex item = %+v", flexA.lp.Flex)
	}

	grid := column.children[1]
	gridLayout := grid.content.(*GridLayout)
	if len(gridLayout.columns) != 2 || !near(gridLayout.columns[0].Size, 96) ||
		!near(gridLayout.columns[1].Weight, 1) || !near(gridLayout.rowGap, 6) ||
		!near(gridLayout.columnGap, 8) {
		t.Fatalf("grid tracks/gaps = %+v %v %v", gridLayout.columns, gridLayout.rowGap, gridLayout.columnGap)
	}
	if len(gridLayout.rows) != 2 || !near(gridLayout.rows[1].Size, 24) ||
		!near(gridLayout.rows[1].Weight, 1) {
		t.Fatalf("grid rows = %+v", gridLayout.rows)
	}
	gridB := grid.children[1]
	if gridB.lp.Grid == nil || gridB.lp.Grid.Column != 2 {
		t.Fatalf("grid item = %+v", gridB.lp.Grid)
	}
}

package view

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestGridTrackMinimumAndMaximumCapsFractionGrowth(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 80)
	grid := NewGridLayout(ctx).
		SetColumns(
			GridMinMaxTrack(80, 120, 1),
			GridMinMaxTrack(50, 200, 1),
		)
	first := fixedMeasureView(ctx, 40, 20)
	first.SetGrid(1, 1, 1, 1)
	second := fixedMeasureView(ctx, 40, 20)
	second.SetGrid(1, 2, 1, 1)
	grid.AddView(first)
	grid.AddView(second)
	root.SetContent(grid)
	root.Process()

	if len(grid.columnSizes) != 2 ||
		!near(grid.columnSizes[0], 120) ||
		!near(grid.columnSizes[1], 180) {
		t.Fatalf("bounded fractional columns = %v, want [120 180]", grid.columnSizes)
	}
}

func TestGridAutoFillAndAutoFitRepeatTracks(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 350, 120)
	fill := NewGridLayout(ctx).
		SetColumns(GridAutoFillTrack(GridFixedTrack(100))).
		SetGap(10)
	for index := 0; index < 4; index++ {
		child := fixedMeasureView(ctx, 20, 20)
		fill.AddView(child)
	}
	root.SetContent(fill)
	root.Process()
	if len(fill.layoutColumns) != 3 || len(fill.columnSizes) != 3 {
		t.Fatalf("auto-fill columns = %d sizes=%v", len(fill.layoutColumns), fill.columnSizes)
	}

	root, _ = newTestRoot(ctx, 350, 120)
	fit := NewGridLayout(ctx).
		SetColumns(GridAutoFitTrack(GridMinMaxTrack(100, 0, 1))).
		SetGap(10)
	for index := 0; index < 2; index++ {
		fit.AddView(fixedMeasureView(ctx, 20, 20))
	}
	root.SetContent(fit)
	root.Process()
	if len(fit.layoutColumns) != 2 || len(fit.columnSizes) != 2 ||
		!near(fit.columnSizes[0], 170) || !near(fit.columnSizes[1], 170) {
		t.Fatalf("auto-fit columns=%d sizes=%v, want two 170 tracks",
			len(fit.layoutColumns), fit.columnSizes)
	}
}

func TestNamedGridAreasResolveAndMissingAreaIsReported(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 120)
	grid := NewGridLayout(ctx).
		SetColumns(GridFractionTrack(1), GridFractionTrack(1)).
		SetRows(GridFixedTrack(30), GridFixedTrack(60)).
		SetGridArea("header", GridArea{Row: 1, Column: 1, ColumnSpan: 2}).
		SetGridArea("main", GridArea{Row: 2, Column: 1}).
		SetGridArea("aside", GridArea{Row: 2, Column: 2})
	header := fixedMeasureView(ctx, 20, 20)
	header.SetGridArea("header")
	main := fixedMeasureView(ctx, 20, 20)
	main.SetGridArea("main")
	aside := fixedMeasureView(ctx, 20, 20)
	aside.SetGridArea("aside")
	grid.AddView(header)
	grid.AddView(main)
	grid.AddView(aside)
	root.SetContent(grid)
	root.Process()

	if !near(main.bounds.Left, 0) || !near(main.bounds.Top, 30) ||
		!near(aside.bounds.Left, 100) || !near(aside.bounds.Top, 30) ||
		!near(header.bounds.Left, 0) || !near(header.bounds.Top, 0) {
		t.Fatalf("named area bounds header=%+v main=%+v aside=%+v",
			header.bounds, main.bounds, aside.bounds)
	}
	if err := grid.LastLayoutError(); err != nil {
		t.Fatalf("valid named areas reported %v", err)
	}

	missing := fixedMeasureView(ctx, 20, 20)
	missing.SetGridArea("missing")
	grid.AddView(missing)
	root.Process()
	if err := grid.LastLayoutError(); err == nil ||
		!strings.Contains(err.Error(), `"missing"`) {
		t.Fatalf("missing area error = %v", err)
	}
}

func TestGridDenseBackfillsEarlierGapsUnlikeSparsePlacement(t *testing.T) {
	placement := func(dense bool) Rect {
		ctx := &testContext{}
		root, _ := newTestRoot(ctx, 200, 200)
		grid := NewGridLayout(ctx).
			SetColumns(GridFixedTrack(100), GridFixedTrack(100)).
			SetRows(
				GridFixedTrack(20),
				GridFixedTrack(20),
				GridFixedTrack(20),
			).
			SetDense(dense)
		first := fixedMeasureView(ctx, 20, 20)
		span := fixedMeasureView(ctx, 20, 20)
		span.SetGrid(0, 0, 1, 2)
		last := fixedMeasureView(ctx, 20, 20)
		grid.AddView(first)
		grid.AddView(span)
		grid.AddView(last)
		root.SetContent(grid)
		root.Process()
		return last.bounds
	}
	dense := placement(true)
	sparse := placement(false)
	if dense.Left != 100 || dense.Top != 0 {
		t.Fatalf("dense backfill = %+v, want (100,0)", dense)
	}
	if sparse.Left != 0 || sparse.Top != 40 {
		t.Fatalf("sparse placement = %+v, want (0,40)", sparse)
	}
}

func TestGridXMLSupportsRepeatBoundsAreasAndSparsePlacement(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(`<GridLayout
			columns="repeat(auto-fit, minmax(80dp, 1fr))"
			rows="repeat(2, auto)"
			rowGap="4dp" columnGap="8dp"
			gridDense="false"
			gridAreas="main:1,1,1,2;aside:2,1,1,1">
			<View layout_gridArea="main" />
			<View layout_gridArea="aside" />
		</GridLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	grid := root.content.(*GridLayout)
	if grid.Dense() ||
		len(grid.columns) != 1 ||
		grid.columns[0].Repeat == nil ||
		grid.columns[0].Repeat.Mode != GridRepeatAutoFit ||
		grid.columns[0].Repeat.Track.MinSize != 80 ||
		grid.columns[0].Repeat.Track.Weight != 1 ||
		len(grid.rows) != 1 ||
		grid.rows[0].Repeat == nil ||
		grid.rows[0].Repeat.Count != 2 ||
		grid.areas["main"].ColumnSpan != 2 ||
		grid.areas["aside"].Row != 2 ||
		root.children[0].lp.Grid.Area != "main" {
		t.Fatalf("inflated advanced grid = columns:%+v rows:%+v areas:%+v",
			grid.columns, grid.rows, grid.areas)
	}
	root.SetSize(350, 120)
	root.measuredW, root.measuredH = 350, 120
	grid.prepare(grid.View, MakeMeasureSpec(350, MeasureExactly), 350,
		MakeMeasureSpec(120, MeasureExactly), 120)
	if len(grid.layoutColumns) != 2 {
		t.Fatalf("auto-fit explicit placements produced %d columns, want 2",
			len(grid.layoutColumns))
	}
}

func TestGridTemplateResolutionReusesMatchingConstraintResults(t *testing.T) {
	ctx := &testContext{}
	grid := NewGridLayout(ctx).
		SetColumns(GridAutoFitTrack(GridMinMaxTrack(80, 0, 1))).
		SetRows(GridRepeatTrack(2, GridFixedTrack(24)))
	columns := MakeMeasureSpec(350, MeasureExactly)
	rows := MakeMeasureSpec(120, MeasureExactly)

	firstColumns, firstColumnRuns, err := grid.resolveGridTemplate(
		gridColumnAxis, grid.columns, columns.Mode, columns.Size, grid.columnGap,
	)
	if err != nil || len(firstColumns) != 4 || len(firstColumnRuns) != 1 {
		t.Fatalf("first column resolution = columns:%v runs:%v err:%v",
			firstColumns, firstColumnRuns, err)
	}
	// Auto-fit collapse mutates the returned slice. The cached resolution must
	// retain an independent copy for the next measure pass.
	firstColumns = firstColumns[1:]
	cachedColumns, cachedRuns, err := grid.resolveGridTemplate(
		gridColumnAxis, grid.columns, columns.Mode, columns.Size, grid.columnGap,
	)
	if err != nil || len(cachedColumns) != 4 || len(cachedRuns) != 1 ||
		grid.templateBuild != 1 {
		t.Fatalf("cached column resolution = columns:%v runs:%v builds:%d err:%v",
			cachedColumns, cachedRuns, grid.templateBuild, err)
	}

	_, _, err = grid.resolveGridTemplate(
		gridColumnAxis,
		grid.columns,
		columns.Mode,
		420,
		grid.columnGap,
	)
	if err != nil || grid.templateBuild != 2 {
		t.Fatalf("constraint change builds=%d err=%v", grid.templateBuild, err)
	}
	_, _, err = grid.resolveGridTemplate(
		gridRowAxis, grid.rows, rows.Mode, rows.Size, grid.rowGap,
	)
	if err != nil || grid.templateBuild != 3 {
		t.Fatalf("axis resolution builds=%d err=%v", grid.templateBuild, err)
	}

	grid.SetColumns(GridFixedTrack(100))
	_, _, err = grid.resolveGridTemplate(
		gridColumnAxis, grid.columns, columns.Mode, columns.Size, grid.columnGap,
	)
	if err != nil || grid.templateBuild != 4 {
		t.Fatalf("template invalidation builds=%d err=%v", grid.templateBuild, err)
	}
}

func TestNestedGridSharesResolvedParentColumns(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 310, 80)
	parent := NewGridLayout(ctx).
		SetColumns(
			GridFixedTrack(80),
			GridFixedTrack(120),
			GridFixedTrack(100),
		).
		SetRows(GridFixedTrack(80)).
		SetColumnGap(10)
	nested := NewGridLayout(ctx).
		SetColumns(GridFixedTrack(30)).
		SetSharedParentColumns(2, 2).
		SetRows(GridFixedTrack(40))
	nested.SetGrid(1, 2, 1, 2)
	first := fixedMeasureView(ctx, 20, 20)
	first.SetGrid(1, 1, 1, 1)
	second := fixedMeasureView(ctx, 20, 20)
	second.SetGrid(1, 2, 1, 1)
	nested.AddView(first)
	nested.AddView(second)
	parent.AddView(nested)
	root.SetContent(parent)
	root.Process()

	if len(nested.columnSizes) != 2 ||
		!near(nested.columnSizes[0], 120) ||
		!near(nested.columnSizes[1], 100) ||
		!near(nested.layoutColGap, 10) {
		t.Fatalf("shared nested columns = %v gap=%v",
			nested.columnSizes, nested.layoutColGap)
	}
	if !near(nested.bounds.Left, 90) ||
		!near(nested.bounds.Width(), 230) ||
		!near(second.bounds.Left, 130) {
		t.Fatalf("nested alignment bounds parent=%+v second=%+v",
			nested.bounds, second.bounds)
	}
	if err := nested.LastLayoutError(); err != nil {
		t.Fatalf("valid shared columns reported %v", err)
	}
}

func TestSharedGridColumnsValidateParentRangeAndXML(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"layout/main.xml": &fstest.MapFile{Data: []byte(`<GridLayout columns="80dp,120dp">
			<GridLayout id="@+id/nested" gridParentColumns="1,2" columns="40dp">
				<View />
			</GridLayout>
		</GridLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	root, err := resources.Inflate(&testContext{res: resources}, "main")
	if err != nil {
		t.Fatal(err)
	}
	nested, ok := root.FindViewById[GridLayout]("nested")
	if !ok || nested.sharedColumnStart != 1 ||
		nested.sharedColumnSpan != 2 {
		t.Fatalf("inflated shared columns = %+v", nested)
	}

	ctx := &testContext{}
	layoutRoot, _ := newTestRoot(ctx, 200, 80)
	parent := NewGridLayout(ctx).SetColumns(GridFixedTrack(100))
	child := NewGridLayout(ctx).SetSharedParentColumns(2, 2)
	parent.AddView(child)
	layoutRoot.SetContent(parent)
	layoutRoot.Process()
	if err := child.LastLayoutError(); err == nil ||
		!strings.Contains(err.Error(), "exceed") {
		t.Fatalf("out-of-range shared columns error = %v", err)
	}
}

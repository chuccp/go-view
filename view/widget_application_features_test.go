package view

import "testing"

type insetTestContext struct {
	*testContext
	insets Insets
}

func (c insetTestContext) TitleBarInsets() Insets { return c.insets }

func TestTitleBarAppliesInsetsAndSlots(t *testing.T) {
	ctx := insetTestContext{testContext: &testContext{}, insets: Insets{Left: 70, Top: 4, Right: 8}}
	bar := NewTitleBar(ctx, "Editor")
	bar.SetLeading(NewIcon(ctx, MustParseSVG([]byte(
		`<svg viewBox="0 0 16 16"><rect width="16" height="16" fill="currentColor"/></svg>`,
	))))
	bar.SetTrailing(NewButton(ctx, "Save"))
	if !bar.windowDrag {
		t.Fatal("title bar is not draggable")
	}
	if bar.padding.Left != 82 || bar.padding.Right != 20 || bar.padding.Top < 4 {
		t.Fatalf("title bar insets not applied: %+v", bar.padding)
	}
	if bar.title.GetText() != "Editor" {
		t.Fatalf("title = %q", bar.title.GetText())
	}
}

func TestRichTabSpecUpdatesWithoutRebuildingPage(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 500, 240)
	tabs := NewTabView(ctx)
	page := NewTextView(ctx, "page")
	if index := tabs.AddTabSpec(TabSpec{
		ID: "query-1", Title: "Query", Closable: true, Dirty: true, Tooltip: "Query tooltip",
	}, page); index != 0 {
		t.Fatalf("AddTabSpec index = %d", index)
	}
	root.SetContent(tabs)
	root.Process()
	if tabs.TabID(0) != "query-1" {
		t.Fatalf("tab ID = %q", tabs.TabID(0))
	}
	if title, gotPage, ok := tabs.TabAt(0); !ok || title != "Query" || gotPage != page.View {
		t.Fatalf("tab = %q %v %v", title, gotPage, ok)
	}
	tabs.SetTabTitle(0, "Renamed")
	tabs.SetTabDirty(0, false)
	if got := tabs.tabs[0].label.GetText(); got != "Renamed" {
		t.Fatalf("dirty title = %q", got)
	}
	if tabs.tabs[0].content != page.View {
		t.Fatal("updating tab metadata replaced its page")
	}
}

func TestTreeTrailingAction(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 240, 180)
	tree := NewTreeView(ctx)
	clicked := false
	tree.SetNodes([]TreeNode{{
		ID: "table", Label: "customers", Trailing: "…",
		OnTrailingClick: func(TreeNode) { clicked = true },
	}})
	root.SetContent(tree)
	root.Process()
	tree.HandleMouseDown(tree.View, &Event{
		Button: MouseLeft, OffsetX: 230, OffsetY: 10,
	})
	if !clicked {
		t.Fatal("trailing action was not dispatched")
	}
}

type keyedTableSource struct {
	rows [][]string
}

func (s keyedTableSource) RowCount() int { return len(s.rows) }
func (s keyedTableSource) Cell(row, column int) TableCell {
	if row < 0 || row >= len(s.rows) || column < 0 || column >= len(s.rows[row]) {
		return TableCell{}
	}
	return TableCell{Text: s.rows[row][column]}
}
func (s keyedTableSource) RowID(row int) string {
	if row < 0 || row >= len(s.rows) || len(s.rows[row]) == 0 {
		return ""
	}
	return s.rows[row][0]
}

func TestTableStableRowSelection(t *testing.T) {
	ctx := &testContext{}
	table := NewTableView(ctx)
	table.SetDataSource(keyedTableSource{rows: [][]string{{"a", "A"}, {"b", "B"}, {"c", "C"}}})
	table.selected = map[int]bool{1: true}
	if ids := table.SelectedRowIDs(); len(ids) != 1 || ids[0] != "b" {
		t.Fatalf("selected IDs = %v", ids)
	}
	table.SetSelectedRowIDs([]string{"a", "c"})
	rows := table.SelectedRows()
	if len(rows) != 2 || rows[0] != 0 || rows[1] != 2 {
		t.Fatalf("restored rows = %v", rows)
	}
}

func TestSplitFixedStartSize(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 400, 240)
	split := NewSplitView(ctx, SplitHorizontal)
	split.SetMinimumPaneSize(40)
	split.SetStartSize(160)
	first := NewTextView(ctx, "navigator")
	second := NewTextView(ctx, "workspace")
	split.SetStart(first)
	split.SetEnd(second)
	root.SetContent(split)
	root.Process()
	if first.GetWidth() != 160 {
		t.Fatalf("fixed start width = %v", first.GetWidth())
	}
}

func TestSplitDividerDragThroughPointerDispatch(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	split := NewSplitView(ctx, SplitHorizontal)
	split.SetMinimumPaneSize(40)
	split.SetStartSize(90)
	first := NewTextView(ctx, "navigator")
	second := NewTextView(ctx, "workspace")
	split.SetStart(first)
	split.SetEnd(second)
	root.SetContent(split)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	dividerX := float32(93)
	root.mouseDown(dividerX, 100, MouseLeft)
	if !split.dragging {
		t.Fatalf("divider press did not start drag, target=%T", root.hitTest(dividerX, 100).content)
	}
	if root.pointerTarget == nil {
		t.Fatal("pointer was not captured")
	}
	root.mouseMove(150, 100)
	if split.startSize != 0 {
		t.Fatalf("move did not leave fixed size, ratio=%v", split.ratio)
	}
	root.mouseUp(150, 100, MouseLeft)
	host.Paint(canvas)
	if first.GetWidth() <= 90 {
		t.Fatalf("divider drag did not widen first pane: %v", first.GetWidth())
	}
}

func TestTableColumnResizeThroughPointerDispatch(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 180)
	table := NewTableView(ctx).
		SetDataSource(tableTestSource{count: 3}).
		SetColumns([]TableColumn{
			{ID: "name", Title: "Name", Width: 160, Resizable: true},
			{ID: "value", Title: "Value", Width: 120, Resizable: true},
		})
	root.SetContent(table)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	root.mouseDown(160, 10, MouseLeft)
	root.mouseMove(205, 10)
	root.mouseUp(205, 10, MouseLeft)
	host.Paint(canvas)
	if table.columns[0].Width != 205 {
		t.Fatalf("resized width = %v", table.columns[0].Width)
	}
}

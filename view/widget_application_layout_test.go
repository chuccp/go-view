package view

import (
	"fmt"
	"reflect"
	"testing"
)

func TestSplitViewKeyboardAndLayout(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	split := NewSplitView(ctx, SplitHorizontal).
		SetMinimumPaneSize(40)
	split.SetStart(NewTextView(ctx, "start"))
	split.SetEnd(NewTextView(ctx, "end"))
	root.SetContent(split)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if !near(split.SplitPosition(), 0.5) {
		t.Fatalf("initial ratio = %v", split.SplitPosition())
	}
	split.SetSplitPosition(0.3)
	host.Paint(canvas)
	firstWidth := split.GetChildAt(0).GetWidth()
	if firstWidth < 80 || firstWidth > 90 {
		t.Fatalf("first pane width = %v", firstWidth)
	}
	split.SetFocusable(true)
	split.RequestFocus()
	split.HandleKeyDown(split.View, &Event{Key: KeyRight, ShiftKey: true})
	if split.SplitPosition() <= 0.3 {
		t.Fatalf("keyboard did not move divider: %v", split.SplitPosition())
	}
}

func TestSidebarSelectionAndKeyboard(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 220, 180)
	sidebar := NewSidebar(ctx).SetSections([]SidebarSection{
		{Title: "Main", Items: []SidebarItem{{ID: "inbox", Label: "Inbox"}}},
		{Title: "Other", Items: []SidebarItem{
			{ID: "drafts", Label: "Drafts"},
			{ID: "trash", Label: "Trash", Disabled: true},
		}},
	})
	var selected []string
	sidebar.OnSelected(func(item SidebarItem) { selected = append(selected, item.ID) })
	root.SetContent(sidebar)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	sidebar.HandleMouseDown(sidebar.View, &Event{Button: MouseLeft, OffsetY: 100})
	if sidebar.SelectedID() != "drafts" {
		t.Fatalf("selected = %q", sidebar.SelectedID())
	}
	sidebar.HandleKeyDown(sidebar.View, &Event{Key: KeyUp})
	if sidebar.SelectedID() != "inbox" {
		t.Fatalf("keyboard selected = %q", sidebar.SelectedID())
	}
	if !reflect.DeepEqual(selected, []string{"drafts", "inbox"}) {
		t.Fatalf("selection callbacks = %v", selected)
	}
}

func TestSidebarWheelUsesOuterScrollView(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 220, 120)
	sections := []SidebarSection{{Title: "Objects", Items: make([]SidebarItem, 30)}}
	for i := range sections[0].Items {
		sections[0].Items[i] = SidebarItem{
			ID: fmt.Sprintf("item-%d", i), Label: fmt.Sprintf("Table %d", i),
		}
	}
	sidebar := NewSidebar(ctx).SetSections(sections)
	scroll := NewScrollView(ctx)
	scroll.AddView(sidebar, LayoutParams{Width: MatchParent})
	root.SetContent(scroll)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	host.MouseWheel(100, 60, 0, 1)
	if scroll.ScrollY() <= 0 {
		t.Fatal("sidebar consumed wheel without scrolling its host ScrollView")
	}
}

type tableTestSource struct {
	count int
}

func (s tableTestSource) RowCount() int { return s.count }
func (s tableTestSource) Cell(row, column int) TableCell {
	return TableCell{Text: fmt.Sprintf("%d:%d", row, column)}
}

func TestTableViewVirtualSelectionSortAndResize(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 180)
	table := NewTableView(ctx).
		SetDataSource(tableTestSource{count: 100000}).
		SetColumns([]TableColumn{
			{ID: "name", Title: "Name", Width: 160, Resizable: true, Sortable: true},
			{ID: "value", Title: "Value", Width: 120, Align: End},
		})
	root.SetContent(table)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	if len(table.children) != 0 {
		t.Fatal("table created per-row child views")
	}

	var selected []int
	table.OnSelectionChanged(func(rows []int) { selected = rows })
	table.HandleKeyDown(table.View, &Event{Key: KeyDown})
	if !reflect.DeepEqual(selected, []int{0}) {
		t.Fatalf("selection = %v", selected)
	}

	var sorted TableSortEvent
	table.OnSort(func(event TableSortEvent) bool {
		sorted = event
		return true
	})
	table.HandleMouseDown(table.View, &Event{Button: MouseLeft, OffsetX: 40, OffsetY: 10})
	if sorted.ColumnID != "name" || !sorted.Ascending {
		t.Fatalf("sort event = %+v", sorted)
	}

	table.HandleMouseDown(table.View, &Event{Button: MouseLeft, OffsetX: 160, OffsetY: 10})
	table.HandleMouseMove(table.View, &Event{Button: MouseLeft, Buttons: MouseLeft, OffsetX: 200, OffsetY: 10})
	if table.columns[0].Width != 200 {
		t.Fatalf("resized column width = %v", table.columns[0].Width)
	}
}

func TestTableViewCellEventsAndHorizontalScroll(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 250, 180)
	table := NewTableView(ctx).
		SetDataSource(tableTestSource{count: 3}).
		SetColumns([]TableColumn{
			{ID: "a", Title: "A", Width: 100},
			{ID: "b", Title: "B", Width: 100},
			{ID: "c", Title: "C", Width: 100},
			{ID: "d", Title: "D", Width: 100},
		})
	root.SetContent(table)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	var clicked, dblClicked, cellMenu, headerMenu TableCellEvent
	table.OnCellClick(func(e TableCellEvent) { clicked = e }).
		OnCellDblClick(func(e TableCellEvent) { dblClicked = e }).
		OnCellContextMenu(func(e TableCellEvent) { cellMenu = e }).
		OnHeaderContextMenu(func(e TableCellEvent) { headerMenu = e })

	table.HandleClick(table.View, &Event{OffsetX: 130, OffsetY: 40})
	if clicked.Row != 0 || clicked.Column != 1 || clicked.ColumnID != "b" || clicked.Header {
		t.Fatalf("click = %+v", clicked)
	}
	table.HandleDblClick(table.View, &Event{OffsetX: 30, OffsetY: 80})
	if dblClicked.Row != 1 || dblClicked.Column != 0 {
		t.Fatalf("double click = %+v", dblClicked)
	}
	table.HandleContextMenu(table.View, &Event{OffsetX: 230, OffsetY: 40})
	if cellMenu.Row != 0 || cellMenu.Column != 2 {
		t.Fatalf("cell menu = %+v", cellMenu)
	}
	table.HandleContextMenu(table.View, &Event{OffsetX: 30, OffsetY: 10})
	if !headerMenu.Header || headerMenu.Column != 0 || headerMenu.Row != -1 {
		t.Fatalf("header menu = %+v", headerMenu)
	}

	rect, ok := table.CellRect(0, 1)
	if !ok || !near(rect.Left, 100) || !near(rect.Top, table.headerHeight) {
		t.Fatalf("cell rect = %+v ok=%v", rect, ok)
	}

	var scrollX, scrollY float32
	table.OnScroll(func(x, y float32) { scrollX, scrollY = x, y })
	table.HandleWheel(table.View, &Event{DeltaX: 1})
	if !near(scrollX, 64) || !near(scrollY, 0) {
		t.Fatalf("scroll = %v/%v", scrollX, scrollY)
	}
	rect, _ = table.CellRect(0, 1)
	if !near(rect.Left, 36) {
		t.Fatalf("scrolled cell rect = %+v", rect)
	}
	table.HandleWheel(table.View, &Event{ShiftKey: true, DeltaY: -1})
	if !near(scrollX, 0) {
		t.Fatalf("shift wheel scrollX = %v", scrollX)
	}
	if table.ColumnAt(20) != 0 {
		t.Fatalf("column at 20 = %d", table.ColumnAt(20))
	}
}

func TestTableViewScrollbarUsesSharedHitAndDragPath(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 250, 180)
	table := NewTableView(ctx).
		SetDataSource(tableTestSource{count: 1000}).
		SetColumns([]TableColumn{
			{ID: "name", Title: "Name", Width: 180},
			{ID: "value", Title: "Value", Width: 180},
		})
	root.SetContent(table)
	host := &ViewHost{root: root}
	host.Paint(canvas)
	host.MouseDown(244, 55, MouseLeft)
	host.MouseMove(244, 145)
	host.MouseUp(244, 145, MouseLeft)
	if table.ScrollY() <= 0 {
		t.Fatalf("shared table scrollbar did not drag: %f", table.ScrollY())
	}
}

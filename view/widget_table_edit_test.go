package view

import "testing"

func TestTableViewFixedColumnsAndScrollAPI(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 250, 180)
	table := NewTableView(ctx).
		SetDataSource(tableTestSource{count: 100}).
		SetColumns([]TableColumn{
			{ID: "#", Title: "#", Width: 40, Fixed: true, Resizable: true},
			{ID: "a", Title: "A", Width: 100, Resizable: true},
			{ID: "b", Title: "B", Width: 100, Resizable: true},
			{ID: "c", Title: "C", Width: 100, Resizable: true},
		})
	root.SetContent(table)
	host := &ViewHost{root: root}
	host.Paint(canvas)

	rect, ok := table.CellRect(0, 0)
	if !ok || !near(rect.Left, 0) {
		t.Fatalf("fixed cell rect = %+v ok=%v", rect, ok)
	}
	windowRect, ok := table.CellRectInWindow(0, 0)
	if !ok || !near(windowRect.Left, 0) || !near(windowRect.Top, table.headerHeight) {
		t.Fatalf("window cell rect = %+v ok=%v", windowRect, ok)
	}

	table.SetScrollX(50)
	if table.ScrollX() != 50 {
		t.Fatalf("scrollX = %v", table.ScrollX())
	}
	rect, _ = table.CellRect(0, 0)
	if !near(rect.Left, 0) {
		t.Fatalf("fixed column moved: %+v", rect)
	}
	rect, _ = table.CellRect(0, 1)
	if !near(rect.Left, 40-50) {
		t.Fatalf("scrollable cell rect = %+v", rect)
	}
	if table.ColumnAt(10) != 0 {
		t.Fatalf("column at fixed area = %d", table.ColumnAt(10))
	}
	if table.ColumnAt(60) != 1 {
		t.Fatalf("column at scrollable area = %d", table.ColumnAt(60))
	}

	table.SetScrollY(35)
	if table.ScrollY() != 35 {
		t.Fatalf("scrollY = %v", table.ScrollY())
	}
	rect, _ = table.CellRect(1, 0)
	if !near(rect.Top, table.headerHeight+32-35) {
		t.Fatalf("scrolled cell top = %v", rect.Top)
	}

	table.SetSort(2, false)
	if table.sortColumn != 2 || table.sortAscending {
		t.Fatalf("sort = %d/%v", table.sortColumn, table.sortAscending)
	}
	table.SetSort(-1, true)
	if table.sortColumn != -1 {
		t.Fatalf("cleared sort = %d", table.sortColumn)
	}

	// The fixed column can still be resized from its trailing edge.
	table.HandleMouseDown(table.View, &Event{Button: MouseLeft, OffsetX: 40, OffsetY: 10})
	table.HandleMouseMove(table.View, &Event{Button: MouseLeft, Buttons: MouseLeft, OffsetX: 70, OffsetY: 10})
	if !near(table.columns[0].Width, 70) {
		t.Fatalf("fixed column width = %v", table.columns[0].Width)
	}
	if table.ColumnAt(80) != 1 {
		t.Fatalf("column after resized fixed area = %d", table.ColumnAt(80))
	}
	host.Paint(canvas)
}

func TestTableViewCellEditing(t *testing.T) {
	ctx, host := newOverlayTestContext(400, 300)
	table := NewTableView(ctx).
		SetDataSource(tableTestSource{count: 20}).
		SetColumns([]TableColumn{
			{ID: "a", Title: "A", Width: 120},
			{ID: "b", Title: "B", Width: 120},
		})
	host.SetContentView(table)
	host.Paint(&fakeCanvas{})
	table.RequestFocus()

	var edits []TableCellEditEvent
	table.OnCellCommit(func(event TableCellEditEvent) {
		edits = append(edits, event)
	})

	if !table.BeginCellEdit(0, 0) || !table.IsEditing() {
		t.Fatal("cell editor did not open")
	}
	if row, column, ok := table.EditingCell(); !ok || row != 0 || column != 0 {
		t.Fatalf("editing cell = %d/%d/%v", row, column, ok)
	}
	editor := table.CellEditor()
	if editor == nil || !editor.HasFocus() {
		t.Fatal("editor is missing or not focused")
	}
	editor.SetText("new value")
	host.KeyDown(KeyEnter, 0, false, false, false)
	if len(edits) != 1 {
		t.Fatalf("edits = %+v", edits)
	}
	if event := edits[0]; event.Row != 0 || event.Column != 0 || event.ColumnID != "a" ||
		event.OldText != "0:0" || event.NewText != "new value" {
		t.Fatalf("commit event = %+v", event)
	}
	if table.IsEditing() || host.HasOverlay() {
		t.Fatalf("editor stayed open: editing=%v overlay=%v", table.IsEditing(), host.HasOverlay())
	}
	if !table.HasFocus() {
		t.Fatal("table did not regain focus after commit")
	}

	// Escape cancels and must not commit.
	if !table.BeginCellEdit(0, 1) {
		t.Fatal("second editor did not open")
	}
	table.CellEditor().SetText("discard")
	host.KeyDown(KeyEscape, 0, false, false, false)
	if len(edits) != 1 || table.IsEditing() || host.HasOverlay() {
		t.Fatalf("cancel changed state: edits=%+v editing=%v overlay=%v", edits, table.IsEditing(), host.HasOverlay())
	}

	// Clicking outside the editor commits it.
	if !table.BeginCellEdit(1, 0) {
		t.Fatal("third editor did not open")
	}
	table.CellEditor().SetText("outside")
	host.DismissOverlay()
	if len(edits) != 2 || edits[1].Row != 1 || edits[1].NewText != "outside" {
		t.Fatalf("outside commit = %+v", edits)
	}
	if table.IsEditing() || host.HasOverlay() {
		t.Fatal("outside click did not close the editor")
	}

	// Starting another cell's editor commits the first one.
	if !table.BeginCellEdit(2, 0) {
		t.Fatal("fourth editor did not open")
	}
	table.CellEditor().SetText("first")
	if !table.BeginCellEdit(2, 1) {
		t.Fatal("fifth editor did not open")
	}
	if len(edits) != 3 || edits[2].Row != 2 || edits[2].Column != 0 || edits[2].NewText != "first" {
		t.Fatalf("editor switch commit = %+v", edits)
	}
	if row, column, ok := table.EditingCell(); !ok || row != 2 || column != 1 {
		t.Fatalf("second editing cell = %d/%d/%v", row, column, ok)
	}
	table.CancelCellEdit()
}

package view

import "testing"

type tableButtonTestSource struct {
	disabled bool
}

func (s tableButtonTestSource) RowCount() int { return 2 }

func (s tableButtonTestSource) RowID(row int) string {
	return string(rune('a' + row))
}

func (s tableButtonTestSource) Cell(row, column int) TableCell {
	if column != 1 {
		return TableCell{Text: "row"}
	}
	return TableCell{Text: "检测", Button: true, Disabled: s.disabled}
}

func TestTableViewButtonCellClickAndDisabled(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 220, 120)
	table := NewTableView(ctx).
		SetDataSource(tableButtonTestSource{}).
		SetColumns([]TableColumn{
			{ID: "title", Title: "标题", Width: 120},
			{ID: "action", Title: "操作", Width: 80, Align: Center},
		})
	root.SetContent(table)

	clicks := 0
	table.OnCellClick(func(event TableCellEvent) {
		if event.ColumnID == "action" {
			clicks++
		}
	})
	table.HandleMouseDown(table.View, &Event{Button: MouseLeft, OffsetX: 150, OffsetY: table.headerHeight + 10})
	table.HandleMouseUp(table.View, &Event{Button: MouseLeft, OffsetX: 150, OffsetY: table.headerHeight + 10})
	if clicks != 1 {
		t.Fatalf("button clicks = %d, want 1", clicks)
	}

	table.SetDataSource(tableButtonTestSource{disabled: true})
	table.HandleMouseDown(table.View, &Event{Button: MouseLeft, OffsetX: 150, OffsetY: table.headerHeight + 10})
	table.HandleMouseUp(table.View, &Event{Button: MouseLeft, OffsetX: 150, OffsetY: table.headerHeight + 10})
	if clicks != 1 {
		t.Fatalf("disabled button click count = %d", clicks)
	}
}

func TestTableViewButtonHoverPressAndCursor(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 220, 120)
	table := NewTableView(ctx).
		SetDataSource(tableButtonTestSource{}).
		SetColumns([]TableColumn{
			{ID: "title", Title: "标题", Width: 120},
			{ID: "action", Title: "操作", Width: 80, Align: Center},
		})
	root.SetContent(table)

	table.HandleMouseMove(table.View, &Event{OffsetX: 150, OffsetY: table.headerHeight + 10})
	if table.hoverRow != 0 || table.hoverColumn != 1 {
		t.Fatalf("hover cell = %d/%d", table.hoverRow, table.hoverColumn)
	}
	if cursor := table.CursorAt(table.View, 150, table.headerHeight+10); cursor != CursorPointer {
		t.Fatalf("button cursor = %v", cursor)
	}

	table.HandleMouseDown(table.View, &Event{Button: MouseLeft, OffsetX: 150, OffsetY: table.headerHeight + 10})
	if table.pressedRow != 0 || table.pressedColumn != 1 {
		t.Fatalf("pressed cell = %d/%d", table.pressedRow, table.pressedColumn)
	}
	table.HandleMouseUp(table.View, &Event{Button: MouseLeft, OffsetX: 150, OffsetY: table.headerHeight + 10})
	if table.pressedRow != -1 || table.pressedColumn != -1 {
		t.Fatalf("pressed cell not cleared: %d/%d", table.pressedRow, table.pressedColumn)
	}

	table.HandleMouseLeave(table.View, &Event{})
	if table.hoverRow != -1 || table.hoverColumn != -1 {
		t.Fatalf("hover cell not cleared: %d/%d", table.hoverRow, table.hoverColumn)
	}
}

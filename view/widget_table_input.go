package view

func (t *TableView) HandleWheel(v *View, ev *Event) {
	if t == nil || ev == nil {
		return
	}
	if ev.DeltaX != 0 || (ev.ShiftKey && ev.DeltaY != 0) {
		delta := ev.DeltaX
		if delta == 0 {
			delta = ev.DeltaY
		}
		viewport := float32(0)
		if v != nil {
			viewport = v.GetWidth()
		}
		t.scrollX = clampFloat(t.scrollX+delta*64, 0, t.maxScrollX(viewport))
		t.notifyScroll()
		t.Invalidate()
		ev.PreventDefault()
		ev.StopPropagation()
		return
	}
	if ev.DeltaY == 0 {
		return
	}
	t.scrollY = clampFloat(t.scrollY+ev.DeltaY*t.rowHeight*2, 0, t.maxScroll())
	t.notifyScroll()
	t.Invalidate()
	ev.PreventDefault()
	ev.StopPropagation()
}

// OnMouseDown handles column resize, sorting and row selection.
func (t *TableView) HandleMouseDown(v *View, ev *Event) {
	if t == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	if t.handleScrollbarPointer(v, ev, true) {
		return
	}
	v.RequestFocus()
	if ev.OffsetY < t.headerHeight {
		contentX := ev.OffsetX
		if index := t.resizeBoundaryAt(contentX); index >= 0 {
			t.resizeColumn = index
			t.resizeStart = ev.OffsetX
			t.resizeStartWidth = t.columns[index].Width
			ev.PreventDefault()
			return
		}
		if index := t.columnAt(contentX); index >= 0 && t.columns[index].Sortable {
			event := TableSortEvent{Column: index, ColumnID: t.columns[index].ID}
			if t.sortColumn == index {
				t.sortAscending = !t.sortAscending
			} else {
				t.sortColumn, t.sortAscending = index, true
			}
			event.Ascending = t.sortAscending
			if t.onSort != nil {
				t.onSort(event)
			}
			t.Invalidate()
		}
		return
	}
	row := int((ev.OffsetY - t.headerHeight + t.scrollY) / t.rowHeight)
	if row < 0 || row >= t.rowCount() {
		return
	}
	if column := t.columnAt(ev.OffsetX); column >= 0 {
		t.pressedRow, t.pressedColumn = row, column
		if cell := t.cellAt(row, column); cell.Button && !cell.Disabled {
			t.Invalidate()
		}
	}
	if ev.CtrlKey {
		if t.selected[row] {
			delete(t.selected, row)
		} else {
			t.selected[row] = true
		}
	} else if ev.ShiftKey && t.lastSelected >= 0 {
		t.selected = selectRowRange(t.lastSelected, row)
	} else {
		t.selected = map[int]bool{row: true}
	}
	t.lastSelected = row
	t.notifySelection()
	t.Invalidate()
	ev.PreventDefault()
}

// CursorAt shows a horizontal resize cursor over header column boundaries.
func (t *TableView) CursorAt(v *View, x, y float32) CursorShape {
	if t == nil || v == nil {
		return CursorDefault
	}
	if t.resizeColumn >= 0 {
		return CursorResizeEW
	}
	if y < t.headerHeight && t.resizeBoundaryAt(x) >= 0 {
		return CursorResizeEW
	}
	if cell, ok := t.cellEventAt(x, y, nil); ok && !cell.Header {
		if data := t.cellAt(cell.Row, cell.Column); data.Button && !data.Disabled {
			return CursorPointer
		}
	}
	return CursorDefault
}

// OnMouseMove updates a column width.
func (t *TableView) HandleMouseMove(v *View, ev *Event) {
	if t == nil || ev == nil {
		return
	}
	if t.scrollbarDragging {
		t.handleScrollbarPointer(v, ev, false)
		return
	}
	if t.resizeColumn < 0 {
		t.updateHoverCell(v, ev.OffsetX, ev.OffsetY)
		if ev.Buttons&MouseLeft == 0 {
			return
		}
	}
	if t.resizeColumn < 0 || ev.Buttons&MouseLeft == 0 {
		return
	}
	column := &t.columns[t.resizeColumn]
	width := t.resizeStartWidth + ev.OffsetX - t.resizeStart
	if column.MinWidth > 0 {
		width = max(width, column.MinWidth)
	}
	if column.MaxWidth > 0 {
		width = min(width, column.MaxWidth)
	}
	if width != column.Width {
		column.Width = width
		v.RequestLayout()
		v.Invalidate()
	}
	ev.PreventDefault()
}

// OnMouseUp stops column resizing.
func (t *TableView) HandleMouseUp(v *View, ev *Event) {
	if t == nil {
		return
	}
	if t.scrollbarDragging {
		t.handleScrollbarPointer(v, ev, false)
	}
	t.resizeColumn = -1
	t.dispatchPressedCellClick(ev)
	if t.pressedRow >= 0 || t.pressedColumn >= 0 {
		t.pressedRow, t.pressedColumn = -1, -1
		t.Invalidate()
	}
}

func (t *TableView) dispatchPressedCellClick(ev *Event) {
	if t == nil || ev == nil || ev.Button != MouseLeft || t.onCellClick == nil {
		return
	}
	if t.pressedRow < 0 || t.pressedColumn < 0 {
		return
	}
	event, ok := t.cellEventAt(ev.OffsetX, ev.OffsetY, ev)
	if !ok || event.Header || event.Row != t.pressedRow || event.Column != t.pressedColumn {
		return
	}
	if cell := t.cellAt(event.Row, event.Column); cell.Button && cell.Disabled {
		return
	}
	t.onCellClick(event)
}

// HandleMouseLeave clears transient button hover and pressed states.
func (t *TableView) HandleMouseLeave(v *View, _ *Event) {
	if t == nil {
		return
	}
	if t.hoverRow < 0 && t.hoverColumn < 0 && t.pressedRow < 0 && t.pressedColumn < 0 {
		return
	}
	t.hoverRow, t.hoverColumn = -1, -1
	t.pressedRow, t.pressedColumn = -1, -1
	if v != nil {
		v.Invalidate()
	}
}

func (t *TableView) updateHoverCell(v *View, x, y float32) {
	row, column := -1, -1
	if cell, ok := t.cellEventAt(x, y, nil); ok && !cell.Header {
		if data := t.cellAt(cell.Row, cell.Column); data.Button && !data.Disabled {
			row, column = cell.Row, cell.Column
		}
	}
	if t.hoverRow == row && t.hoverColumn == column {
		return
	}
	t.hoverRow, t.hoverColumn = row, column
	if v != nil {
		v.Invalidate()
	}
}

func (t *TableView) cellAt(row, column int) TableCell {
	if t == nil || t.dataSource == nil || row < 0 || column < 0 {
		return TableCell{}
	}
	return t.dataSource.Cell(row, column)
}

func (t *TableView) handleScrollbarPointer(v *View, ev *Event, down bool) bool {
	if t == nil || v == nil || ev == nil {
		return false
	}
	size := v.contentSize()
	bounds := Rect{Right: size.Width, Bottom: size.Height}
	vertical, horizontal, showVertical, showHorizontal := t.scrollbarGeometry(bounds)
	if down {
		t.scrollbarDragging = false
		if showVertical && t.verticalScrollbar != nil {
			track := t.verticalScrollbar.trackRect(vertical, AxisVertical)
			if ev.OffsetX >= track.Left-2 && ev.OffsetX <= track.Right+2 &&
				ev.OffsetY >= track.Top && ev.OffsetY <= track.Bottom {
				t.scrollbarDragAxis = AxisVertical
				t.scrollbarDragging = true
			}
		}
		if !t.scrollbarDragging && showHorizontal && t.horizontalScrollbar != nil {
			track := t.horizontalScrollbar.trackRect(horizontal, AxisHorizontal)
			if ev.OffsetX >= track.Left && ev.OffsetX <= track.Right &&
				ev.OffsetY >= track.Top-2 && ev.OffsetY <= track.Bottom+2 {
				t.scrollbarDragAxis = AxisHorizontal
				t.scrollbarDragging = true
			}
		}
		if !t.scrollbarDragging {
			return false
		}
	}
	if !t.scrollbarDragging {
		return false
	}

	bar := t.verticalScrollbar
	barBounds := vertical
	offset := t.scrollY
	viewport, content := vertical.Height(), t.bodyHeight()
	if t.scrollbarDragAxis == AxisHorizontal {
		bar = t.horizontalScrollbar
		barBounds = horizontal
		offset = t.scrollX
		viewport = max(bounds.Width()-t.fixedWidth(), 0)
		content = t.scrollableWidth()
	}
	next, handled := bar.HandlePointer(ev, barBounds, offset, viewport, content)
	if handled {
		if t.scrollbarDragAxis == AxisVertical {
			t.scrollY = clampFloat(next, 0, t.maxScroll())
		} else {
			t.scrollX = clampFloat(next, 0, t.maxScrollX(bounds.Width()))
		}
		t.notifyScroll()
		t.Invalidate()
		ev.PreventDefault()
		ev.StopPropagation()
	}
	if ev.Type == EventMouseUp {
		bar.CancelDrag()
		t.scrollbarDragging = false
	}
	return handled
}

// HandleClick reports a body-cell click.
func (t *TableView) HandleClick(_ *View, ev *Event) {
	if t == nil || ev == nil || t.onCellClick == nil {
		return
	}
	if cell, ok := t.cellEventAt(ev.OffsetX, ev.OffsetY, ev); ok && !cell.Header {
		if data := t.cellAt(cell.Row, cell.Column); data.Button && data.Disabled {
			return
		}
		t.onCellClick(cell)
	}
}

// HandleDblClick reports a body-cell double click.
func (t *TableView) HandleDblClick(_ *View, ev *Event) {
	if t == nil || ev == nil || t.onCellDblClick == nil {
		return
	}
	if cell, ok := t.cellEventAt(ev.OffsetX, ev.OffsetY, ev); ok && !cell.Header {
		t.onCellDblClick(cell)
	}
}

// HandleContextMenu reports a header or body-cell right click.
func (t *TableView) HandleContextMenu(_ *View, ev *Event) {
	if t == nil || ev == nil {
		return
	}
	cell, ok := t.cellEventAt(ev.OffsetX, ev.OffsetY, ev)
	if !ok {
		return
	}
	if cell.Header {
		if t.onHeaderContext != nil {
			t.onHeaderContext(cell)
		}
		return
	}
	if t.onCellContext != nil {
		t.onCellContext(cell)
	}
}

func (t *TableView) cellEventAt(x, y float32, ev *Event) (TableCellEvent, bool) {
	column := t.columnAt(x)
	if column < 0 {
		return TableCellEvent{}, false
	}
	event := TableCellEvent{Column: column, ColumnID: t.columns[column].ID, Event: ev}
	if y < t.headerHeight {
		event.Row = -1
		event.Header = true
		return event, true
	}
	row := int((y - t.headerHeight + t.scrollY) / t.rowHeight)
	if row < 0 || row >= t.rowCount() {
		return TableCellEvent{}, false
	}
	event.Row = row
	return event, true
}

// OnKeyDown moves or extends row selection.
func (t *TableView) HandleKeyDown(v *View, ev *Event) {
	if t == nil || ev == nil || t.rowCount() == 0 {
		return
	}
	row := t.lastSelected
	hadSelection := row >= 0
	if !hadSelection {
		row = 0
	}
	switch ev.Key {
	case KeyUp:
		if hadSelection {
			row--
		}
	case KeyDown:
		if hadSelection {
			row++
		}
	case KeyHome:
		row = 0
	case KeyEnd:
		row = t.rowCount() - 1
	case KeyPageUp:
		row -= max(int((v.GetHeight()-t.headerHeight)/t.rowHeight), 1)
	case KeyPageDown:
		row += max(int((v.GetHeight()-t.headerHeight)/t.rowHeight), 1)
	default:
		return
	}
	row = clampInt(row, 0, t.rowCount()-1)
	if ev.ShiftKey && t.lastSelected >= 0 {
		t.selected = selectRowRange(t.lastSelected, row)
	} else {
		t.selected = map[int]bool{row: true}
		t.lastSelected = row
	}
	t.revealRow(row, v.GetHeight())
	t.notifySelection()
	t.Invalidate()
	ev.PreventDefault()
}

func (t *TableView) columnAt(x float32) int {
	if t == nil || x < 0 {
		return -1
	}
	fixed := t.fixedColumnCount()
	var left float32
	for i := 0; i < fixed; i++ {
		if x < left+t.columns[i].Width {
			return i
		}
		left += t.columns[i].Width
	}
	scrollX := x - left + t.scrollX
	var scrollLeft float32
	for i := fixed; i < len(t.columns); i++ {
		if scrollX >= scrollLeft && scrollX < scrollLeft+t.columns[i].Width {
			return i
		}
		scrollLeft += t.columns[i].Width
	}
	return -1
}

func (t *TableView) resizeBoundaryAt(x float32) int {
	if t == nil || x < 0 {
		return -1
	}
	fixed := t.fixedColumnCount()
	var left float32
	for i := 0; i < fixed; i++ {
		left += t.columns[i].Width
		if t.columns[i].Resizable && absf(x-left) <= 4 {
			return i
		}
	}
	if x < left {
		return -1
	}
	scrollLeft := left - t.scrollX
	for i := fixed; i < len(t.columns); i++ {
		scrollLeft += t.columns[i].Width
		if scrollLeft < left {
			continue
		}
		if t.columns[i].Resizable && absf(x-scrollLeft) <= 4 {
			return i
		}
	}
	return -1
}

func (t *TableView) notifySelection() {
	if t.onSelection != nil {
		t.onSelection(t.SelectedRows())
	}
}

func (t *TableView) revealRow(row int, viewport float32) {
	previous := t.scrollY
	top := float32(row) * t.rowHeight
	bottom := top + t.rowHeight
	bodyTop := t.scrollY
	bodyBottom := bodyTop + max(viewport-t.headerHeight, 0)
	if top < bodyTop {
		t.scrollY = top
	} else if bottom > bodyBottom {
		t.scrollY = bottom - max(viewport-t.headerHeight, 0)
	}
	t.scrollY = clampFloat(t.scrollY, 0, t.maxScroll())
	if t.scrollY != previous {
		t.notifyScroll()
	}
}

func selectRowRange(a, b int) map[int]bool {
	if a > b {
		a, b = b, a
	}
	result := make(map[int]bool, b-a+1)
	for row := a; row <= b; row++ {
		result[row] = true
	}
	return result
}

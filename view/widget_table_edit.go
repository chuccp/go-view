package view

func (t *TableView) BeginCellEdit(row, column int) bool {
	if t == nil || t.dataSource == nil || t.ctx == nil {
		return false
	}
	if row < 0 || row >= t.rowCount() || column < 0 || column >= len(t.columns) {
		return false
	}
	if overlayHostOf(t.ctx) == nil {
		return false
	}
	if t.editor != nil {
		if row == t.editingRow && column == t.editingColumn {
			t.editor.RequestFocus()
			return true
		}
		t.CommitCellEdit()
	}
	// The commit callback may have replaced the data source or columns.
	if t.dataSource == nil || row < 0 || row >= t.rowCount() || column < 0 || column >= len(t.columns) {
		return false
	}
	cellRect, ok := t.CellRectInWindow(row, column)
	if !ok {
		return false
	}
	cell := t.dataSource.Cell(row, column)
	if provider, customOK := t.dataSource.(TableCellEditorProvider); customOK {
		if custom := provider.CreateCellEditor(row, column, cell.Text); custom != nil {
			view := custom.BaseView()
			if view == nil {
				custom.Close(false)
			} else {
				view.AddEventFilter(EventKeyDown, func(ev *Event) bool {
					if ev == nil {
						return false
					}
					switch ev.Key {
					case KeyEnter, KeyTab:
						t.CommitCellEdit()
						return true
					case KeyEscape:
						t.CancelCellEdit()
						return true
					}
					return false
				})
				popover := NewPopover(t.ctx, custom,
					WithAnchorRect(cellRect),
					WithWidth(cellRect.Width()),
					WithOffset(0, -cellRect.Height()),
					WithDismiss(func() { t.finishCellEdit(true) }),
				)
				t.editorCustom = custom
				t.editorPopover = popover
				t.editingRow = row
				t.editingColumn = column
				t.editingOldText = cell.Text
				if !popover.Show() {
					t.editorCustom = nil
					t.editorPopover = nil
					t.editingRow, t.editingColumn = -1, -1
					t.editingOldText = ""
					custom.Close(false)
					return false
				}
				view.RequestFocus()
				return true
			}
		}
	}
	editor := NewEditText(t.ctx, cell.Text)
	editor.SetTextSize(t.View.resolvedFontSize())
	editor.SetPadding(6, 0, 6, 0)
	editor.SetRadius(0)
	editor.SetMinimumHeight(cellRect.Height())
	editor.AddEventFilter(EventKeyDown, func(ev *Event) bool {
		if ev == nil || editor.IsComposing() {
			// The IME owns Enter/Escape/Tab while composing; cancelling the
			// editor here would discard the composition instead.
			return false
		}
		switch ev.Key {
		case KeyEnter, KeyTab:
			t.CommitCellEdit()
			return true
		case KeyEscape:
			t.CancelCellEdit()
			return true
		}
		return false
	})
	popover := NewPopover(t.ctx, editor,
		WithAnchorRect(cellRect),
		WithWidth(cellRect.Width()),
		WithOffset(0, -cellRect.Height()),
		WithDismiss(func() { t.finishCellEdit(true) }),
	)
	t.editor = editor
	t.editorCustom = nil
	t.editorPopover = popover
	t.editingRow = row
	t.editingColumn = column
	t.editingOldText = cell.Text
	if !popover.Show() {
		t.editor = nil
		t.editorPopover = nil
		t.editingRow, t.editingColumn = -1, -1
		t.editingOldText = ""
		return false
	}
	return true
}

// CommitCellEdit commits the open editor, if any, and reports whether one was
// open.
func (t *TableView) CommitCellEdit() bool {
	if t == nil || t.editor == nil {
		return false
	}
	t.finishCellEdit(true)
	return true
}

// CancelCellEdit closes the open editor without firing OnCellCommit.
func (t *TableView) CancelCellEdit() bool {
	if t == nil || t.editor == nil {
		return false
	}
	t.finishCellEdit(false)
	return true
}

// IsEditing reports whether a cell editor is open.
func (t *TableView) IsEditing() bool {
	return t != nil && (t.editor != nil || t.editorCustom != nil)
}

// EditingCell returns the cell whose editor is open.
func (t *TableView) EditingCell() (row, column int, ok bool) {
	if t == nil || (t.editor == nil && t.editorCustom == nil) {
		return 0, 0, false
	}
	return t.editingRow, t.editingColumn, true
}

// CellEditor returns the open editor, or nil. It is exposed so an application
// can seed or inspect the draft value.
func (t *TableView) CellEditor() *EditText {
	if t == nil {
		return nil
	}
	return t.editor
}

func (t *TableView) finishCellEdit(commit bool) {
	if t == nil || (t.editor == nil && t.editorCustom == nil) {
		return
	}
	editor := t.editor
	custom := t.editorCustom
	popover := t.editorPopover
	row, column, oldText := t.editingRow, t.editingColumn, t.editingOldText
	newText := ""
	if custom != nil {
		newText = custom.Value()
	} else if editor != nil {
		newText = editor.GetText()
	}
	t.editor = nil
	t.editorCustom = nil
	t.editorPopover = nil
	t.editingRow, t.editingColumn = -1, -1
	t.editingOldText = ""
	if popover != nil {
		popover.Dismiss()
	}
	if custom != nil {
		custom.Close(commit)
	}
	if !commit || t.onCellCommit == nil {
		return
	}
	columnID := ""
	if column >= 0 && column < len(t.columns) {
		columnID = t.columns[column].ID
	}
	t.onCellCommit(TableCellEditEvent{
		Row:      row,
		Column:   column,
		ColumnID: columnID,
		OldText:  oldText,
		NewText:  newText,
	})
}

// CellRectInWindow returns a body cell's rectangle in window DIP coordinates.
// It can anchor a popover or cell editor.

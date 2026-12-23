package view

// TableColumn describes one table column.
type TableColumn struct {
	ID        string
	Title     string
	Width     float32
	MinWidth  float32
	MaxWidth  float32
	Resizable bool
	Sortable  bool
	// Fixed keeps the column pinned at the left edge while the rest of the
	// table scrolls horizontally. Only leading columns can be fixed; a Fixed
	// column after a non-fixed one is treated as scrollable.
	Fixed bool
	Align Align
}

// TableCell is the content of one table cell.
type TableCell struct {
	Text       string
	Value      any
	Image      *Image
	Color      Color
	Background Color
	Italic     bool
	// Button draws the cell as a compact clickable button.
	Button bool
	// Disabled suppresses button clicks and uses the disabled button style.
	Disabled bool
}

// TableDataSource supplies table rows. TableView only reads visible rows.
type TableDataSource interface {
	RowCount() int
	Cell(row, column int) TableCell
}

// TableRowIdentity optionally gives rows stable identities across sorting and
// data refresh. Applications can preserve selection with SetSelectedRowIDs.
type TableRowIdentity interface {
	RowID(row int) string
}

// TableCellEditor is a custom in-place editor. Value is called when the user
// commits; Close is called for both commit and cancel.
type TableCellEditor interface {
	ViewRef
	Value() string
	Close(commit bool)
}

// TableCellEditorProvider opts a data source into custom editors for cells
// whose type needs more than the built-in one-line EditText.
type TableCellEditorProvider interface {
	CreateCellEditor(row, column int, oldText string) TableCellEditor
}

// TableSortEvent describes a column sort request.
type TableSortEvent struct {
	Column    int
	ColumnID  string
	Ascending bool
}

// TableCellEvent identifies the cell or header that received input. Event is
// the original input event; its ClientX/ClientY are window DIP coordinates.
// Header is true for header cells, where Row is -1.
type TableCellEvent struct {
	Row      int
	Column   int
	ColumnID string
	Header   bool
	Event    *Event
}

// TableCellEditEvent reports a committed in-place cell edit. OldText is the
// value read from the data source when editing began; NewText is the text in
// the editor when it closed.
type TableCellEditEvent struct {
	Row      int
	Column   int
	ColumnID string
	OldText  string
	NewText  string
}

// TableView displays a fixed-height, vertically virtualized table.
type TableView struct {
	*View
	dataSource       TableDataSource
	columns          []TableColumn
	rowHeight        float32
	headerHeight     float32
	scrollX          float32
	scrollY          float32
	selected         map[int]bool
	lastSelected     int
	resizeColumn     int
	resizeStart      float32
	resizeStartWidth float32
	sortColumn       int
	sortAscending    bool
	onSelection      func([]int)
	onSort           func(TableSortEvent) bool
	onScroll         func(x, y float32)
	onCellClick      func(TableCellEvent)
	onCellDblClick   func(TableCellEvent)
	onCellContext    func(TableCellEvent)
	onHeaderContext  func(TableCellEvent)
	onCellCommit     func(TableCellEditEvent)

	editor         *EditText
	editorPopover  *Popover
	editingRow     int
	editingColumn  int
	editingOldText string
	editorCustom   TableCellEditor

	hoverRow      int
	hoverColumn   int
	pressedRow    int
	pressedColumn int

	verticalScrollbar   *Scrollbar
	horizontalScrollbar *Scrollbar
	scrollbarDragAxis   Axis
	scrollbarDragging   bool
}

// NewTableView creates an empty table.
func NewTableView(ctx Context) *TableView {
	t := &TableView{
		rowHeight:     32,
		headerHeight:  34,
		selected:      make(map[int]bool),
		lastSelected:  -1,
		resizeColumn:  -1,
		sortColumn:    -1,
		editingRow:    -1,
		editingColumn: -1,
		hoverRow:      -1,
		hoverColumn:   -1,
		pressedRow:    -1,
		pressedColumn: -1,
		verticalScrollbar: NewScrollbar(ScrollbarOptions{
			Visible: true, Interactive: true, Width: 6,
		}),
		horizontalScrollbar: NewScrollbar(ScrollbarOptions{
			Visible: true, Interactive: true, Width: 6,
		}),
	}
	t.View = NewCustomView(ctx, t)
	t.SetFocusable(true)
	t.SetClickable(true)
	t.SetAccessibilityRole(AccessibilityGroup)
	return t
}

// SetScrollbar applies the same options to both table scrollbars.
func (t *TableView) SetScrollbar(options ScrollbarOptions) *TableView {
	if t != nil {
		t.verticalScrollbar = NewScrollbar(options)
		t.horizontalScrollbar = NewScrollbar(options)
		t.Invalidate()
	}
	return t
}

// SetDataSource replaces the table data.
func (t *TableView) SetDataSource(source TableDataSource) *TableView {
	if t == nil {
		return nil
	}
	t.CancelCellEdit()
	t.dataSource = source
	t.selected = make(map[int]bool)
	t.lastSelected = -1
	t.hoverRow, t.hoverColumn = -1, -1
	t.pressedRow, t.pressedColumn = -1, -1
	t.scrollX = 0
	t.scrollY = 0
	t.RequestLayout()
	t.Invalidate()
	return t
}

// SetColumns replaces columns.
func (t *TableView) SetColumns(columns []TableColumn) *TableView {
	if t == nil {
		return nil
	}
	t.CancelCellEdit()
	t.columns = append([]TableColumn(nil), columns...)
	for i := range t.columns {
		if t.columns[i].Width <= 0 {
			t.columns[i].Width = 120
		}
		if t.columns[i].MinWidth <= 0 {
			t.columns[i].MinWidth = 32
		}
	}
	t.RequestLayout()
	t.Invalidate()
	return t
}

// SetRowHeight sets body row height.
func (t *TableView) SetRowHeight(height float32) *TableView {
	if t != nil && height > 0 {
		t.rowHeight = height
		t.RequestLayout()
		t.Invalidate()
	}
	return t
}

// NotifyDataSetChanged refreshes row count and selection bounds.
func (t *TableView) NotifyDataSetChanged() {
	if t == nil {
		return
	}
	t.CancelCellEdit()
	count := t.rowCount()
	for row := range t.selected {
		if row < 0 || row >= count {
			delete(t.selected, row)
		}
	}
	t.scrollY = clampFloat(t.scrollY, 0, t.maxScroll())
	t.RequestLayout()
	t.Invalidate()
}

// OnSelectionChanged installs a row-selection callback.
func (t *TableView) OnSelectionChanged(fn func([]int)) *TableView {
	if t != nil {
		t.onSelection = fn
	}
	return t
}

// OnSort installs a sort request callback. Returning true indicates the
// data source will update and call NotifyDataSetChanged.
func (t *TableView) OnSort(fn func(TableSortEvent) bool) *TableView {
	if t != nil {
		t.onSort = fn
	}
	return t
}

// OnCellClick installs a click callback for body cells.
func (t *TableView) OnCellClick(fn func(TableCellEvent)) *TableView {
	if t != nil {
		t.onCellClick = fn
	}
	return t
}

// OnCellDblClick installs a double-click callback for body cells.
func (t *TableView) OnCellDblClick(fn func(TableCellEvent)) *TableView {
	if t != nil {
		t.onCellDblClick = fn
	}
	return t
}

// OnCellContextMenu installs a right-click callback for body cells.
func (t *TableView) OnCellContextMenu(fn func(TableCellEvent)) *TableView {
	if t != nil {
		t.onCellContext = fn
	}
	return t
}

// OnHeaderContextMenu installs a right-click callback for header cells.
func (t *TableView) OnHeaderContextMenu(fn func(TableCellEvent)) *TableView {
	if t != nil {
		t.onHeaderContext = fn
	}
	return t
}

// OnScroll installs a callback for horizontal or vertical scrolling.
func (t *TableView) OnScroll(fn func(x, y float32)) *TableView {
	if t != nil {
		t.onScroll = fn
	}
	return t
}

// OnCellCommit installs the callback that receives committed in-place edits.
// The data source is not modified by TableView; the callback updates it and
// normally calls NotifyDataSetChanged.
func (t *TableView) OnCellCommit(fn func(TableCellEditEvent)) *TableView {
	if t != nil {
		t.onCellCommit = fn
	}
	return t
}

// SetSort sets the displayed sort column and direction without firing OnSort.
// Pass a negative column to clear the indicator.
func (t *TableView) SetSort(column int, ascending bool) *TableView {
	if t == nil {
		return nil
	}
	if column < 0 || column >= len(t.columns) {
		t.sortColumn = -1
	} else {
		t.sortColumn, t.sortAscending = column, ascending
	}
	t.Invalidate()
	return t
}

// ScrollY returns the vertical scroll offset.
func (t *TableView) ScrollY() float32 {
	if t == nil {
		return 0
	}
	return t.scrollY
}

// SetScrollY changes the vertical scroll offset. An open cell editor is
// cancelled because its anchor would otherwise move with the table.
func (t *TableView) SetScrollY(y float32) *TableView {
	if t == nil {
		return nil
	}
	t.CancelCellEdit()
	t.scrollY = clampFloat(max(y, 0), 0, t.maxScroll())
	t.notifyScroll()
	t.Invalidate()
	return t
}

// BeginCellEdit opens a one-line editor over a cell. The editor commits on
// Enter or Tab, cancels on Escape, and commits when the user clicks outside it.
// OnCellCommit receives the old and new text. The table must be attached to a
// window and its Context must provide overlay-host capability.
func (t *TableView) CellRectInWindow(row, column int) (Rect, bool) {
	rect, ok := t.CellRect(row, column)
	if !ok || t.View == nil || t.View.root == nil {
		return Rect{}, false
	}
	absolute := t.View.absoluteBounds()
	rect.Left += absolute.Left + t.View.padding.Left
	rect.Right += absolute.Left + t.View.padding.Left
	rect.Top += absolute.Top + t.View.padding.Top
	rect.Bottom += absolute.Top + t.View.padding.Top
	return rect, true
}

// ScrollX returns the horizontal scroll offset.
func (t *TableView) ScrollX() float32 {
	if t == nil {
		return 0
	}
	return t.scrollX
}

// SetScrollX changes the horizontal scroll offset.
func (t *TableView) SetScrollX(x float32) *TableView {
	if t == nil {
		return nil
	}
	t.CancelCellEdit()
	viewport := float32(0)
	if t.View != nil {
		viewport = t.View.GetWidth()
	}
	t.scrollX = clampFloat(max(x, 0), 0, t.maxScrollX(viewport))
	t.notifyScroll()
	t.Invalidate()
	return t
}

// RowAt returns the body row at a content-local y coordinate, or -1.
func (t *TableView) RowAt(y float32) int {
	if t == nil || y < t.headerHeight {
		return -1
	}
	row := int((y - t.headerHeight + t.scrollY) / t.rowHeight)
	if row < 0 || row >= t.rowCount() {
		return -1
	}
	return row
}

// ColumnAt returns the column at a visible content-local x coordinate, or -1.
func (t *TableView) ColumnAt(x float32) int {
	if t == nil {
		return -1
	}
	return t.columnAt(x)
}

// CellRect returns a body cell's rectangle in content-local coordinates after
// scrolling. It can anchor an editor or popover over the cell. Fixed columns
// keep their position and do not move with scrollX.
func (t *TableView) CellRect(row, column int) (Rect, bool) {
	if t == nil || row < 0 || row >= t.rowCount() || column < 0 || column >= len(t.columns) {
		return Rect{}, false
	}
	x := t.columnLeft(column)
	y := t.headerHeight + float32(row)*t.rowHeight - t.scrollY
	return Rect{Left: x, Top: y, Right: x + t.columns[column].Width, Bottom: y + t.rowHeight}, true
}

// SelectedRows returns selected row indices in ascending order.
func (t *TableView) SelectedRows() []int {
	if t == nil || len(t.selected) == 0 {
		return nil
	}
	result := make([]int, 0, len(t.selected))
	for row := range t.selected {
		result = append(result, row)
	}
	sortInts(result)
	return result
}

// SelectedRowIDs returns stable identities for selected rows when the data
// source implements TableRowIdentity.
func (t *TableView) SelectedRowIDs() []string {
	if t == nil {
		return nil
	}
	source, ok := t.dataSource.(TableRowIdentity)
	if !ok {
		return nil
	}
	rows := t.SelectedRows()
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if id := source.RowID(row); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// SetSelectedRowIDs restores selection using stable row identities.
func (t *TableView) SetSelectedRowIDs(ids []string) *TableView {
	if t == nil {
		return nil
	}
	source, ok := t.dataSource.(TableRowIdentity)
	if !ok {
		return t
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	t.selected = make(map[int]bool)
	t.lastSelected = -1
	for row := 0; row < t.rowCount(); row++ {
		if wanted[source.RowID(row)] {
			t.selected[row] = true
			t.lastSelected = row
		}
	}
	t.Invalidate()
	return t
}

func (t *TableView) rowCount() int {
	if t == nil || t.dataSource == nil {
		return 0
	}
	return max(t.dataSource.RowCount(), 0)
}

func (t *TableView) totalWidth() float32 {
	var width float32
	for _, column := range t.columns {
		width += column.Width
	}
	return width
}

// fixedColumnCount returns the number of leading fixed columns.
func (t *TableView) fixedColumnCount() int {
	if t == nil {
		return 0
	}
	count := 0
	for _, column := range t.columns {
		if !column.Fixed {
			break
		}
		count++
	}
	return count
}

func (t *TableView) fixedWidth() float32 {
	var width float32
	for i := 0; i < t.fixedColumnCount(); i++ {
		width += t.columns[i].Width
	}
	return width
}

func (t *TableView) scrollableWidth() float32 {
	var width float32
	for i := t.fixedColumnCount(); i < len(t.columns); i++ {
		width += t.columns[i].Width
	}
	return width
}

// columnLeft returns a column's content-local left edge after horizontal
// scrolling. Fixed columns never move.
func (t *TableView) columnLeft(column int) float32 {
	if t == nil || column < 0 || column >= len(t.columns) {
		return 0
	}
	fixed := t.fixedColumnCount()
	if column < fixed {
		var left float32
		for i := 0; i < column; i++ {
			left += t.columns[i].Width
		}
		return left
	}
	left := t.fixedWidth()
	for i := fixed; i < column; i++ {
		left += t.columns[i].Width
	}
	return left - t.scrollX
}

func (t *TableView) bodyHeight() float32 {
	return float32(t.rowCount()) * t.rowHeight
}

func (t *TableView) maxScroll() float32 {
	return max(0, t.bodyHeight()-max(0, t.GetHeight()-t.headerHeight))
}

func (t *TableView) maxScrollX(viewport float32) float32 {
	scrollViewport := max(0, viewport-t.fixedWidth())
	return max(0, t.scrollableWidth()-scrollViewport)
}

func (t *TableView) scrollbarGeometry(bounds Rect) (vertical, horizontal Rect, showVertical, showHorizontal bool) {
	if t == nil {
		return
	}
	verticalViewport := max(bounds.Height()-t.headerHeight, 0)
	horizontalViewport := max(bounds.Width()-t.fixedWidth(), 0)
	showVertical = t.bodyHeight() > verticalViewport
	showHorizontal = t.scrollableWidth() > horizontalViewport
	width := float32(6)
	if t.verticalScrollbar != nil {
		width = t.verticalScrollbar.Options().Width
	}
	reserve := width + 4
	vertical = Rect{
		Left: bounds.Left, Top: bounds.Top + t.headerHeight,
		Right: bounds.Right, Bottom: bounds.Bottom,
	}
	if showHorizontal {
		vertical.Bottom -= reserve
	}
	horizontal = Rect{
		Left: bounds.Left + t.fixedWidth(), Top: bounds.Bottom - reserve,
		Right: bounds.Right, Bottom: bounds.Bottom,
	}
	if showVertical {
		horizontal.Right -= reserve
	}
	return
}

func (t *TableView) clampScroll(viewport float32) {
	t.scrollX = clampFloat(t.scrollX, 0, t.maxScrollX(viewport))
	t.scrollY = clampFloat(t.scrollY, 0, t.maxScroll())
}

func (t *TableView) notifyScroll() {
	if t.onScroll != nil {
		t.onScroll(t.scrollX, t.scrollY)
	}
}

// MeasureContent implements Measurer.

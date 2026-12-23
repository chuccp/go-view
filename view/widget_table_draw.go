package view

func (t *TableView) MeasureContent(v *View, _ Canvas, _, _ MeasureSpec) Size {
	if t == nil {
		return Size{}
	}
	width := t.totalWidth()
	if width <= 0 && v != nil {
		width = v.GetWidth()
	}
	return Size{Width: width, Height: t.headerHeight + t.bodyHeight()}
}

// DrawContent implements Drawer.
func (t *TableView) DrawContent(v *View, c Canvas, bounds Rect) {
	if t == nil || v == nil || c == nil {
		return
	}
	viewport := bounds.Width()
	t.clampScroll(viewport)
	theme := v.Theme()
	fixed := t.fixedColumnCount()
	fixedWidth := t.fixedWidth()
	header := Rect{Right: viewport, Bottom: t.headerHeight}
	c.DrawRect(header, Paint{Color: theme.Surface})
	p := Paint{Color: v.resolvedTextColor(), TextSize: v.resolvedFontSize(), Bold: true}

	// Scrollable header columns are clipped at the edge of the fixed area;
	// fixed columns are painted last so they stay above them.
	if fixed < len(t.columns) && fixedWidth < viewport {
		c.Save()
		c.ClipRect(Rect{Left: fixedWidth, Top: 0, Right: viewport, Bottom: t.headerHeight})
		for columnIndex := fixed; columnIndex < len(t.columns); columnIndex++ {
			x := t.columnLeft(columnIndex)
			if x >= viewport {
				break
			}
			if x+t.columns[columnIndex].Width <= fixedWidth {
				continue
			}
			t.drawHeaderColumn(c, v, columnIndex, x, p)
		}
		c.Restore()
	}
	if fixed > 0 {
		c.Save()
		c.ClipRect(Rect{Left: 0, Top: 0, Right: min(fixedWidth, viewport), Bottom: t.headerHeight})
		for columnIndex := 0; columnIndex < fixed; columnIndex++ {
			t.drawHeaderColumn(c, v, columnIndex, t.columnLeft(columnIndex), p)
		}
		c.Restore()
	}
	c.DrawRect(Rect{Top: t.headerHeight - 1, Right: viewport, Bottom: t.headerHeight}, Paint{Color: theme.Border})

	first := max(0, int(t.scrollY/t.rowHeight))
	last := min(t.rowCount(), first+int((bounds.Height()-t.headerHeight)/t.rowHeight)+2)
	selection := theme.Accent.Alpha(0.16)
	bodyPaint := Paint{Color: v.resolvedTextColor(), TextSize: v.resolvedFontSize()}
	for row := first; row < last; row++ {
		y := t.headerHeight + float32(row)*t.rowHeight - t.scrollY
		if y+t.rowHeight < t.headerHeight || y > bounds.Bottom {
			continue
		}
		rowRect := Rect{Top: y, Right: viewport, Bottom: y + t.rowHeight}
		if t.selected[row] {
			c.DrawRect(rowRect, Paint{Color: selection})
		}
		if fixed < len(t.columns) && fixedWidth < viewport {
			c.Save()
			c.ClipRect(Rect{Left: fixedWidth, Top: t.headerHeight, Right: viewport, Bottom: bounds.Bottom})
			for columnIndex := fixed; columnIndex < len(t.columns); columnIndex++ {
				x := t.columnLeft(columnIndex)
				if x >= viewport {
					break
				}
				if x+t.columns[columnIndex].Width <= fixedWidth {
					continue
				}
				t.drawBodyCell(c, v, row, columnIndex, x, y, bodyPaint)
			}
			c.Restore()
		}
		if fixed > 0 {
			c.Save()
			c.ClipRect(Rect{Left: 0, Top: t.headerHeight, Right: min(fixedWidth, viewport), Bottom: bounds.Bottom})
			for columnIndex := 0; columnIndex < fixed; columnIndex++ {
				t.drawBodyCell(c, v, row, columnIndex, t.columnLeft(columnIndex), y, bodyPaint)
			}
			c.Restore()
		}
		c.DrawRect(Rect{Top: y + t.rowHeight - 1, Right: viewport, Bottom: y + t.rowHeight}, Paint{Color: theme.Border.Alpha(0.35)})
	}
}

func (t *TableView) drawHeaderColumn(c Canvas, v *View, columnIndex int, x float32, p Paint) {
	column := t.columns[columnIndex]
	label := column.Title
	if columnIndex == t.sortColumn && label != "" {
		if t.sortAscending {
			label += " ▲"
		} else {
			label += " ▼"
		}
	}
	label = ellipsizeText(c, label, p, column.Width-16)
	tx := cellTextX(p, label, x, column.Width, column.Align, c)
	c.DrawText(label, tx, t.headerHeight*0.7, p)
	c.DrawRect(Rect{Left: x + column.Width - 1, Top: 0, Right: x + column.Width, Bottom: t.headerHeight}, Paint{Color: v.Theme().Border})
}

func (t *TableView) drawBodyCell(c Canvas, v *View, row, columnIndex int, x, y float32, bodyPaint Paint) {
	column := t.columns[columnIndex]
	cell := t.dataSource.Cell(row, columnIndex)
	cellRect := Rect{Left: x, Top: y, Right: x + column.Width, Bottom: y + t.rowHeight}
	if cell.Button {
		t.drawButtonCell(c, v, row, columnIndex, cellRect, cell, bodyPaint)
		c.DrawRect(Rect{Left: x + column.Width - 1, Top: y, Right: x + column.Width, Bottom: y + t.rowHeight}, Paint{Color: v.Theme().Border.Alpha(0.5)})
		return
	}
	if cell.Background.A != 0 {
		c.DrawRect(cellRect, Paint{Color: cell.Background})
	}
	textX := x + 8
	if cell.Image != nil {
		icon := Rect{Left: x + 6, Top: y + (t.rowHeight-18)/2, Right: x + 24, Bottom: y + (t.rowHeight+18)/2}
		c.DrawImage(cell.Image, icon, Paint{Color: RGBA(255, 255, 255, v.effectiveAlpha())})
		textX = x + 30
	}
	cp := bodyPaint
	if cell.Color.A != 0 {
		cp.Color = cell.Color
	}
	cp.Italic = cell.Italic
	available := x + column.Width - 8 - textX
	text := ellipsizeText(c, cell.Text, cp, available)
	tx := textAlignX(c, cp, text, textX, x+column.Width-8, column.Align)
	c.DrawText(text, tx, y+t.rowHeight*0.7, cp)
	c.DrawRect(Rect{Left: x + column.Width - 1, Top: y, Right: x + column.Width, Bottom: y + t.rowHeight}, Paint{Color: v.Theme().Border.Alpha(0.5)})
}

func (t *TableView) drawButtonCell(
	c Canvas,
	v *View,
	row, columnIndex int,
	cellRect Rect,
	cell TableCell,
	bodyPaint Paint,
) {
	theme := v.Theme()
	buttonRect := tableButtonRect(cellRect)
	fill := theme.Accent
	textColor := theme.AccentText
	switch {
	case cell.Disabled:
		fill = theme.Text.Alpha(0.12)
		textColor = theme.Text.Alpha(0.38)
	case row == t.pressedRow && columnIndex == t.pressedColumn:
		fill = theme.AccentPressed
	case row == t.hoverRow && columnIndex == t.hoverColumn:
		fill = theme.AccentHover
	}
	if cell.Color.A != 0 && !cell.Disabled {
		textColor = cell.Color
	}
	c.DrawRoundRect(buttonRect, min(buttonRect.Width(), buttonRect.Height())/2, Paint{Color: fill})
	cp := bodyPaint
	cp.Color = textColor
	text := ellipsizeText(c, cell.Text, cp, buttonRect.Width())
	tx := textAlignX(c, cp, text, buttonRect.Left, buttonRect.Right, Center)
	c.DrawText(text, tx, buttonRect.Top+buttonRect.Height()*0.7, cp)
}

func tableButtonRect(cell Rect) Rect {
	height := min(28, max(cell.Height()-4, 1))
	top := cell.Top + (cell.Height()-height)/2
	return Rect{
		Left:   cell.Left + 5,
		Top:    top,
		Right:  cell.Right - 5,
		Bottom: top + height,
	}
}

func cellTextX(paint Paint, text string, x, width float32, align Align, c Canvas) float32 {
	return textAlignX(c, paint, text, x+8, x+width-8, align)
}

func textAlignX(c Canvas, paint Paint, text string, left, right float32, align Align) float32 {
	if text == "" {
		return left
	}
	size := c.MeasureText(text, paint).Width
	switch align {
	case Center:
		return left + (right-left-size)/2
	case End:
		return right - size
	default:
		return left
	}
}

// DrawOverlay implements OverlayDrawer, drawing vertical and horizontal
// scrollbars.
func (t *TableView) DrawOverlay(v *View, c Canvas, bounds Rect) {
	if t == nil || v == nil || c == nil {
		return
	}
	vertical, horizontal, showVertical, showHorizontal := t.scrollbarGeometry(bounds)
	if showVertical && t.verticalScrollbar != nil {
		t.verticalScrollbar.Draw(c, vertical, t.scrollY, t.bodyHeight(), vertical.Height(), AxisVertical)
	}
	if showHorizontal && t.horizontalScrollbar != nil {
		viewport := max(bounds.Width()-t.fixedWidth(), 0)
		t.horizontalScrollbar.Draw(c, horizontal, t.scrollX, t.scrollableWidth(), viewport, AxisHorizontal)
	}
}

// HitTestPointerOverlay reserves either scrollbar before cell input.
func (t *TableView) HitTestPointerOverlay(v *View, x, y float32) bool {
	if t == nil || v == nil {
		return false
	}
	size := v.contentSize()
	vertical, horizontal, showVertical, showHorizontal := t.scrollbarGeometry(
		Rect{Right: size.Width, Bottom: size.Height},
	)
	if showVertical && t.verticalScrollbar != nil {
		track := t.verticalScrollbar.trackRect(vertical, AxisVertical)
		if x >= track.Left-2 && x <= track.Right+2 && y >= track.Top && y <= track.Bottom {
			return true
		}
	}
	if showHorizontal && t.horizontalScrollbar != nil {
		track := t.horizontalScrollbar.trackRect(horizontal, AxisHorizontal)
		if x >= track.Left && x <= track.Right && y >= track.Top-2 && y <= track.Bottom+2 {
			return true
		}
	}
	return false
}

// OnWheel scrolls table rows, or columns with a horizontal or Shift wheel.

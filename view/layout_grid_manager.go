package view

import "math"

// GridLayoutManager lays out uniformly sized rows with optional item spans.
type GridLayoutManager struct {
	columns     int
	cellWidth   float32
	cellHeight  float32
	gap         float32
	rows        [][]int
	cachedCount int
	cachedVer   uint64
	cachedCols  int
}

// NewGridLayoutManager creates a grid with a fixed column count. A zero count
// chooses columns from the viewport and cell width.
func NewGridLayoutManager(columns int) *GridLayoutManager {
	return &GridLayoutManager{
		columns:    max(columns, 0),
		cellWidth:  150,
		cellHeight: 90,
		gap:        6,
	}
}

func (g *GridLayoutManager) Axis() Axis { return AxisVertical }

func (g *GridLayoutManager) SetColumnCount(columns int) *GridLayoutManager {
	if g != nil {
		g.columns = max(columns, 0)
		g.invalidateRows()
	}
	return g
}

func (g *GridLayoutManager) SetCellSize(width, height float32) *GridLayoutManager {
	if g != nil && width > 0 && height > 0 {
		g.cellWidth = width
		g.cellHeight = height
	}
	return g
}

func (g *GridLayoutManager) SetGap(gap float32) *GridLayoutManager {
	if g != nil {
		g.gap = max(gap, 0)
	}
	return g
}

func (g *GridLayoutManager) Layout(input LayoutInput, measure ItemMeasurer) (LayoutResult, error) {
	columns := g.columns
	if columns <= 0 {
		columns = max(int((input.Viewport.Width+g.gap)/(g.cellWidth+g.gap)), 1)
	}
	g.ensureRows(input.ItemCount, input.DataVersion, columns, input.SpanSize)
	totalRows := len(g.rows)
	totalHeight := float32(totalRows)*g.cellHeight + float32(max(totalRows-1, 0))*g.gap
	firstVisible, lastVisible := g.visibleRows(input.ScrollOffset, input.Viewport.Height, 0)
	first := max(firstVisible-input.Overscan, 0)
	last := min(lastVisible+input.Overscan, totalRows)
	result := LayoutResult{
		ContentExtent: Size{Width: input.Viewport.Width, Height: totalHeight},
		VisibleRange: ItemRange{
			First: g.positionAtRow(firstVisible, input.ItemCount),
			Last:  g.positionAtRow(lastVisible, input.ItemCount),
		},
	}
	columnWidth := (input.Viewport.Width - float32(columns-1)*g.gap) / float32(columns)
	for row := first; row < last; row++ {
		rowY := float32(row) * (g.cellHeight + g.gap)
		column := 0
		for _, position := range g.rows[row] {
			span := 1
			if input.SpanSize != nil {
				span = min(max(input.SpanSize(position), 1), columns-column)
			}
			if span > columns {
				span = columns
			}
			slotX := float32(column) * (columnWidth + g.gap)
			slotW := float32(span)*columnWidth + float32(span-1)*g.gap
			measurement, err := measure(
				position,
				MakeMeasureSpec(slotW, MeasureExactly),
				MakeMeasureSpec(g.cellHeight, MeasureExactly),
			)
			if err != nil {
				return LayoutResult{}, err
			}
			inset := measurement.DecorationInset
			slot := Rect{Left: slotX, Top: rowY, Right: slotX + slotW, Bottom: rowY + g.cellHeight}
			result.Items = append(result.Items, ItemLayout{
				Position:   position,
				SlotBounds: slot,
				ViewBounds: Rect{
					Left:   slot.Left + inset.Left,
					Top:    slot.Top + inset.Top,
					Right:  slot.Right - inset.Right,
					Bottom: slot.Bottom - inset.Bottom,
				},
				SpanIndex: column,
				SpanSize:  span,
				StableID:  measurement.StableID,
			})
			column += span
		}
	}
	return result, nil
}

func (g *GridLayoutManager) OffsetForPosition(position int) float32 {
	if g == nil || position <= 0 {
		return 0
	}
	for row, positions := range g.rows {
		if len(positions) == 0 {
			continue
		}
		if position >= positions[0] && position <= positions[len(positions)-1] {
			return float32(row) * (g.cellHeight + g.gap)
		}
	}
	return 0
}

func (g *GridLayoutManager) PositionForOffset(offset float32) int {
	if g == nil || len(g.rows) == 0 {
		return 0
	}
	row := int(math.Floor(float64(max(offset, 0) / (g.cellHeight + g.gap))))
	row = min(max(row, 0), len(g.rows)-1)
	if len(g.rows[row]) == 0 {
		return 0
	}
	return g.rows[row][0]
}

func (g *GridLayoutManager) ensureRows(count int, version uint64, columns int, span func(int) int) {
	if count == g.cachedCount && version == g.cachedVer && columns == g.cachedCols {
		return
	}
	g.rows = make([][]int, 0, (count+columns-1)/max(columns, 1))
	current := make([]int, 0, columns)
	used := 0
	for position := 0; position < count; position++ {
		size := 1
		if span != nil {
			size = min(max(span(position), 1), columns)
		}
		if used > 0 && used+size > columns {
			g.rows = append(g.rows, current)
			current = make([]int, 0, columns)
			used = 0
		}
		current = append(current, position)
		used += size
		if used >= columns {
			g.rows = append(g.rows, current)
			current = make([]int, 0, columns)
			used = 0
		}
	}
	if len(current) > 0 {
		g.rows = append(g.rows, current)
	}
	g.cachedCount = count
	g.cachedVer = version
	g.cachedCols = columns
}

func (g *GridLayoutManager) visibleRows(scroll, viewport float32, extra int) (int, int) {
	if len(g.rows) == 0 {
		return 0, 0
	}
	rowExtent := g.cellHeight + g.gap
	first := max(int(math.Floor(float64(scroll/rowExtent)))-extra, 0)
	last := min(int(math.Ceil(float64((scroll+viewport)/rowExtent)))+extra, len(g.rows))
	return first, last
}

func (g *GridLayoutManager) positionAtRow(row, count int) int {
	if row <= 0 || len(g.rows) == 0 {
		return 0
	}
	if row >= len(g.rows) {
		return count
	}
	if len(g.rows[row]) == 0 {
		return count
	}
	return g.rows[row][0]
}

func (g *GridLayoutManager) invalidateRows() {
	if g != nil {
		g.cachedCount = -1
		g.cachedVer = 0
	}
}

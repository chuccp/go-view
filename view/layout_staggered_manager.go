package view

type staggeredItemMeta struct {
	position   int
	column     int
	top        float32
	slotHeight float32
	viewHeight float32
	inset      Insets
	stableID   int64
	measured   bool
}

// StaggeredGridLayoutManager lays out variable-height items in columns,
// placing each item in the currently shortest column.
type StaggeredGridLayoutManager struct {
	columns       int
	gap           float32
	estimatedSize float32
	items         []staggeredItemMeta
	columnHeights []float32
	cachedCount   int
	cachedVersion uint64
	cachedColumns int
	cachedWidth   float32
}

// NewStaggeredGridLayoutManager creates a vertical staggered grid.
func NewStaggeredGridLayoutManager(columns int) *StaggeredGridLayoutManager {
	return &StaggeredGridLayoutManager{
		columns:       max(columns, 1),
		gap:           6,
		estimatedSize: 120,
	}
}

func (*StaggeredGridLayoutManager) Axis() Axis { return AxisVertical }

func (g *StaggeredGridLayoutManager) SetColumnCount(columns int) *StaggeredGridLayoutManager {
	if g != nil {
		g.columns = max(columns, 1)
		g.invalidate()
	}
	return g
}

func (g *StaggeredGridLayoutManager) SetGap(gap float32) *StaggeredGridLayoutManager {
	if g != nil {
		g.gap = max(gap, 0)
		g.invalidate()
	}
	return g
}

func (g *StaggeredGridLayoutManager) SetEstimatedItemHeight(height float32) *StaggeredGridLayoutManager {
	if g != nil && height > 0 {
		g.estimatedSize = height
		g.invalidate()
	}
	return g
}

func (g *StaggeredGridLayoutManager) Layout(
	input LayoutInput,
	measure ItemMeasurer,
) (LayoutResult, error) {
	g.ensureGeometry(input.ItemCount, input.DataVersion, input.Viewport.Width)
	visible := g.visiblePositions(input.ScrollOffset, input.Viewport.Height)
	first := max(visible.First-input.Overscan, 0)
	last := min(visible.Last+input.Overscan, input.ItemCount)
	columnWidth := (input.Viewport.Width - float32(g.columns-1)*g.gap) / float32(g.columns)
	for pass := 0; pass < 32; pass++ {
		changed := false
		for position := first; position < last; position++ {
			if position < 0 || position >= len(g.items) {
				continue
			}
			meta := &g.items[position]
			measurement, err := measure(
				position,
				MakeMeasureSpec(columnWidth, MeasureExactly),
				MakeMeasureSpec(1<<20, MeasureAtMost),
			)
			if err != nil {
				return LayoutResult{}, err
			}
			slotHeight := measurement.ViewSize.Height + measurement.DecorationInset.Vertical()
			if !meta.measured || slotHeight != meta.slotHeight ||
				measurement.DecorationInset != meta.inset {
				changed = true
			}
			meta.slotHeight = max(slotHeight, 1)
			meta.viewHeight = measurement.ViewSize.Height
			meta.inset = measurement.DecorationInset
			meta.stableID = measurement.StableID
			meta.measured = true
		}
		if changed {
			g.reflow()
		}
		visible = g.visiblePositions(input.ScrollOffset, input.Viewport.Height)
		nextFirst := max(visible.First-input.Overscan, 0)
		nextLast := min(visible.Last+input.Overscan, input.ItemCount)
		if nextFirst == first && nextLast == last {
			break
		}
		first, last = nextFirst, nextLast
	}
	result := LayoutResult{
		ContentExtent: Size{Width: input.Viewport.Width, Height: g.contentHeight()},
		VisibleRange: ItemRange{
			First: visible.First,
			Last:  visible.Last,
		},
	}
	for position := first; position < last; position++ {
		meta := g.items[position]
		left := float32(meta.column) * (columnWidth + g.gap)
		viewTop := meta.top + meta.inset.Top
		result.Items = append(result.Items, ItemLayout{
			Position: position,
			SlotBounds: Rect{
				Left: left, Top: meta.top,
				Right: left + columnWidth, Bottom: meta.top + meta.slotHeight,
			},
			ViewBounds: Rect{
				Left:   left + meta.inset.Left,
				Top:    viewTop,
				Right:  left + columnWidth - meta.inset.Right,
				Bottom: viewTop + meta.viewHeight,
			},
			SpanIndex: meta.column,
			SpanSize:  1,
			StableID:  meta.stableID,
		})
	}
	return result, nil
}

func (g *StaggeredGridLayoutManager) OffsetForPosition(position int) float32 {
	if g == nil || position <= 0 || position >= len(g.items) {
		return 0
	}
	return max(g.items[position].top-g.gap, 0)
}

func (g *StaggeredGridLayoutManager) PositionForOffset(offset float32) int {
	if g == nil || len(g.items) == 0 {
		return 0
	}
	for _, item := range g.items {
		if item.top+item.slotHeight > offset {
			return item.position
		}
	}
	return len(g.items) - 1
}

func (g *StaggeredGridLayoutManager) ensureGeometry(count int, version uint64, width float32) {
	if count == g.cachedCount && version == g.cachedVersion &&
		g.columns == g.cachedColumns && width == g.cachedWidth {
		return
	}
	g.items = make([]staggeredItemMeta, count)
	for position := range g.items {
		g.items[position] = staggeredItemMeta{
			position: position, slotHeight: g.estimatedSize,
		}
	}
	g.cachedCount = count
	g.cachedVersion = version
	g.cachedColumns = g.columns
	g.cachedWidth = width
	g.reflow()
}

func (g *StaggeredGridLayoutManager) reflow() {
	g.columnHeights = make([]float32, g.columns)
	for position := range g.items {
		column := g.shortestColumn()
		meta := &g.items[position]
		meta.position = position
		meta.column = column
		meta.top = g.columnHeights[column]
		g.columnHeights[column] = meta.top + meta.slotHeight + g.gap
	}
}

func (g *StaggeredGridLayoutManager) shortestColumn() int {
	shortest := 0
	for column := 1; column < len(g.columnHeights); column++ {
		if g.columnHeights[column] < g.columnHeights[shortest] {
			shortest = column
		}
	}
	return shortest
}

func (g *StaggeredGridLayoutManager) visiblePositions(scroll, viewport float32) ItemRange {
	if len(g.items) == 0 {
		return ItemRange{}
	}
	first, last := len(g.items), 0
	end := scroll + viewport
	for _, item := range g.items {
		if item.top+item.slotHeight <= scroll || item.top >= end {
			continue
		}
		first = min(first, item.position)
		last = max(last, item.position+1)
	}
	if first > last {
		return ItemRange{First: 0, Last: 0}
	}
	return ItemRange{First: first, Last: last}
}

func (g *StaggeredGridLayoutManager) contentHeight() float32 {
	var height float32
	for _, item := range g.items {
		height = max(height, item.top+item.slotHeight)
	}
	return height
}

func (g *StaggeredGridLayoutManager) invalidate() {
	if g != nil {
		g.cachedCount = -1
		g.cachedVersion = 0
	}
}

var _ VirtualLayoutManager = (*StaggeredGridLayoutManager)(nil)

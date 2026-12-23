package view

import "math"

// LinearLayoutManager lays out one item per row or column.
type LinearLayoutManager struct {
	axis     Axis
	itemSize float32
	gap      float32
}

// NewLinearLayoutManager creates a fixed-size linear layout.
func NewLinearLayoutManager(axis Axis) *LinearLayoutManager {
	return &LinearLayoutManager{axis: axis, itemSize: 44, gap: 4}
}

func (l *LinearLayoutManager) SetItemSize(size float32) *LinearLayoutManager {
	if l != nil && size > 0 {
		l.itemSize = size
	}
	return l
}

func (l *LinearLayoutManager) SetGap(gap float32) *LinearLayoutManager {
	if l != nil {
		l.gap = max(gap, 0)
	}
	return l
}

func (l *LinearLayoutManager) Axis() Axis {
	if l == nil {
		return AxisVertical
	}
	return l.axis
}

func (l *LinearLayoutManager) Layout(input LayoutInput, measure ItemMeasurer) (LayoutResult, error) {
	extent := l.itemSize + l.gap
	if extent <= 0 {
		extent = 1
	}
	viewport := input.Viewport.Height
	total := float32(input.ItemCount)*l.itemSize + float32(max(input.ItemCount-1, 0))*l.gap
	if l.axis == AxisHorizontal {
		viewport = input.Viewport.Width
	}
	firstVisible := min(max(int(math.Floor(float64(input.ScrollOffset/extent))), 0), input.ItemCount)
	lastVisible := min(max(int(math.Ceil(float64((input.ScrollOffset+viewport)/extent))), firstVisible), input.ItemCount)
	first := max(firstVisible-input.Overscan, 0)
	last := min(lastVisible+input.Overscan, input.ItemCount)
	result := LayoutResult{
		ContentExtent: Size{Width: input.Viewport.Width, Height: total},
		VisibleRange:  ItemRange{First: firstVisible, Last: lastVisible},
	}
	if l.axis == AxisHorizontal {
		result.ContentExtent = Size{Width: total, Height: input.Viewport.Height}
	}
	for position := first; position < last; position++ {
		mainStart := float32(position) * extent
		var slot Rect
		var widthSpec, heightSpec MeasureSpec
		if l.axis == AxisHorizontal {
			slot = Rect{Left: mainStart, Top: 0, Right: mainStart + l.itemSize, Bottom: input.Viewport.Height}
			widthSpec = MakeMeasureSpec(l.itemSize, MeasureExactly)
			heightSpec = MakeMeasureSpec(input.Viewport.Height, MeasureAtMost)
		} else {
			slot = Rect{Left: 0, Top: mainStart, Right: input.Viewport.Width, Bottom: mainStart + l.itemSize}
			widthSpec = MakeMeasureSpec(input.Viewport.Width, MeasureExactly)
			heightSpec = MakeMeasureSpec(l.itemSize, MeasureExactly)
		}
		measurement, err := measure(position, widthSpec, heightSpec)
		if err != nil {
			return LayoutResult{}, err
		}
		inset := measurement.DecorationInset
		result.Items = append(result.Items, ItemLayout{
			Position:   position,
			SlotBounds: slot,
			ViewBounds: Rect{
				Left:   slot.Left + inset.Left,
				Top:    slot.Top + inset.Top,
				Right:  slot.Right - inset.Right,
				Bottom: slot.Bottom - inset.Bottom,
			},
			SpanIndex: 0,
			SpanSize:  1,
			StableID:  measurement.StableID,
		})
	}
	return result, nil
}

func (l *LinearLayoutManager) OffsetForPosition(position int) float32 {
	if l == nil || position <= 0 {
		return 0
	}
	return float32(position) * (l.itemSize + l.gap)
}

func (l *LinearLayoutManager) PositionForOffset(offset float32) int {
	if l == nil || l.itemSize+l.gap <= 0 {
		return 0
	}
	return max(int(math.Floor(float64(max(offset, 0)/(l.itemSize+l.gap)))), 0)
}

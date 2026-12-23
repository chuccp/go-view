package view

// ScrollAnchor preserves a stable item while data changes.
type ScrollAnchor struct {
	Position int
	StableID int64
	Offset   float32
}

// LayoutInput describes the viewport passed to a VirtualLayoutManager.
type LayoutInput struct {
	Viewport     Size
	ScrollOffset float32
	ItemCount    int
	Overscan     int
	DataVersion  uint64
	Anchor       *ScrollAnchor
	SpanSize     func(position int) int
}

// ItemMeasurement is the measured size and decoration inset for one item.
type ItemMeasurement struct {
	ViewSize        Size
	DecorationInset Insets
	StableID        int64
}

// ItemMeasurer binds and measures one visible or overscan item.
type ItemMeasurer func(
	position int,
	widthSpec, heightSpec MeasureSpec,
) (ItemMeasurement, error)

// ItemRange is a half-open range [First, Last).
type ItemRange struct {
	First int
	Last  int
}

// ItemLayout places one item in content coordinates.
type ItemLayout struct {
	Position   int
	SlotBounds Rect
	ViewBounds Rect
	SpanIndex  int
	SpanSize   int
	StableID   int64
}

// LayoutResult is returned by a VirtualLayoutManager after measuring items.
type LayoutResult struct {
	ContentExtent Size
	VisibleRange  ItemRange
	Items         []ItemLayout
}

// VirtualLayoutManager computes visible item geometry.
type VirtualLayoutManager interface {
	Axis() Axis
	Layout(input LayoutInput, measure ItemMeasurer) (LayoutResult, error)
	OffsetForPosition(position int) float32
	PositionForOffset(offset float32) int
}

// ScrollState is a runtime snapshot of virtual-list scrolling.
type ScrollState struct {
	Offset        float32
	Viewport      Size
	ContentExtent Size
	Direction     Axis
	IsScrolling   bool
	Settling      bool
}

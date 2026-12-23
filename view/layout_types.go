package view

// FlexDirection is the main axis of a FlexLayout.
type FlexDirection uint8

const (
	FlexRow FlexDirection = iota
	FlexRowReverse
	FlexColumn
	FlexColumnReverse
)

// FlexWrapMode controls whether FlexLayout wraps items onto multiple lines.
type FlexWrapMode uint8

const (
	FlexNoWrap FlexWrapMode = iota
	FlexWrapOn
	FlexWrapReverse
)

// JustifyContent distributes items along a FlexLayout main axis.
type JustifyContent uint8

const (
	JustifyStart JustifyContent = iota
	JustifyCenter
	JustifyEnd
	JustifySpaceBetween
	JustifySpaceAround
	JustifySpaceEvenly
)

// AlignContent distributes FlexLayout lines on the cross axis.
type AlignContent uint8

const (
	AlignContentStart AlignContent = iota
	AlignContentCenter
	AlignContentEnd
	AlignContentStretch
)

// AlignSelf overrides a FlexLayout parent's AlignItems for one child.
type AlignSelf uint8

const (
	AlignSelfAuto AlignSelf = iota
	AlignSelfStart
	AlignSelfCenter
	AlignSelfEnd
	AlignSelfStretch
)

// FlexBasisAuto asks a FlexLayout to use the child's requested or natural
// main-axis size. A non-negative Basis is an explicit DIP size.
const FlexBasisAuto float32 = -2

// FlexItem configures one child of a FlexLayout. A nil LayoutParams.Flex uses
// grow=0, shrink=1 and FlexBasisAuto.
type FlexItem struct {
	Grow   float32
	Shrink float32
	Basis  float32
	// BasisLength is a retained main-axis size. When set it takes precedence
	// over Basis.
	BasisLength Length

	AlignSelf AlignSelf
}

// FlexItemParams returns a FlexItem suitable for LayoutParams.Flex.
func FlexItemParams(grow, shrink, basis float32) *FlexItem {
	return &FlexItem{Grow: grow, Shrink: shrink, Basis: basis}
}

// FlexItemLengthParams returns a FlexItem with a retained main-axis basis.
func FlexItemLengthParams(grow, shrink float32, basis Length) *FlexItem {
	return &FlexItem{Grow: grow, Shrink: shrink, BasisLength: basis}
}

// GridItem places one child in a GridLayout. Row and Column are 1-based grid
// lines; zero asks the grid to place that axis automatically. Spans less than
// one are treated as one.
type GridItem struct {
	Row, Column         int
	RowSpan, ColumnSpan int
	Area                string
}

// GridItemParams returns a GridItem suitable for LayoutParams.Grid.
func GridItemParams(row, column, rowSpan, columnSpan int) *GridItem {
	return &GridItem{
		Row: row, Column: column,
		RowSpan: rowSpan, ColumnSpan: columnSpan,
	}
}

// GridTrack describes one GridLayout column or row. Size is a fixed DIP size
// and acts as a minimum when Weight is positive. Weight distributes remaining
// space like CSS fr units. A zero Size and Weight is an auto track.
type GridTrack struct {
	Size    float32
	Weight  float32
	MinSize float32
	MaxSize float32
	AutoMax bool
	Repeat  *GridRepeat
}

// GridRepeatMode controls explicit and automatic track repetition.
type GridRepeatMode uint8

const (
	GridRepeatCount GridRepeatMode = iota
	GridRepeatAutoFill
	GridRepeatAutoFit
)

// GridRepeat expands one track repeatedly. Track cannot itself be a repeat.
type GridRepeat struct {
	Mode  GridRepeatMode
	Count int
	Track GridTrack
}

// GridArea names a rectangular placement using 1-based grid lines.
type GridArea struct {
	Row, Column         int
	RowSpan, ColumnSpan int
}

// GridAutoTrack returns an auto-sized track.
func GridAutoTrack() GridTrack { return GridTrack{} }

// GridFixedTrack returns a fixed-size track.
func GridFixedTrack(size float32) GridTrack {
	if size < 0 {
		size = 0
	}
	return GridTrack{Size: size, MinSize: size, MaxSize: size}
}

// GridFractionTrack returns a fractional track.
func GridFractionTrack(weight float32) GridTrack {
	if weight < 0 {
		weight = 0
	}
	return GridTrack{Weight: weight}
}

// GridMinMaxTrack declares a bounded track. A non-positive maximum is
// unbounded when weight is positive and otherwise uses the minimum.
func GridMinMaxTrack(minimum, maximum, weight float32) GridTrack {
	minimum = max(minimum, 0)
	maximum = max(maximum, 0)
	if maximum > 0 && maximum < minimum {
		maximum = minimum
	}
	weight = max(weight, 0)
	track := GridTrack{
		MinSize: minimum,
		MaxSize: maximum,
		Weight:  weight,
		AutoMax: maximum == 0 && weight == 0,
	}
	if weight == 0 && maximum > 0 {
		track.Size = maximum
	} else {
		track.Size = minimum
	}
	return track
}

// GridRepeatTrack repeats track exactly count times.
func GridRepeatTrack(count int, track GridTrack) GridTrack {
	return GridTrack{Repeat: &GridRepeat{
		Mode: GridRepeatCount, Count: max(count, 0), Track: track,
	}}
}

// GridAutoFillTrack fills available space with as many copies as fit.
func GridAutoFillTrack(track GridTrack) GridTrack {
	return GridTrack{Repeat: &GridRepeat{Mode: GridRepeatAutoFill, Track: track}}
}

// GridAutoFitTrack fills available space and collapses empty repeated tracks.
func GridAutoFitTrack(track GridTrack) GridTrack {
	return GridTrack{Repeat: &GridRepeat{Mode: GridRepeatAutoFit, Track: track}}
}

// SetFlex configures this view as a FlexLayout item.
func (v *View) SetFlex(grow, shrink, basis float32) *View {
	if v == nil {
		return nil
	}
	v.lp.Flex = &FlexItem{Grow: grow, Shrink: shrink, Basis: basis}
	v.RequestLayout()
	return v
}

// SetFlexItem replaces this view's FlexLayout item configuration.
func (v *View) SetFlexItem(item FlexItem) *View {
	if v == nil {
		return nil
	}
	v.lp.Flex = &item
	v.RequestLayout()
	return v
}

// SetAlignSelf overrides the parent FlexLayout's cross-axis alignment.
func (v *View) SetAlignSelf(align AlignSelf) *View {
	if v == nil {
		return nil
	}
	if v.lp.Flex == nil {
		v.lp.Flex = &FlexItem{Shrink: 1, Basis: FlexBasisAuto}
	}
	v.lp.Flex.AlignSelf = align
	v.RequestLayout()
	return v
}

// SetGrid places this view in a GridLayout.
func (v *View) SetGrid(row, column, rowSpan, columnSpan int) *View {
	if v == nil {
		return nil
	}
	v.lp.Grid = &GridItem{
		Row: row, Column: column,
		RowSpan: rowSpan, ColumnSpan: columnSpan,
	}
	v.RequestLayout()
	return v
}

// SetGridItem replaces this view's GridLayout placement.
func (v *View) SetGridItem(item GridItem) *View {
	if v == nil {
		return nil
	}
	v.lp.Grid = &item
	v.RequestLayout()
	return v
}

// SetGridArea places this view by a name declared on its GridLayout.
func (v *View) SetGridArea(name string) *View {
	if v == nil {
		return nil
	}
	item := GridItem{Area: name}
	if v.lp.Grid != nil {
		item = *v.lp.Grid
		item.Area = name
		item.Row, item.Column = 0, 0
		item.RowSpan, item.ColumnSpan = 0, 0
	}
	v.lp.Grid = &item
	v.RequestLayout()
	return v
}

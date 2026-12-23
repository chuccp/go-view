package view

import (
	"github.com/chuccp/go-view/internal/util"
)

func clampInt(v, lo, hi int) int {
	return util.ClampInt(v, lo, hi)
}

func clampFloat(v, lo, hi float32) float32 {
	return util.ClampFloat(v, lo, hi)
}

func absf(v float32) float32 {
	return util.Abs(v)
}

// Size is a width and height in DIPs.
type Size struct {
	Width, Height float32
}

// Insets is space on four sides, in DIPs.
type Insets struct {
	Left, Top, Right, Bottom float32
}

// Horizontal returns Left+Right.
func (i Insets) Horizontal() float32 { return i.Left + i.Right }

// Vertical returns Top+Bottom.
func (i Insets) Vertical() float32 { return i.Top + i.Bottom }

// Rect is an axis-aligned rectangle in DIPs.
type Rect struct {
	Left, Top, Right, Bottom float32
}

// Width returns Right-Left.
func (r Rect) Width() float32 { return r.Right - r.Left }

// Height returns Bottom-Top.
func (r Rect) Height() float32 { return r.Bottom - r.Top }

// Contains reports whether x,y is inside the rectangle. The right and bottom
// edges are exclusive.
func (r Rect) Contains(x, y float32) bool {
	return x >= r.Left && y >= r.Top && x < r.Right && y < r.Bottom
}

// Inset shrinks the rectangle by i.
func (r Rect) Inset(i Insets) Rect {
	return Rect{
		Left:   r.Left + i.Left,
		Top:    r.Top + i.Top,
		Right:  r.Right - i.Right,
		Bottom: r.Bottom - i.Bottom,
	}
}

// Inflate grows the rectangle by d on every side.
func (r Rect) Inflate(d float32) Rect {
	return Rect{r.Left - d, r.Top - d, r.Right + d, r.Bottom + d}
}

// MeasureMode says how a MeasureSpec size constrains a view.
type MeasureMode uint8

const (
	// MeasureUnspecified means the view may choose any size.
	MeasureUnspecified MeasureMode = iota
	// MeasureExactly means the view must use the given size.
	MeasureExactly
	// MeasureAtMost means the view may be smaller than the given size.
	MeasureAtMost
)

// MeasureSpec is a size constraint in DIPs. Size is the content area; padding
// has already been deducted by the caller.
type MeasureSpec struct {
	Mode MeasureMode
	Size float32
	// Available is the containing area before an explicit Size is applied.
	// Percentage view constraints resolve against this value.
	Available float32
}

// MakeMeasureSpec builds a spec.
func MakeMeasureSpec(size float32, mode MeasureMode) MeasureSpec {
	if size < 0 {
		size = 0
	}
	return MeasureSpec{Mode: mode, Size: size, Available: size}
}

func (s MeasureSpec) subtract(v float32) MeasureSpec {
	if s.Mode == MeasureUnspecified {
		if s.Available > 0 {
			s.Available = max(s.Available-v, 0)
		}
		return s
	}
	n := s.Size - v
	if n < 0 {
		n = 0
	}
	available := s.Available - v
	if available < 0 {
		available = 0
	}
	return MeasureSpec{Mode: s.Mode, Size: n, Available: available}
}

func (s MeasureSpec) withAvailable(available float32) MeasureSpec {
	if available < 0 {
		available = 0
	}
	s.Available = available
	return s
}

// Gravity places content or children. The horizontal and vertical halves may
// be combined, e.g. GravityTop|GravityRight.
type Gravity uint8

const (
	GravityTop Gravity = 1 << iota
	GravityBottom
	GravityLeft
	GravityRight

	GravityCenterVertical   = GravityTop | GravityBottom
	GravityCenterHorizontal = GravityLeft | GravityRight
	GravityCenter           = GravityCenterVertical | GravityCenterHorizontal

	GravityStart = GravityLeft
	GravityEnd   = GravityRight
)

// Align places content along one axis.
type Align uint8

const (
	Start Align = iota
	Center
	End
	Stretch
)

// Visibility controls whether a view is drawn and takes space.
type Visibility uint8

const (
	Visible Visibility = iota
	Invisible
	Gone
)

// Orientation is the direction of a LinearLayout.
type Orientation uint8

const (
	Horizontal Orientation = iota
	Vertical
)

// LayoutParams is the common layout configuration for a child view.
type LayoutParams struct {
	// Width and Height are DIPs. MatchParent means fill the parent's content
	// area; WrapContent (zero) means ask the content for its size.
	Width, Height float32
	// WidthLength and HeightLength add percentages and Window-relative sizes.
	// A zero Unit keeps the legacy Width and Height values.
	WidthLength, HeightLength Length

	// Weight is used by LinearLayout. Zero disables weight distribution.
	Weight float32

	// Gravity positions the child inside its parent, where the parent supports it.
	Gravity Gravity

	// Margins add space around the child, in DIPs.
	Margins Insets

	// Flex configures a child of FlexLayout. Nil uses grow=0, shrink=1 and
	// automatic basis.
	Flex *FlexItem

	// Grid configures a child of GridLayout. Nil uses automatic placement.
	Grid *GridItem

	// Position controls whether the View participates in its parent's normal
	// layout or is placed by a positioning area.
	Position PositionMode
	// PositionOffsets are resolved against the selected positioning area.
	PositionOffsets PositionOffsets
	// LayerOrder changes paint and hit order without changing tree order.
	LayerOrder int
	// ArrangementOrder changes Flex and Grid placement without changing tree order.
	ArrangementOrder int
	// PositionArea makes this View a coordinate area for independent children.
	PositionArea bool
}

// PositionMode selects how a child is placed after normal layout.
type PositionMode uint8

const (
	// PositionFlow participates in the parent layout.
	PositionFlow PositionMode = iota
	// PositionIndependent is placed in the nearest positioning area without
	// occupying normal layout space.
	PositionIndependent
	// PositionWindow is placed in Window client coordinates.
	PositionWindow
	// PositionScrollClamped stays within the nearest scroll viewport while
	// preserving its offset within the scrollable content.
	PositionScrollClamped
)

// PositionOffsets contains optional edges relative to a positioning area.
type PositionOffsets struct {
	Left, Top, Right, Bottom Length
}

// OverflowMode controls whether descendants are clipped to a View on one axis.
type OverflowMode uint8

const (
	OverflowHidden OverflowMode = iota
	OverflowVisible
)

func (p LayoutParams) clone() LayoutParams {
	if p.Flex != nil {
		flex := *p.Flex
		p.Flex = &flex
	}
	if p.Grid != nil {
		grid := *p.Grid
		p.Grid = &grid
	}
	return p
}

const (
	// MatchParent makes a view fill the parent's content area.
	MatchParent float32 = -1
	// WrapContent makes a view use its content size.
	WrapContent float32 = 0
)

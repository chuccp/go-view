package view

// SplitOrientation controls how a SplitView arranges its two panes.
type SplitOrientation uint8

const (
	SplitHorizontal SplitOrientation = iota
	SplitVertical
)

// SplitView arranges two panes separated by a draggable divider.
type SplitView struct {
	*ViewGroup
	orientation   SplitOrientation
	ratio         float32
	dividerSize   float32
	minPaneSize   float32
	startSize     float32
	dragging      bool
	onRatioChange func(float32)
	start         ViewRef
	end           ViewRef
}

// NewSplitView creates a two-pane container.
func NewSplitView(ctx Context, orientation SplitOrientation) *SplitView {
	s := &SplitView{
		orientation: orientation,
		ratio:       0.5,
		dividerSize: 6,
		minPaneSize: 80,
	}
	s.ViewGroup = NewCustomViewGroup(ctx, s)
	s.SetFocusable(true)
	s.SetClickable(true)
	return s
}

// SetStart replaces the first pane.
func (s *SplitView) SetStart(v ViewRef) *SplitView {
	if s == nil {
		return nil
	}
	s.start = v
	s.rebuildPanes()
	return s
}

// SetEnd replaces the second pane.
func (s *SplitView) SetEnd(v ViewRef) *SplitView {
	if s == nil {
		return nil
	}
	s.end = v
	s.rebuildPanes()
	return s
}

func (s *SplitView) rebuildPanes() {
	s.RemoveAllViews()
	if s.start != nil {
		s.ViewGroup.AddView(s.start, LayoutParams{Width: MatchParent, Height: MatchParent})
	}
	if s.end != nil {
		s.ViewGroup.AddView(s.end, LayoutParams{Width: MatchParent, Height: MatchParent})
	}
	s.RequestLayout()
}

// SetSplitPosition sets the first pane fraction in [0,1].
func (s *SplitView) SetSplitPosition(ratio float32) *SplitView {
	if s == nil {
		return nil
	}
	ratio = normalizeSplitRatio(ratio, s.minPaneSize, s.dividerSize, s.measuredW, s.measuredH, s.orientation)
	hadFixedStart := s.startSize > 0
	s.startSize = 0
	if ratio == s.ratio && !hadFixedStart {
		return s
	}
	s.ratio = ratio
	if s.onRatioChange != nil {
		s.onRatioChange(ratio)
	}
	s.RequestLayout()
	s.Invalidate()
	return s
}

// SetStartSize fixes the first pane to size DIPs while leaving the second pane
// flexible. Dragging the divider or calling SetSplitPosition returns to a ratio.
func (s *SplitView) SetStartSize(size float32) *SplitView {
	if s == nil {
		return s
	}
	s.startSize = max(size, 0)
	s.RequestLayout()
	s.Invalidate()
	return s
}

// SplitPosition returns the first pane fraction.
func (s *SplitView) SplitPosition() float32 {
	if s == nil {
		return 0
	}
	return s.ratio
}

// SetDividerSize sets divider thickness in DIPs.
func (s *SplitView) SetDividerSize(size float32) *SplitView {
	if s == nil || size <= 0 {
		return s
	}
	s.dividerSize = size
	s.RequestLayout()
	s.Invalidate()
	return s
}

// SetMinimumPaneSize sets the minimum size of either pane.
func (s *SplitView) SetMinimumPaneSize(size float32) *SplitView {
	if s == nil {
		return s
	}
	s.minPaneSize = max(size, 0)
	s.SetSplitPosition(s.ratio)
	return s
}

// OnRatioChanged installs a divider movement callback.
func (s *SplitView) OnRatioChanged(fn func(float32)) *SplitView {
	if s != nil {
		s.onRatioChange = fn
	}
	return s
}

func normalizeSplitRatio(ratio, minSize, divider, width, height float32, orientation SplitOrientation) float32 {
	ratio = clampFloat(ratio, 0, 1)
	total := width
	if orientation == SplitVertical {
		total = height
	}
	available := total - divider
	if available <= 0 || minSize <= 0 {
		return ratio
	}
	minRatio := minSize / available
	maxRatio := 1 - minRatio
	if minRatio >= maxRatio {
		return 0.5
	}
	return clampFloat(ratio, minRatio, maxRatio)
}

// MeasureContent implements Measurer.
func (s *SplitView) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if s == nil || len(s.children) < 2 {
		return Size{}
	}
	availableW := width.Size
	availableH := height.Size
	firstSize, secondSize := availableW, availableH
	if s.orientation == SplitHorizontal {
		firstSize = s.firstPaneSize(availableW)
		secondSize = max(0, availableW-s.dividerSize-firstSize)
		s.children[0].measure(c, MakeMeasureSpec(firstSize, MeasureExactly), MakeMeasureSpec(availableH, MeasureExactly))
		s.children[1].measure(c, MakeMeasureSpec(secondSize, MeasureExactly), MakeMeasureSpec(availableH, MeasureExactly))
	} else {
		firstSize = s.firstPaneSize(availableH)
		secondSize = max(0, availableH-s.dividerSize-firstSize)
		s.children[0].measure(c, MakeMeasureSpec(availableW, MeasureExactly), MakeMeasureSpec(firstSize, MeasureExactly))
		s.children[1].measure(c, MakeMeasureSpec(availableW, MeasureExactly), MakeMeasureSpec(secondSize, MeasureExactly))
	}
	return Size{Width: availableW, Height: availableH}
}

// LayoutContent implements Layouter.
func (s *SplitView) LayoutContent(v *View, bounds Rect) {
	if s == nil || len(s.children) < 2 {
		return
	}
	if s.orientation == SplitHorizontal {
		first := s.firstPaneSize(bounds.Width())
		s.children[0].layout(Rect{Right: first, Bottom: bounds.Height()})
		left := first + s.dividerSize
		s.children[1].layout(Rect{Left: left, Right: bounds.Right, Bottom: bounds.Height()})
		return
	}
	first := s.firstPaneSize(bounds.Height())
	s.children[0].layout(Rect{Right: bounds.Width(), Bottom: first})
	top := first + s.dividerSize
	s.children[1].layout(Rect{Top: top, Right: bounds.Width(), Bottom: bounds.Bottom})
}

// DrawContent draws the divider behind both panes.
func (s *SplitView) DrawContent(v *View, c Canvas, bounds Rect) {
	if s == nil || v == nil || c == nil {
		return
	}
	t := v.Theme()
	rect := s.dividerRect(bounds)
	color := t.Border
	if s.HasFocus() {
		color = t.Accent.Alpha(0.7)
	}
	c.DrawRect(rect, Paint{Color: color})
}

func (s *SplitView) dividerRect(bounds Rect) Rect {
	if s.orientation == SplitHorizontal {
		left := s.firstPaneSize(bounds.Width())
		return Rect{Left: left, Right: left + s.dividerSize, Bottom: bounds.Height()}
	}
	top := s.firstPaneSize(bounds.Height())
	return Rect{Top: top, Bottom: top + s.dividerSize, Right: bounds.Width()}
}

func (s *SplitView) firstPaneSize(total float32) float32 {
	available := max(0, total-s.dividerSize)
	if s.startSize > 0 {
		if s.minPaneSize > 0 && available >= s.minPaneSize*2 {
			return clampFloat(s.startSize, s.minPaneSize, available-s.minPaneSize)
		}
		return clampFloat(s.startSize, 0, available)
	}
	return max(0, available*s.ratio)
}

// OnMouseDown begins divider dragging when the pointer is on the divider.
func (s *SplitView) HandleMouseDown(v *View, ev *Event) {
	if s == nil || assertEventButton(ev, MouseLeft) == false {
		return
	}
	rect := s.dividerRect(Rect{Right: v.GetWidth(), Bottom: v.GetHeight()}).Inflate(3)
	x, y := s.eventPoint(v, ev)
	if !rect.Contains(x, y) {
		return
	}
	v.RequestFocus()
	s.dragging = true
	ev.PreventDefault()
}

// CursorAt returns a resize cursor over the divider or while dragging.
func (s *SplitView) CursorAt(v *View, x, y float32) CursorShape {
	if s == nil || v == nil {
		return CursorDefault
	}
	if s.dragging {
		if s.orientation == SplitHorizontal {
			return CursorResizeEW
		}
		return CursorResizeNS
	}
	rect := s.dividerRect(Rect{Right: v.GetWidth(), Bottom: v.GetHeight()}).Inflate(4)
	if !rect.Contains(x, y) {
		return CursorDefault
	}
	if s.orientation == SplitHorizontal {
		return CursorResizeEW
	}
	return CursorResizeNS
}

// OnMouseMove updates the split ratio while dragging.
func (s *SplitView) HandleMouseMove(v *View, ev *Event) {
	if s == nil || !s.dragging || ev.Buttons&MouseLeft == 0 {
		return
	}
	ratio := s.ratio
	if s.orientation == SplitHorizontal {
		x, _ := s.eventPoint(v, ev)
		ratio = (x - s.dividerSize/2) / max(v.GetWidth()-s.dividerSize, 1)
	} else {
		_, y := s.eventPoint(v, ev)
		ratio = (y - s.dividerSize/2) / max(v.GetHeight()-s.dividerSize, 1)
	}
	s.SetSplitPosition(ratio)
	ev.PreventDefault()
}

func (s *SplitView) eventPoint(v *View, event *Event) (float32, float32) {
	if v == nil || event == nil {
		return 0, 0
	}
	bounds := v.absoluteBounds()
	return event.ClientX - bounds.Left - v.padding.Left,
		event.ClientY - bounds.Top - v.padding.Top
}

// OnMouseUp stops divider dragging.
func (s *SplitView) HandleMouseUp(*View, *Event) {
	if s != nil {
		s.dragging = false
	}
}

// OnKeyDown adjusts the divider with arrow keys.
func (s *SplitView) HandleKeyDown(v *View, ev *Event) {
	if s == nil || ev == nil {
		return
	}
	step := float32(0.02)
	if ev.ShiftKey {
		step = 0.1
	}
	delta := float32(0)
	switch {
	case s.orientation == SplitHorizontal && ev.Key == KeyLeft:
		delta = -step
	case s.orientation == SplitHorizontal && ev.Key == KeyRight:
		delta = step
	case s.orientation == SplitVertical && ev.Key == KeyUp:
		delta = -step
	case s.orientation == SplitVertical && ev.Key == KeyDown:
		delta = step
	default:
		return
	}
	s.SetSplitPosition(s.ratio + delta)
	ev.PreventDefault()
}

// SaveViewState stores the split ratio.
func (s *SplitView) SaveViewState(_ *View, state StateWriter) {
	if s != nil && state != nil {
		state.PutFloat("splitRatio", s.ratio)
		state.PutFloat("splitStartSize", s.startSize)
	}
}

// RestoreViewState restores the split ratio.
func (s *SplitView) RestoreViewState(v *View, state StateReader) {
	if s == nil || state == nil {
		return
	}
	if ratio, ok := state.GetFloat("splitRatio"); ok {
		s.ratio = clampFloat(ratio, 0, 1)
		if size, hasSize := state.GetFloat("splitStartSize"); hasSize {
			s.startSize = max(size, 0)
		}
		if v != nil {
			v.RequestLayout()
			v.Invalidate()
		}
	}
}

func assertEventButton(ev *Event, button MouseButton) bool {
	return ev != nil && ev.Button == button
}

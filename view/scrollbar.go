package view

// ScrollbarOptions configures an overlay scrollbar.
type ScrollbarOptions struct {
	Visible      bool
	Width        float32
	MinThumbSize float32
	Interactive  bool
	TrackColor   Color
	ThumbColor   Color
}

// Scrollbar draws and optionally drags one scrollbar.
type Scrollbar struct {
	options     ScrollbarOptions
	dragging    bool
	trackStart  float32
	trackExtent float32
	grabOffset  float32
	axis        Axis
}

// NewScrollbar creates an overlay scrollbar.
func NewScrollbar(options ScrollbarOptions) *Scrollbar {
	if options.Width <= 0 {
		options.Width = 6
	}
	if options.MinThumbSize <= 0 {
		options.MinThumbSize = 24
	}
	if options.TrackColor.A == 0 {
		options.TrackColor = RGBA(101, 113, 128, 0.16)
	}
	if options.ThumbColor.A == 0 {
		options.ThumbColor = RGBA(80, 93, 108, 0.62)
	}
	return &Scrollbar{options: options}
}

func (s *Scrollbar) Options() ScrollbarOptions {
	if s == nil {
		return ScrollbarOptions{}
	}
	return s.options
}

func (s *Scrollbar) SetOptions(options ScrollbarOptions) {
	if s == nil {
		return
	}
	*s = *NewScrollbar(options)
}

func (s *Scrollbar) Draw(
	canvas Canvas,
	bounds Rect,
	scrollOffset, contentExtent, viewportExtent float32,
	axis Axis,
) {
	if s == nil || !s.options.Visible || canvas == nil || contentExtent <= viewportExtent {
		return
	}
	s.axis = axis
	track := s.trackRect(bounds, axis)
	if track.Width() <= 0 || track.Height() <= 0 {
		return
	}
	canvas.DrawRoundRect(track, s.options.Width/2, Paint{Color: s.options.TrackColor})
	extent := track.Height()
	if axis == AxisHorizontal {
		extent = track.Width()
	}
	thumbExtent := max(extent*viewportExtent/contentExtent, min(s.options.MinThumbSize, extent))
	maxScroll := max(contentExtent-viewportExtent, 1)
	ratio := clampFloat(scrollOffset/maxScroll, 0, 1)
	available := max(extent-thumbExtent, 0)
	start := ratio * available
	thumb := track
	if axis == AxisHorizontal {
		thumb.Left = track.Left + start
		thumb.Right = thumb.Left + thumbExtent
	} else {
		thumb.Top = track.Top + start
		thumb.Bottom = thumb.Top + thumbExtent
	}
	canvas.DrawRoundRect(thumb, min(s.options.Width/2, 4), Paint{Color: s.options.ThumbColor})
}

func (s *Scrollbar) HandlePointer(
	event *Event,
	bounds Rect,
	currentOffset float32,
	viewportExtent, contentExtent float32,
) (float32, bool) {
	return s.HandlePointerAxis(event, bounds, currentOffset, viewportExtent, contentExtent, s.axis)
}

// HandlePointerAxis handles one scrollbar on an explicit axis. It is used by
// containers that draw and drag vertical and horizontal scrollbars together.
func (s *Scrollbar) HandlePointerAxis(
	event *Event,
	bounds Rect,
	currentOffset float32,
	viewportExtent, contentExtent float32,
	axis Axis,
) (float32, bool) {
	if s == nil || !s.options.Interactive || event == nil || contentExtent <= viewportExtent {
		return currentOffset, false
	}
	s.axis = axis
	track := s.trackRect(bounds, s.axis)
	position := event.OffsetY
	if s.axis == AxisHorizontal {
		position = event.OffsetX
	}
	trackPosition := track.Top
	trackExtent := track.Height()
	if s.axis == AxisHorizontal {
		trackPosition = track.Left
		trackExtent = track.Width()
	}
	inside := event.OffsetY >= track.Top && event.OffsetY <= track.Bottom &&
		event.OffsetX >= track.Left && event.OffsetX <= track.Right
	switch event.Type {
	case EventMouseDown:
		if !inside {
			return currentOffset, false
		}
		s.dragging = true
		s.trackStart = trackPosition
		s.trackExtent = trackExtent
		thumbExtent := s.thumbExtent(trackExtent, viewportExtent, contentExtent)
		available := max(trackExtent-thumbExtent, 0)
		maxScroll := max(contentExtent-viewportExtent, 0)
		thumbStart := (currentOffset / maxScroll) * available
		thumbPosition := trackPosition + thumbStart
		if position >= thumbPosition && position <= thumbPosition+thumbExtent {
			s.grabOffset = position - thumbPosition
		} else {
			// Clicking the track places the thumb's center under the pointer.
			s.grabOffset = thumbExtent / 2
		}
		return s.offsetFromPosition(position, viewportExtent, contentExtent), true
	case EventMouseMove:
		if !s.dragging {
			return currentOffset, false
		}
		return s.offsetFromPosition(position, viewportExtent, contentExtent), true
	case EventMouseUp:
		if s.dragging {
			s.dragging = false
			return currentOffset, true
		}
	}
	return currentOffset, false
}

func (s *Scrollbar) CancelDrag() {
	if s != nil {
		s.dragging = false
	}
}

func (s *Scrollbar) trackRect(bounds Rect, axis Axis) Rect {
	width := s.options.Width
	if axis == AxisHorizontal {
		return Rect{
			Left:   bounds.Left + 2,
			Top:    bounds.Bottom - width - 2,
			Right:  bounds.Right - 2,
			Bottom: bounds.Bottom - 2,
		}
	}
	return Rect{
		Left:   bounds.Right - width - 2,
		Top:    bounds.Top + 2,
		Right:  bounds.Right - 2,
		Bottom: bounds.Bottom - 2,
	}
}

func (s *Scrollbar) offsetFromPosition(position, viewportExtent, contentExtent float32) float32 {
	maxScroll := max(contentExtent-viewportExtent, 0)
	thumbExtent := s.thumbExtent(s.trackExtent, viewportExtent, contentExtent)
	available := max(s.trackExtent-thumbExtent, 0)
	if available <= 0 || maxScroll <= 0 {
		return 0
	}
	thumbStart := clampFloat(position-s.trackStart-s.grabOffset, 0, available)
	return thumbStart / available * maxScroll
}

func (s *Scrollbar) thumbExtent(trackExtent, viewportExtent, contentExtent float32) float32 {
	return max(
		trackExtent*viewportExtent/contentExtent,
		min(s.options.MinThumbSize, trackExtent),
	)
}

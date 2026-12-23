package material

import (
	"fmt"
	"math"

	"github.com/chuccp/go-view/view"
)

// Slider selects a value by pointer drag or keyboard step.
type Slider struct {
	*view.View

	min, max, value, step float32
	dragging              bool
	onChange              func(float32)
}

// NewSlider creates a slider from 0 to 100 with step 1.
func NewSlider(ctx view.Context) *Slider {
	s := &Slider{max: 100, step: 1}
	s.View = view.NewCustomView(ctx, s)
	s.SetClickable(true)
	s.SetFocusable(true)
	s.SetPadding(8, 4, 8, 4)
	s.SetMinimumWidth(200)
	s.SetMinimumHeight(32)
	s.SetCursor(view.CursorCrosshair)
	s.SetAccessibilityRole(view.AccessibilityGroup)
	s.SetAccessibilityValue("0")
	return s
}

// SetRange changes min, max and step.
func (s *Slider) SetRange(minimum, maximum, step float32) *Slider {
	if s == nil || maximum <= minimum || step <= 0 {
		return s
	}
	s.min, s.max, s.step = minimum, maximum, step
	s.value = s.snap(s.value)
	s.updateAccessibility()
	s.Invalidate()
	return s
}

// SetValue changes the value without firing callbacks.
func (s *Slider) SetValue(value float32) *Slider {
	if s == nil {
		return nil
	}
	s.setValue(value, false)
	return s
}

// Value returns the current value.
func (s *Slider) Value() float32 {
	if s == nil {
		return 0
	}
	return s.value
}

// OnChange installs a value callback.
func (s *Slider) OnChange(fn func(float32)) *Slider {
	if s != nil {
		s.onChange = fn
	}
	return s
}

func (s *Slider) setValue(value float32, notify bool) {
	if s == nil {
		return
	}
	value = s.snap(value)
	if value == s.value {
		return
	}
	s.value = value
	s.updateAccessibility()
	s.Invalidate()
	if notify {
		s.EmitEvent(view.EventChange)
		if s.onChange != nil {
			s.onChange(value)
		}
	}
}

func (s *Slider) snap(value float32) float32 {
	maxValue := s.max
	if maxValue <= 0 {
		maxValue = 100
	}
	if value < s.min {
		value = s.min
	}
	if value > maxValue {
		value = maxValue
	}
	if s.step > 0 {
		value = s.min + float32(math.Round(float64((value-s.min)/s.step)))*s.step
	}
	return min(max(value, s.min), maxValue)
}

func (s *Slider) updateAccessibility() {
	if s == nil || s.View == nil {
		return
	}
	s.SetAccessibilityValue(fmt.Sprintf("%g", s.value))
}

// HandleMouseDown begins dragging and updates the value.
func (s *Slider) HandleMouseDown(v *view.View, e *view.Event) {
	if s == nil || e == nil || e.Button != view.MouseLeft {
		return
	}
	s.dragging = true
	v.RequestFocus()
	s.setValueFromOffset(v, e.OffsetX, true)
}

// HandleMouseMove continues dragging while the primary button is held.
func (s *Slider) HandleMouseMove(v *view.View, e *view.Event) {
	if s == nil || !s.dragging || e == nil {
		return
	}
	if e.Buttons&view.MouseLeft == 0 {
		s.dragging = false
		return
	}
	s.setValueFromOffset(v, e.OffsetX, true)
}

// HandleMouseUp ends dragging.
func (s *Slider) HandleMouseUp(_ *view.View, _ *view.Event) {
	if s != nil {
		s.dragging = false
	}
}

func (s *Slider) setValueFromOffset(v *view.View, offsetX float32, notify bool) {
	width := v.GetWidth() - v.PaddingInsets().Horizontal()
	if width <= 0 {
		return
	}
	thumbRadius := float32(8)
	usable := max(width-thumbRadius*2, 1)
	t := clamp01((offsetX - thumbRadius) / usable)
	s.setValue(s.min+(s.max-s.min)*t, notify)
}

// HandleKeyDown supports arrows, Page Up/Down, Home and End.
func (s *Slider) HandleKeyDown(_ *view.View, e *view.Event) {
	if s == nil || e == nil || !s.IsEnabled() {
		return
	}
	delta := s.step
	if e.ShiftKey {
		delta *= 10
	}
	switch e.Key {
	case view.KeyLeft, view.KeyDown:
		s.setValue(s.value-delta, true)
	case view.KeyRight, view.KeyUp:
		s.setValue(s.value+delta, true)
	case view.KeyPageDown:
		s.setValue(s.value-delta*10, true)
	case view.KeyPageUp:
		s.setValue(s.value+delta*10, true)
	case view.KeyHome:
		s.setValue(s.min, true)
	case view.KeyEnd:
		s.setValue(s.max, true)
	default:
		return
	}
	e.PreventDefault()
}

// DrawContent draws the track, active range and thumb.
func (s *Slider) DrawContent(v *view.View, c view.Canvas, bounds view.Rect) {
	if s == nil || v == nil || c == nil || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	theme := v.Theme()
	colors := colorsOf(theme)
	opacity := opacitiesOf(theme)
	const thumbRadius float32 = 8
	trackHeight := float32(4)
	centerY := bounds.Top + bounds.Height()/2
	left := bounds.Left + thumbRadius
	right := bounds.Right - thumbRadius
	if right <= left {
		return
	}
	rangeSize := s.max - s.min
	t := float32(0)
	if rangeSize > 0 {
		t = clamp01((s.value - s.min) / rangeSize)
	}
	thumbX := left + (right-left)*t

	stateOpacity := float32(0)
	if v.IsEnabled() {
		switch v.CurrentVisualState() {
		case view.VisualStatePressed:
			stateOpacity = opacity.Pressed
		case view.VisualStateFocused:
			stateOpacity = opacity.Focus
		case view.VisualStateHover:
			stateOpacity = opacity.Hover
		}
	}
	if stateOpacity > 0 {
		r := thumbRadius * 2
		c.DrawRoundRect(view.Rect{
			Left: thumbX - r, Top: centerY - r,
			Right: thumbX + r, Bottom: centerY + r,
		}, r, view.Paint{Color: colors.Primary.Alpha(stateOpacity)})
	}

	trackColor := colors.SurfaceVariant
	activeColor := colors.Primary
	thumbColor := colors.Primary
	if !v.IsEnabled() {
		trackColor = colors.OnSurface.Alpha(0.12)
		activeColor = colors.OnSurface.Alpha(0.38)
		thumbColor = colors.OnSurface.Alpha(0.38)
	}
	c.DrawRoundRect(view.Rect{
		Left: bounds.Left, Top: centerY - trackHeight/2,
		Right: bounds.Right, Bottom: centerY + trackHeight/2,
	}, trackHeight/2, view.Paint{Color: trackColor})
	c.DrawRoundRect(view.Rect{
		Left: bounds.Left, Top: centerY - trackHeight/2,
		Right: thumbX, Bottom: centerY + trackHeight/2,
	}, trackHeight/2, view.Paint{Color: activeColor})
	c.DrawRoundRect(view.Rect{
		Left: thumbX - thumbRadius, Top: centerY - thumbRadius,
		Right: thumbX + thumbRadius, Bottom: centerY + thumbRadius,
	}, thumbRadius, view.Paint{Color: thumbColor})
}

// AccessibilityInfo exposes the numeric value.
func (s *Slider) AccessibilityInfo(*view.View) view.AccessibilityInfo {
	return view.AccessibilityInfo{
		Role:  view.AccessibilityGroup,
		Value: fmt.Sprintf("%g", s.Value()),
	}
}

// OnThemeChanged invalidates colors.
func (s *Slider) OnThemeChanged(v *view.View, _ *view.Theme) {
	if v != nil {
		v.Invalidate()
	}
}

// SaveViewState saves the current value.
func (s *Slider) SaveViewState(_ *view.View, state view.StateWriter) {
	if s != nil && state != nil {
		state.PutFloat("value", s.value)
	}
}

// RestoreViewState restores the value without firing change.
func (s *Slider) RestoreViewState(v *view.View, state view.StateReader) {
	if s == nil || state == nil {
		return
	}
	if value, ok := state.GetFloat("value"); ok {
		s.SetValue(value)
	}
	if v != nil {
		v.Invalidate()
	}
}

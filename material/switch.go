package material

import (
	"time"

	"github.com/chuccp/go-view/view"
)

// Switch is an accessible on/off control with a Material track and thumb.
type Switch struct {
	*view.View

	checked         bool
	onCheckedChange func(bool)
	thumbProgress   float32
	thumbFrom       float32
	thumbTarget     float32
	thumbElapsed    time.Duration
	thumbAnimating  bool
}

// NewSwitch creates an off switch.
func NewSwitch(ctx view.Context, label ...string) *Switch {
	s := &Switch{}
	s.View = view.NewCustomView(ctx, s)
	s.SetClickable(true)
	s.SetFocusable(true)
	s.SetPadding(4, 4, 4, 4)
	s.SetMinimumWidth(60)
	s.SetMinimumHeight(32)
	s.SetRadius(16)
	s.SetAccessibilityRole(view.AccessibilityCheckBox)
	s.SetAccessibilityValue("off")
	if len(label) > 0 {
		s.SetContentDescription(label[0])
	}
	return s
}

// SetChecked changes the state without firing callbacks.
func (s *Switch) SetChecked(checked bool) *Switch {
	if s == nil {
		return nil
	}
	s.setChecked(checked, false)
	return s
}

func (s *Switch) setChecked(checked, notify bool) {
	if s == nil || s.checked == checked {
		return
	}
	s.checked = checked
	target := float32(0)
	if checked {
		target = 1
	}
	s.thumbFrom = s.thumbProgress
	s.thumbTarget = target
	s.thumbElapsed = 0
	s.thumbAnimating = true
	motion := motionOf(s.Theme())
	if motion.Reduced {
		s.FinishFrameAnimation(s.View, view.AnimationFinishReducedMotion)
	} else if !s.StartAnimation() {
		s.FinishFrameAnimation(s.View, view.AnimationFinishDisabled)
	}
	if checked {
		s.SetAccessibilityValue("on")
	} else {
		s.SetAccessibilityValue("off")
	}
	s.Invalidate()
	if notify {
		s.EmitEvent(view.EventChange)
		if s.onCheckedChange != nil {
			s.onCheckedChange(checked)
		}
	}
}

// AdvanceFrame advances the thumb.
func (s *Switch) AdvanceFrame(_ *view.View, frame view.FrameTime) bool {
	if s == nil || !s.thumbAnimating {
		return false
	}
	s.thumbElapsed += frame.Delta
	duration := motionOf(s.Theme()).Medium
	progress := float32(1)
	if duration > 0 {
		progress = float32(s.thumbElapsed) / float32(duration)
	}
	if progress >= 1 {
		s.thumbProgress = s.thumbTarget
		s.thumbAnimating = false
		return false
	}
	progress = easeOutCubicThumb(clamp01(progress))
	s.thumbProgress = s.thumbFrom + (s.thumbTarget-s.thumbFrom)*progress
	return true
}

// FinishFrameAnimation commits the requested thumb position.
func (s *Switch) FinishFrameAnimation(_ *view.View, _ view.AnimationFinishReason) {
	if s == nil {
		return
	}
	s.thumbProgress = s.thumbTarget
	s.thumbAnimating = false
	s.Invalidate()
}

func easeOutCubicThumb(t float32) float32 {
	u := 1 - t
	return 1 - u*u*u
}

// Toggle changes the state and emits change.
func (s *Switch) Toggle() *Switch {
	if s != nil {
		s.setChecked(!s.checked, true)
	}
	return s
}

// IsChecked reports the current state.
func (s *Switch) IsChecked() bool { return s != nil && s.checked }

// OnCheckedChange installs a convenience callback.
func (s *Switch) OnCheckedChange(fn func(bool)) *Switch {
	if s != nil {
		s.onCheckedChange = fn
	}
	return s
}

// HandleClick toggles the switch.
func (s *Switch) HandleClick(*view.View, *view.Event) {
	s.Toggle()
}

// HandleKeyDown toggles with Space or Enter.
func (s *Switch) HandleKeyDown(_ *view.View, e *view.Event) {
	if e == nil || s == nil || !s.IsEnabled() {
		return
	}
	if e.Key == view.KeySpace || e.Key == view.KeyEnter {
		s.Toggle()
		e.PreventDefault()
	}
}

// AccessibilityInfo implements view.AccessibilityProvider.
func (s *Switch) AccessibilityInfo(v *view.View) view.AccessibilityInfo {
	value := "off"
	if s != nil && s.checked {
		value = "on"
	}
	return view.AccessibilityInfo{
		Role:        view.AccessibilityCheckBox,
		Value:       value,
		Checkable:   true,
		Checked:     s != nil && s.checked,
		PressAction: true,
	}
}

// DrawContent draws the track, state layer and thumb.
func (s *Switch) DrawContent(v *view.View, c view.Canvas, bounds view.Rect) {
	if s == nil || v == nil || c == nil || bounds.Width() <= 0 || bounds.Height() <= 0 {
		return
	}
	theme := v.Theme()
	colors := colorsOf(theme)
	opacity := opacitiesOf(theme)
	trackHeight := min(float32(24), bounds.Height())
	top := bounds.Top + (bounds.Height()-trackHeight)/2
	track := view.Rect{
		Left:   bounds.Left,
		Top:    top,
		Right:  bounds.Right,
		Bottom: top + trackHeight,
	}
	radius := trackHeight / 2

	fill := colors.SurfaceContainerHigh
	border := colors.Outline
	thumb := colors.Outline
	if s.checked {
		fill = colors.Primary
		border = colors.Primary
		thumb = colors.OnPrimary
	}
	if !v.IsEnabled() {
		fill = colors.OnSurface.Alpha(0.12)
		border = colors.OnSurface.Alpha(0.12)
		thumb = colors.OnSurface.Alpha(0.38)
	}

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
		c.DrawRoundRect(track, radius+4, view.Paint{
			Color: ifChecked(s.checked, colors.Primary, colors.OnSurface).Alpha(stateOpacity),
		})
	}
	c.DrawRoundRect(track, radius, view.Paint{Color: fill})
	if !s.checked && v.IsEnabled() {
		c.DrawRoundRect(track, radius, view.Paint{Color: border, StrokeWidth: 2})
	}

	thumbRadius := min(float32(10), trackHeight/2-2)
	leftCenter := track.Left + thumbRadius + 2
	rightCenter := track.Right - thumbRadius - 2
	centerX := leftCenter + (rightCenter-leftCenter)*clamp01(s.thumbProgress)
	centerY := (track.Top + track.Bottom) / 2
	c.DrawRoundRect(view.Rect{
		Left:   centerX - thumbRadius,
		Top:    centerY - thumbRadius,
		Right:  centerX + thumbRadius,
		Bottom: centerY + thumbRadius,
	}, thumbRadius, view.Paint{Color: thumb})
}

// OnThemeChanged invalidates the theme-derived colors.
func (s *Switch) OnThemeChanged(v *view.View, _ *view.Theme) {
	if v != nil {
		v.Invalidate()
	}
}

// OnDetachedFromWindow stops an active thumb transition.
func (s *Switch) OnDetachedFromWindow(*view.View) {
	if s != nil {
		s.thumbAnimating = false
	}
}

// SaveViewState saves the checked flag.
func (s *Switch) SaveViewState(_ *view.View, state view.StateWriter) {
	if s != nil && state != nil {
		state.PutBool("checked", s.checked)
	}
}

// RestoreViewState restores the checked flag without firing change.
func (s *Switch) RestoreViewState(v *view.View, state view.StateReader) {
	if s == nil || state == nil {
		return
	}
	if checked, ok := state.GetBool("checked"); ok {
		s.setChecked(checked, false)
	}
	if v != nil {
		v.Invalidate()
	}
}

func ifChecked[T any](checked bool, yes, no T) T {
	if checked {
		return yes
	}
	return no
}

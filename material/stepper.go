package material

import (
	"fmt"
	"math"
	"time"

	"github.com/chuccp/go-view/view"
)

// Stepper edits a bounded numeric value with decrement and increment buttons.
type Stepper struct {
	*view.ViewGroup

	ValueView *view.TextView
	Minus     *view.Button
	Plus      *view.Button

	layout                *view.LinearLayout
	min, max, step, value float32
	onChange              func(float32)
	repeatDirection       int
	repeatActive          bool
	repeatElapsed         time.Duration
}

// NewStepper creates a stepper from 0 to 100 with step 1.
func NewStepper(ctx view.Context) *Stepper {
	s := &Stepper{max: 100, step: 1}
	s.ViewGroup = view.NewCustomViewGroup(ctx, s)
	s.SetFocusable(true)
	s.SetAccessibilityRole(view.AccessibilityGroup)
	s.layout = view.NewLinearLayout(ctx, view.Horizontal)
	s.layout.SetGap(6)
	s.layout.SetGravity(view.GravityCenter)

	s.Minus = NewButton(ctx, "−", Text)
	SetButtonSize(s.Minus, ButtonSmall)
	s.Minus.SetMinimumWidth(36)
	s.Minus.OnClick(func(*view.Event) { s.Decrement() })
	s.Minus.OnLongPress(func(*view.Event) { s.startRepeat(-1) })
	s.Minus.OnMouseUp(func(*view.Event) { s.cancelRepeat() })
	s.Minus.OnMouseLeave(func(*view.Event) { s.cancelRepeat() })

	s.ValueView = view.NewTextView(ctx, "0")
	s.ValueView.SetMinimumWidth(48)
	s.ValueView.SetGravity(view.GravityCenter)
	s.ValueView.SetAccessible(false)

	s.Plus = NewButton(ctx, "+", Text)
	SetButtonSize(s.Plus, ButtonSmall)
	s.Plus.SetMinimumWidth(36)
	s.Plus.OnClick(func(*view.Event) { s.Increment() })
	s.Plus.OnLongPress(func(*view.Event) { s.startRepeat(1) })
	s.Plus.OnMouseUp(func(*view.Event) { s.cancelRepeat() })
	s.Plus.OnMouseLeave(func(*view.Event) { s.cancelRepeat() })

	s.ViewGroup.AddView(s.Minus)
	s.ViewGroup.AddView(s.ValueView)
	s.ViewGroup.AddView(s.Plus)
	s.syncValue()
	return s
}

// MeasureContent implements view.Measurer.
func (s *Stepper) MeasureContent(
	v *view.View,
	c view.Canvas,
	width, height view.MeasureSpec,
) view.Size {
	if s == nil || s.layout == nil {
		return view.Size{}
	}
	return s.layout.MeasureContent(v, c, width, height)
}

// LayoutContent implements view.Layouter.
func (s *Stepper) LayoutContent(v *view.View, bounds view.Rect) {
	if s != nil && s.layout != nil {
		s.layout.LayoutContent(v, bounds)
	}
}

// SetRange changes min, max and step.
func (s *Stepper) SetRange(minimum, maximum, step float32) *Stepper {
	if s == nil || maximum < minimum || step <= 0 {
		return s
	}
	s.min, s.max, s.step = minimum, maximum, step
	s.setValue(s.value, false)
	return s
}

// SetValue changes the value without firing callbacks.
func (s *Stepper) SetValue(value float32) *Stepper {
	if s != nil {
		s.setValue(value, false)
	}
	return s
}

// Value returns the current value.
func (s *Stepper) Value() float32 {
	if s == nil {
		return 0
	}
	return s.value
}

// Increment adds one step.
func (s *Stepper) Increment() *Stepper {
	if s != nil {
		s.setValue(s.value+s.step, true)
	}
	return s
}

// Decrement subtracts one step.
func (s *Stepper) Decrement() *Stepper {
	if s != nil {
		s.setValue(s.value-s.step, true)
	}
	return s
}

// OnChange installs a value callback.
func (s *Stepper) OnChange(fn func(float32)) *Stepper {
	if s != nil {
		s.onChange = fn
	}
	return s
}

func (s *Stepper) setValue(value float32, notify bool) {
	if s == nil {
		return
	}
	value = s.min + float32(math.Round(float64((value-s.min)/s.step)))*s.step
	value = min(max(value, s.min), s.max)
	if value == s.value {
		return
	}
	s.value = value
	s.syncValue()
	if notify {
		s.EmitEvent(view.EventChange)
		if s.onChange != nil {
			s.onChange(value)
		}
	}
}

func (s *Stepper) syncValue() {
	if s == nil || s.ValueView == nil {
		return
	}
	s.ValueView.SetText(fmt.Sprintf("%g", s.value))
	s.SetAccessibilityValue(fmt.Sprintf("%g", s.value))
	if s.Minus != nil {
		s.Minus.SetEnabled(s.value > s.min)
	}
	if s.Plus != nil {
		s.Plus.SetEnabled(s.value < s.max)
	}
}

// HandleKeyDown supports arrows, Home and End on the stepper itself.
func (s *Stepper) HandleKeyDown(_ *view.View, e *view.Event) {
	if s == nil || e == nil {
		return
	}
	switch e.Key {
	case view.KeyUp, view.KeyRight:
		s.Increment()
	case view.KeyDown, view.KeyLeft:
		s.Decrement()
	case view.KeyHome:
		s.setValue(s.min, true)
	case view.KeyEnd:
		s.setValue(s.max, true)
	default:
		return
	}
	e.PreventDefault()
}

func (s *Stepper) startRepeat(direction int) {
	if s == nil || s.repeatActive {
		return
	}
	s.repeatDirection = direction
	s.repeatActive = true
	s.repeatElapsed = 0
	if direction < 0 {
		s.Decrement()
	} else {
		s.Increment()
	}
	if !s.StartAnimation() {
		s.stopRepeat()
	}
}

func (s *Stepper) stopRepeat() {
	if s != nil {
		s.repeatActive = false
		s.repeatDirection = 0
	}
}

func (s *Stepper) cancelRepeat() {
	if s == nil || !s.repeatActive {
		return
	}
	s.stopRepeat()
	s.StopAnimation()
}

// AdvanceFrame repeats long-press stepping without a private frame loop.
func (s *Stepper) AdvanceFrame(_ *view.View, frame view.FrameTime) bool {
	if s == nil || !s.repeatActive {
		return false
	}
	if (s.repeatDirection < 0 && !s.Minus.IsPressed()) ||
		(s.repeatDirection > 0 && !s.Plus.IsPressed()) ||
		(s.repeatDirection < 0 && !s.Minus.IsEnabled()) ||
		(s.repeatDirection > 0 && !s.Plus.IsEnabled()) {
		s.stopRepeat()
		return false
	}
	s.repeatElapsed += frame.Delta
	steps := 0
	for s.repeatElapsed >= 120*time.Millisecond {
		s.repeatElapsed -= 120 * time.Millisecond
		steps++
		if steps >= 8 {
			break
		}
	}
	for i := 0; i < steps && s.repeatActive; i++ {
		if s.repeatDirection < 0 {
			s.Decrement()
		} else {
			s.Increment()
		}
	}
	return s.repeatActive
}

// FinishFrameAnimation stops long-press repetition.
func (s *Stepper) FinishFrameAnimation(_ *view.View, _ view.AnimationFinishReason) {
	s.stopRepeat()
}

// OnDetachedFromWindow stops frame-driven long-press repetition.
func (s *Stepper) OnDetachedFromWindow(*view.View) {
	s.stopRepeat()
}

// SaveViewState saves the numeric value.
func (s *Stepper) SaveViewState(_ *view.View, state view.StateWriter) {
	if s != nil && state != nil {
		state.PutFloat("value", s.value)
	}
}

// RestoreViewState restores the numeric value without firing change.
func (s *Stepper) RestoreViewState(_ *view.View, state view.StateReader) {
	if s == nil || state == nil {
		return
	}
	if value, ok := state.GetFloat("value"); ok {
		s.SetValue(value)
	}
}

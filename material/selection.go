package material

import "github.com/chuccp/go-view/view"

type selectionStyleProvider struct{}

func (selectionStyleProvider) ResolveStateStyle(_ *view.View, theme *view.Theme) *view.StateStyleSet {
	colors := colorsOf(theme)
	style := view.SurfaceStyle{
		Fill:   view.Transparent,
		Text:   colors.OnSurface,
		Radius: shapesOf(theme).S,
	}
	disabled := style
	disabled.Text = colors.OnSurface.Alpha(0.38)
	return &view.StateStyleSet{
		Normal:     style,
		Hover:      style,
		Focused:    style,
		Pressed:    style,
		Disabled:   disabled,
		Layer:      colors.Primary,
		Opacity:    opacitiesOf(theme),
		Transition: motionDuration(theme),
	}
}

// NewCheckBox creates a theme-aware checkbox with a shared Material state
// layer while preserving the built-in toggle and accessibility behavior.
func NewCheckBox(ctx view.Context, text string) *view.CheckBox {
	checkbox := view.NewCheckBox(ctx, text)
	StyleCheckBox(checkbox)
	return checkbox
}

// StyleCheckBox adds Material state feedback to an existing checkbox.
func StyleCheckBox(checkbox *view.CheckBox) *view.CheckBox {
	if checkbox != nil {
		checkbox.SetStateStyleProvider(selectionStyleProvider{})
	}
	return checkbox
}

// NewRadioButton creates a theme-aware radio option.
func NewRadioButton(ctx view.Context, text string) *view.RadioButton {
	radio := view.NewRadioButton(ctx, text)
	StyleRadioButton(radio)
	return radio
}

// StyleRadioButton adds Material state feedback to an existing radio option.
func StyleRadioButton(radio *view.RadioButton) *view.RadioButton {
	if radio != nil {
		radio.SetStateStyleProvider(selectionStyleProvider{})
	}
	return radio
}

// NewRadioGroup creates a theme-aware radio group.
func NewRadioGroup(ctx view.Context, orientation view.Orientation) *view.RadioGroup {
	return view.NewRadioGroup(ctx, orientation)
}

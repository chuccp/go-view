package material

import (
	"sync"

	"github.com/chuccp/go-view/view"
)

// ButtonVariant selects a Material button emphasis level.
type ButtonVariant uint8

const (
	Filled ButtonVariant = iota
	Tonal
	Outlined
	Text
	Elevated
)

// ButtonSize selects the desktop control size.
type ButtonSize uint8

const (
	ButtonSmall ButtonSize = iota
	ButtonMedium
	ButtonLarge
)

type buttonStyleProvider struct {
	variant ButtonVariant
}

type buttonStyleKey struct {
	colors  view.ColorRoles
	shapes  view.ShapeScale
	opacity view.StateOpacities
	motion  view.MotionScale
	variant ButtonVariant
}

var buttonStyleCache sync.Map

func (p *buttonStyleProvider) ResolveStateStyle(_ *view.View, theme *view.Theme) *view.StateStyleSet {
	return buttonStates(theme, p.variant)
}

// NewButton creates a Material button backed by view.Button.
func NewButton(ctx view.Context, text string, variants ...ButtonVariant) *view.Button {
	variant := Filled
	if len(variants) > 0 {
		variant = variants[0]
	}
	button := view.NewButton(ctx, text)
	StyleButton(button, variant)
	SetButtonSize(button, ButtonMedium)
	return button
}

// StyleButton applies a button recipe without replacing the existing widget.
func StyleButton(button *view.Button, variant ButtonVariant) *view.Button {
	if button == nil {
		return nil
	}
	button.SetStateStyleProvider(&buttonStyleProvider{variant: variant})
	return button
}

// SetButtonSize applies desktop padding and minimum height for size.
func SetButtonSize(button *view.Button, size ButtonSize) *view.Button {
	if button == nil {
		return nil
	}
	switch size {
	case ButtonSmall:
		button.SetPadding(12, 6, 12, 6)
		button.SetMinimumHeight(32)
		button.SetTextSize(12)
	case ButtonLarge:
		button.SetPadding(24, 12, 24, 12)
		button.SetMinimumHeight(48)
		button.SetTextSize(16)
	default:
		button.SetPadding(20, 8, 20, 8)
		button.SetMinimumHeight(40)
		button.SetTextSize(14)
	}
	return button
}

func buttonStates(theme *view.Theme, variant ButtonVariant) *view.StateStyleSet {
	colors := colorsOf(theme)
	shapes := shapesOf(theme)
	opacity := opacitiesOf(theme)
	motion := motionOf(theme)
	cacheKey := buttonStyleKey{
		colors: colors, shapes: shapes, opacity: opacity,
		motion: motion, variant: variant,
	}
	if cached, ok := buttonStyleCache.Load(cacheKey); ok {
		return cached.(*view.StateStyleSet)
	}

	var fill, text, border, layer view.Color
	borderWidth := float32(0)
	elevation := float32(0)
	switch variant {
	case Tonal:
		fill = colors.SecondaryContainer
		text = colors.OnSecondaryContainer
		layer = colors.OnSecondaryContainer
	case Outlined:
		fill = view.Transparent
		text = colors.Primary
		border = colors.Outline
		layer = colors.Primary
		borderWidth = 1
	case Text:
		fill = view.Transparent
		text = colors.Primary
		layer = colors.Primary
	case Elevated:
		fill = colors.SurfaceContainerLow
		text = colors.Primary
		layer = colors.Primary
		elevation = 1
	default:
		fill = colors.Primary
		text = colors.OnPrimary
		layer = colors.OnPrimary
	}

	normal := view.SurfaceStyle{
		Fill:        fill,
		Text:        text,
		Border:      border,
		BorderWidth: borderWidth,
		Radius:      shapes.Full,
		Elevation:   elevation,
	}
	hover := normal
	pressed := normal
	focused := normal
	if variant == Outlined {
		hover.Border = colors.Primary
		pressed.Border = colors.Primary
		focused.Border = colors.Primary
	}
	disabled := view.SurfaceStyle{
		Fill:        colors.OnSurface.Alpha(0.12),
		Text:        colors.OnSurface.Alpha(0.38),
		Border:      colors.Outline.Alpha(0.12),
		BorderWidth: borderWidth,
		Radius:      shapes.Full,
	}
	transition := motion.Short
	ripple := true
	if motion.Reduced {
		transition = 0
		ripple = false
	}
	style := &view.StateStyleSet{
		Normal:     normal,
		Hover:      hover,
		Focused:    focused,
		Pressed:    pressed,
		Disabled:   disabled,
		Layer:      layer,
		Opacity:    opacity,
		Transition: transition,
		Ripple:     ripple,
	}
	actual, _ := buttonStyleCache.LoadOrStore(cacheKey, style)
	return actual.(*view.StateStyleSet)
}

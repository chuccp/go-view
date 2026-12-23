package material

import "github.com/chuccp/go-view/view"

// CardVariant selects a card surface treatment.
type CardVariant uint8

const (
	CardElevated CardVariant = iota
	CardFilled
	CardOutlined
)

// Card is a padded Material surface backed by FrameLayout.
type Card struct {
	*view.ViewGroup
	Variant   CardVariant
	Elevation float32
	frame     *view.FrameLayout
}

type cardStyleProvider struct {
	variant   CardVariant
	elevation float32
}

// NewCard creates a Material card.
func NewCard(ctx view.Context, variants ...CardVariant) *Card {
	variant := CardElevated
	if len(variants) > 0 {
		variant = variants[0]
	}
	card := &Card{Variant: variant}
	card.ViewGroup = view.NewCustomViewGroup(ctx, card)
	card.frame = view.NewFrameLayout(ctx)
	card.SetPadding(16, 16, 16, 16)
	elevation := float32(0)
	if variant == CardElevated {
		elevation = 1
	}
	card.Elevation = elevation
	card.SetStateStyleProvider(&cardStyleProvider{variant: variant, elevation: elevation})
	return card
}

// MeasureContent implements view.Measurer.
func (c *Card) MeasureContent(
	v *view.View,
	canvas view.Canvas,
	width, height view.MeasureSpec,
) view.Size {
	if c == nil || c.frame == nil {
		return view.Size{}
	}
	return c.frame.MeasureContent(v, canvas, width, height)
}

// LayoutContent implements view.Layouter.
func (c *Card) LayoutContent(v *view.View, bounds view.Rect) {
	if c != nil && c.frame != nil {
		c.frame.LayoutContent(v, bounds)
	}
}

// XMLContainer implements view.XMLViewContainer.
func (c *Card) XMLContainer() *view.ViewGroup {
	if c == nil {
		return nil
	}
	return c.ViewGroup
}

func (p *cardStyleProvider) ResolveStateStyle(_ *view.View, theme *view.Theme) *view.StateStyleSet {
	colors := colorsOf(theme)
	shapes := shapesOf(theme)
	style := view.SurfaceStyle{
		Fill:   colors.SurfaceContainerLow,
		Text:   colors.OnSurface,
		Radius: shapes.L,
	}
	switch p.variant {
	case CardFilled:
		style.Fill = colors.SurfaceContainerHigh
	case CardOutlined:
		style.Fill = colors.Surface
		style.Border = colors.OutlineVariant
		style.BorderWidth = 1
	default:
		style.Elevation = p.elevation
	}
	return &view.StateStyleSet{
		Normal:   style,
		Hover:    style,
		Focused:  style,
		Pressed:  style,
		Disabled: style,
		Layer:    colors.Primary,
		Opacity:  opacitiesOf(theme),
	}
}

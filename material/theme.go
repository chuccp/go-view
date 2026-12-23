// Package material provides a Material-inspired visual system for go-view.
//
// Material owns semantic tokens and component recipes. Widget behavior,
// focus, input, layout and state restoration remain in the view package.
package material

import (
	"time"

	"github.com/chuccp/go-view/view"
)

// Light returns the light Material color scheme as a view theme.
func Light() *view.Theme {
	return newTheme(false)
}

// Dark returns the dark Material color scheme as a view theme.
func Dark() *view.Theme {
	return newTheme(true)
}

// SetMotionEnabled turns state transitions and ripple on or off for theme.
func SetMotionEnabled(theme *view.Theme, enabled bool) *view.Theme {
	if theme != nil {
		theme.Motion.Reduced = !enabled
	}
	return theme
}

func newTheme(dark bool) *view.Theme {
	colors := lightColors()
	if dark {
		colors = darkColors()
	}
	return newThemeWithColors(colors, dark)
}

func newThemeWithColors(colors view.ColorRoles, dark bool) *view.Theme {
	shapes := view.ShapeScale{
		None: 0,
		XS:   4,
		S:    8,
		M:    12,
		L:    16,
		XL:   28,
		Full: 999,
	}
	typography := view.TypeScale{
		LabelLarge:    view.TypeRole{Size: 14, LineHeight: 20, Bold: true},
		BodyMedium:    view.TypeRole{Size: 14, LineHeight: 20},
		BodyLarge:     view.TypeRole{Size: 16, LineHeight: 24},
		TitleMedium:   view.TypeRole{Size: 16, LineHeight: 24, Bold: true},
		TitleLarge:    view.TypeRole{Size: 22, LineHeight: 28, Bold: true},
		HeadlineSmall: view.TypeRole{Size: 24, LineHeight: 32, Bold: true},
	}
	return &view.Theme{
		Dark:            dark,
		Background:      colors.Surface,
		Surface:         colors.SurfaceContainerLow,
		SurfaceHover:    colors.SurfaceContainer,
		SurfacePressed:  colors.SurfaceContainerHigh,
		Border:          colors.OutlineVariant,
		Text:            colors.OnSurface,
		TextMuted:       colors.OnSurfaceVariant,
		Accent:          colors.Primary,
		AccentHover:     colors.Primary,
		AccentPressed:   colors.Primary,
		AccentText:      colors.OnPrimary,
		Focus:           colors.Primary.Alpha(0.72),
		Colors:          colors,
		Type:            typography,
		Shapes:          shapes,
		Motion:          view.MotionScale{Short: 100 * time.Millisecond, Medium: 200 * time.Millisecond, Long: 300 * time.Millisecond},
		Opacity:         view.StateOpacities{Hover: 0.08, Focus: 0.10, Pressed: 0.12, Dragged: 0.16},
		FocusRingWidth:  2,
		FocusRingOffset: 2,
		Radius:          shapes.S,
		Spacing:         4,
		FontSize:        14,
	}
}

func lightColors() view.ColorRoles {
	return view.ColorRoles{
		Primary:              view.Hex("#6750a4"),
		OnPrimary:            view.Hex("#ffffff"),
		PrimaryContainer:     view.Hex("#eadDFf"),
		OnPrimaryContainer:   view.Hex("#21005d"),
		Secondary:            view.Hex("#625b71"),
		OnSecondary:          view.Hex("#ffffff"),
		SecondaryContainer:   view.Hex("#e8def8"),
		OnSecondaryContainer: view.Hex("#1d192b"),
		Error:                view.Hex("#b3261e"),
		OnError:              view.Hex("#ffffff"),
		ErrorContainer:       view.Hex("#f9dedc"),
		OnErrorContainer:     view.Hex("#410e0b"),
		Surface:              view.Hex("#fef7ff"),
		OnSurface:            view.Hex("#1d1b20"),
		SurfaceVariant:       view.Hex("#e7e0ec"),
		OnSurfaceVariant:     view.Hex("#49454f"),
		SurfaceContainerLow:  view.Hex("#f7f2fa"),
		SurfaceContainer:     view.Hex("#f3edf7"),
		SurfaceContainerHigh: view.Hex("#ece6f0"),
		InverseSurface:       view.Hex("#322f35"),
		OnInverseSurface:     view.Hex("#f5eff7"),
		Outline:              view.Hex("#79747e"),
		OutlineVariant:       view.Hex("#cac4d0"),
		Scrim:                view.RGBA(0, 0, 0, 0.32),
	}
}

func darkColors() view.ColorRoles {
	return view.ColorRoles{
		Primary:              view.Hex("#d0bcff"),
		OnPrimary:            view.Hex("#381e72"),
		PrimaryContainer:     view.Hex("#4f378b"),
		OnPrimaryContainer:   view.Hex("#eadDFf"),
		Secondary:            view.Hex("#ccc2dc"),
		OnSecondary:          view.Hex("#332d41"),
		SecondaryContainer:   view.Hex("#4a4458"),
		OnSecondaryContainer: view.Hex("#e8def8"),
		Error:                view.Hex("#f2b8b5"),
		OnError:              view.Hex("#601410"),
		ErrorContainer:       view.Hex("#8c1d18"),
		OnErrorContainer:     view.Hex("#f9dedc"),
		Surface:              view.Hex("#141218"),
		OnSurface:            view.Hex("#e6e0e9"),
		SurfaceVariant:       view.Hex("#49454f"),
		OnSurfaceVariant:     view.Hex("#cac4d0"),
		SurfaceContainerLow:  view.Hex("#1d1b20"),
		SurfaceContainer:     view.Hex("#211f26"),
		SurfaceContainerHigh: view.Hex("#2b2930"),
		InverseSurface:       view.Hex("#e6e0e9"),
		OnInverseSurface:     view.Hex("#322f35"),
		Outline:              view.Hex("#938f99"),
		OutlineVariant:       view.Hex("#49454f"),
		Scrim:                view.RGBA(0, 0, 0, 0.5),
	}
}

func colorsOf(theme *view.Theme) view.ColorRoles {
	if theme == nil {
		return lightColors()
	}
	colors := theme.Colors
	if colors.Primary.A == 0 {
		colors.Primary = theme.Accent
	}
	if colors.OnPrimary.A == 0 {
		colors.OnPrimary = theme.AccentText
	}
	if colors.PrimaryContainer.A == 0 {
		colors.PrimaryContainer = theme.Surface
	}
	if colors.OnPrimaryContainer.A == 0 {
		colors.OnPrimaryContainer = theme.Text
	}
	if colors.Secondary.A == 0 {
		colors.Secondary = theme.Accent
	}
	if colors.OnSecondary.A == 0 {
		colors.OnSecondary = theme.AccentText
	}
	if colors.SecondaryContainer.A == 0 {
		colors.SecondaryContainer = theme.Surface
	}
	if colors.OnSecondaryContainer.A == 0 {
		colors.OnSecondaryContainer = theme.Text
	}
	if colors.Error.A == 0 {
		colors.Error = view.RGB(220, 38, 38)
	}
	if colors.OnError.A == 0 {
		colors.OnError = view.RGB(255, 255, 255)
	}
	if colors.Surface.A == 0 {
		colors.Surface = theme.Background
	}
	if colors.OnSurface.A == 0 {
		colors.OnSurface = theme.Text
	}
	if colors.SurfaceVariant.A == 0 {
		colors.SurfaceVariant = theme.Surface
	}
	if colors.OnSurfaceVariant.A == 0 {
		colors.OnSurfaceVariant = theme.TextMuted
	}
	if colors.SurfaceContainerLow.A == 0 {
		colors.SurfaceContainerLow = theme.Surface
	}
	if colors.SurfaceContainer.A == 0 {
		colors.SurfaceContainer = theme.Surface
	}
	if colors.SurfaceContainerHigh.A == 0 {
		colors.SurfaceContainerHigh = theme.SurfaceHover
	}
	if colors.InverseSurface.A == 0 {
		colors.InverseSurface = theme.Text
	}
	if colors.OnInverseSurface.A == 0 {
		colors.OnInverseSurface = theme.Background
	}
	if colors.Outline.A == 0 {
		colors.Outline = theme.Border
	}
	if colors.OutlineVariant.A == 0 {
		colors.OutlineVariant = theme.Border
	}
	return colors
}

func typeOf(theme *view.Theme) view.TypeScale {
	if theme == nil || theme.Type.LabelLarge.Size <= 0 {
		return Light().Type
	}
	return theme.Type
}

func shapesOf(theme *view.Theme) view.ShapeScale {
	if theme == nil || theme.Shapes.Full <= 0 {
		return Light().Shapes
	}
	return theme.Shapes
}

func motionOf(theme *view.Theme) view.MotionScale {
	if theme == nil || theme.Motion.Short <= 0 {
		return Light().Motion
	}
	return theme.Motion
}

func opacitiesOf(theme *view.Theme) view.StateOpacities {
	if theme == nil || theme.Opacity.Pressed <= 0 {
		return Light().Opacity
	}
	return theme.Opacity
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

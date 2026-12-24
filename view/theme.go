package view

import "time"

// textColorRole is an internal role used by themed widgets when no explicit
// text color has been set.
type textColorRole uint8

const (
	textColorInherit textColorRole = iota
	textColorTheme
	textColorAccent
)

// ColorRoles contains semantic colors shared by visual design systems.
// Components should use roles instead of hard-coded palette values.
type ColorRoles struct {
	Primary              Color
	OnPrimary            Color
	PrimaryContainer     Color
	OnPrimaryContainer   Color
	Secondary            Color
	OnSecondary          Color
	SecondaryContainer   Color
	OnSecondaryContainer Color
	Error                Color
	OnError              Color
	ErrorContainer       Color
	OnErrorContainer     Color
	Surface              Color
	OnSurface            Color
	SurfaceVariant       Color
	OnSurfaceVariant     Color
	SurfaceContainerLow  Color
	SurfaceContainer     Color
	SurfaceContainerHigh Color
	InverseSurface       Color
	OnInverseSurface     Color
	Outline              Color
	OutlineVariant       Color
	Scrim                Color
}

// TypeRole describes one reusable typography role.
type TypeRole struct {
	Size       float32
	LineHeight float32
	Bold       bool
}

// TypeScale contains the typography roles used by built-in and Material
// components.
type TypeScale struct {
	LabelLarge    TypeRole
	BodyMedium    TypeRole
	BodyLarge     TypeRole
	TitleMedium   TypeRole
	TitleLarge    TypeRole
	HeadlineSmall TypeRole
}

// ShapeScale contains reusable corner radii in DIPs.
type ShapeScale struct {
	None float32
	XS   float32
	S    float32
	M    float32
	L    float32
	XL   float32
	Full float32
}

// MotionScale contains semantic transition durations. Durations describe
// interpolation length only; they must be advanced by display frames.
type MotionScale struct {
	Short   time.Duration
	Medium  time.Duration
	Long    time.Duration
	Reduced bool
}

// StateOpacities contains interaction-layer opacity values.
type StateOpacities struct {
	Hover   float32
	Focus   float32
	Pressed float32
	Dragged float32
}

// Theme holds the colors and metrics built-in widgets use.
type Theme struct {
	Dark bool

	Background     Color
	Surface        Color
	SurfaceHover   Color
	SurfacePressed Color
	Border         Color
	Text           Color
	TextMuted      Color
	Accent         Color
	AccentHover    Color
	AccentPressed  Color
	AccentText     Color
	Focus          Color

	Colors  ColorRoles
	Type    TypeScale
	Shapes  ShapeScale
	Motion  MotionScale
	Opacity StateOpacities

	FocusRingWidth  float32
	FocusRingOffset float32
	Radius          float32
	Spacing         float32
	FontSize        float32
	// FontFamily supplies the renderer-wide default family for text that has
	// no explicit family in its ancestor chain. Comma-separated fallbacks are
	// supported, for example "Microsoft YaHei, Segoe UI".
	FontFamily string
}

func (t *Theme) radius() float32 {
	if t != nil && t.Radius > 0 {
		return t.Radius
	}
	return 6
}

func (t *Theme) spacing() float32 {
	if t != nil && t.Spacing > 0 {
		return t.Spacing
	}
	return 4
}

func (t *Theme) fontSize() float32 {
	if t != nil && t.FontSize > 0 {
		return t.FontSize
	}
	return 14
}

func (t *Theme) text() Color {
	if t != nil && t.Text.A != 0 {
		return t.Text
	}
	return RGB(24, 24, 27)
}

func (t *Theme) resolvedColors() ColorRoles {
	if t == nil {
		t = LightTheme()
	}
	colors := t.Colors
	if colors.Primary.A == 0 {
		colors.Primary = t.Accent
	}
	if colors.OnPrimary.A == 0 {
		colors.OnPrimary = t.AccentText
	}
	if colors.Secondary.A == 0 {
		colors.Secondary = t.Accent
	}
	if colors.OnSecondary.A == 0 {
		colors.OnSecondary = t.AccentText
	}
	if colors.Error.A == 0 {
		colors.Error = RGB(220, 38, 38)
	}
	if colors.OnError.A == 0 {
		colors.OnError = RGB(255, 255, 255)
	}
	if colors.Surface.A == 0 {
		colors.Surface = t.Background
	}
	if colors.OnSurface.A == 0 {
		colors.OnSurface = t.Text
	}
	if colors.SurfaceVariant.A == 0 {
		colors.SurfaceVariant = t.Surface
	}
	if colors.OnSurfaceVariant.A == 0 {
		colors.OnSurfaceVariant = t.TextMuted
	}
	if colors.SurfaceContainerLow.A == 0 {
		colors.SurfaceContainerLow = t.Surface
	}
	if colors.SurfaceContainer.A == 0 {
		colors.SurfaceContainer = t.Surface
	}
	if colors.SurfaceContainerHigh.A == 0 {
		colors.SurfaceContainerHigh = t.SurfaceHover
	}
	if colors.InverseSurface.A == 0 {
		colors.InverseSurface = t.Text
	}
	if colors.OnInverseSurface.A == 0 {
		colors.OnInverseSurface = t.Background
	}
	if colors.Outline.A == 0 {
		colors.Outline = t.Border
	}
	if colors.OutlineVariant.A == 0 {
		colors.OutlineVariant = t.Border
	}
	if colors.Scrim.A == 0 {
		colors.Scrim = RGBA(0, 0, 0, 0.45)
	}
	return colors
}

func (t *Theme) resolvedShapes() ShapeScale {
	if t == nil || t.Shapes.Full <= 0 {
		return defaultShapeScale(t.radius())
	}
	return t.Shapes
}

func defaultTypeScale() TypeScale {
	return TypeScale{
		LabelLarge:    TypeRole{Size: 14, LineHeight: 20, Bold: true},
		BodyMedium:    TypeRole{Size: 14, LineHeight: 20},
		BodyLarge:     TypeRole{Size: 16, LineHeight: 24},
		TitleMedium:   TypeRole{Size: 16, LineHeight: 24, Bold: true},
		TitleLarge:    TypeRole{Size: 22, LineHeight: 28, Bold: true},
		HeadlineSmall: TypeRole{Size: 24, LineHeight: 32, Bold: true},
	}
}

func defaultShapeScale(radius float32) ShapeScale {
	return ShapeScale{
		None: 0,
		XS:   4,
		S:    8,
		M:    radius,
		L:    16,
		XL:   28,
		Full: 999,
	}
}

func defaultMotionScale() MotionScale {
	return MotionScale{
		Short:  100 * time.Millisecond,
		Medium: 200 * time.Millisecond,
		Long:   300 * time.Millisecond,
	}
}

func defaultStateOpacities() StateOpacities {
	return StateOpacities{
		Hover:   0.08,
		Focus:   0.10,
		Pressed: 0.12,
		Dragged: 0.16,
	}
}

func legacyColorRoles(
	background, surface, border, text, muted, accent, accentText Color,
) ColorRoles {
	return ColorRoles{
		Primary:              accent,
		OnPrimary:            accentText,
		PrimaryContainer:     surface,
		OnPrimaryContainer:   text,
		Secondary:            accent,
		OnSecondary:          accentText,
		SecondaryContainer:   surface,
		OnSecondaryContainer: text,
		Error:                RGB(220, 38, 38),
		OnError:              RGB(255, 255, 255),
		ErrorContainer:       RGB(254, 226, 226),
		OnErrorContainer:     RGB(127, 29, 29),
		Surface:              background,
		OnSurface:            text,
		SurfaceVariant:       surface,
		OnSurfaceVariant:     muted,
		SurfaceContainerLow:  background,
		SurfaceContainer:     surface,
		SurfaceContainerHigh: surface,
		InverseSurface:       text,
		OnInverseSurface:     background,
		Outline:              border,
		OutlineVariant:       border,
		Scrim:                RGB(0, 0, 0),
	}
}

// LightTheme returns the default light theme.
func LightTheme() *Theme {
	background := Hex("#ffffff")
	surface := Hex("#f4f4f5")
	border := Hex("#d9d9de")
	text := Hex("#18181b")
	muted := Hex("#71717a")
	accent := Hex("#2563eb")
	accentText := Hex("#ffffff")
	return &Theme{
		Background:      background,
		Surface:         surface,
		SurfaceHover:    Hex("#e9e9ec"),
		SurfacePressed:  Hex("#dddde1"),
		Border:          border,
		Text:            text,
		TextMuted:       muted,
		Accent:          accent,
		AccentHover:     Hex("#1d4ed8"),
		AccentPressed:   Hex("#1e40af"),
		AccentText:      accentText,
		Focus:           RGBA(37, 99, 235, 0.55),
		Colors:          legacyColorRoles(background, surface, border, text, muted, accent, accentText),
		Type:            defaultTypeScale(),
		Shapes:          defaultShapeScale(6),
		Motion:          defaultMotionScale(),
		Opacity:         defaultStateOpacities(),
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		Radius:          6,
		Spacing:         4,
		FontSize:        14,
	}
}

// DarkTheme returns the default dark theme.
func DarkTheme() *Theme {
	background := Hex("#18181b")
	surface := Hex("#27272a")
	border := Hex("#3f3f46")
	text := Hex("#f4f4f5")
	muted := Hex("#a1a1aa")
	accent := Hex("#3b82f6")
	accentText := Hex("#ffffff")
	return &Theme{
		Dark:            true,
		Background:      background,
		Surface:         surface,
		SurfaceHover:    Hex("#323236"),
		SurfacePressed:  Hex("#3c3c41"),
		Border:          border,
		Text:            text,
		TextMuted:       muted,
		Accent:          accent,
		AccentHover:     Hex("#60a5fa"),
		AccentPressed:   Hex("#2563eb"),
		AccentText:      accentText,
		Focus:           RGBA(96, 165, 250, 0.6),
		Colors:          legacyColorRoles(background, surface, border, text, muted, accent, accentText),
		Type:            defaultTypeScale(),
		Shapes:          defaultShapeScale(6),
		Motion:          defaultMotionScale(),
		Opacity:         defaultStateOpacities(),
		FocusRingWidth:  2,
		FocusRingOffset: 1,
		Radius:          6,
		Spacing:         4,
		FontSize:        14,
	}
}

package view

// Button is a themed, clickable TextView.
type Button struct {
	*TextView
	primary  bool
	icon     *SVG
	iconSize float32
}

// NewButton creates a button with the theme's surface style.
func NewButton(ctx Context, text ...string) *Button {
	return newButton(ctx, false, text...)
}

// NewPrimaryButton creates a button in the theme's accent color.
func NewPrimaryButton(ctx Context, text ...string) *Button {
	return newButton(ctx, true, text...)
}

func newButton(ctx Context, primary bool, text ...string) *Button {
	b := &Button{TextView: NewTextView(ctx, text...), primary: primary}
	// Bind the outer Button as the view's widget so FindWidget[Button] works;
	// TextView's measure/draw methods are promoted to *Button.
	b.View.content = b
	b.View.tag = "Button"
	if primary {
		b.View.tag = "PrimaryButton"
	}
	b.SetClickable(true)
	b.SetFocusable(true)
	b.SetCursor(CursorPointer)
	b.textAlign = Center
	b.SetPadding(12, 6, 12, 6)
	b.hasFaces = true
	if primary {
		b.textRole = textColorAccent
	} else {
		b.textRole = textColorTheme
	}
	t := themeOf(ctx)
	b.applyTheme(t)
	return b
}

// OnThemeChanged re-applies theme-derived colors and metrics.
func (b *Button) OnThemeChanged(_ *View, theme *Theme) {
	b.applyTheme(theme)
}

func (b *Button) applyTheme(t *Theme) {
	if b == nil {
		return
	}
	if t == nil {
		t = LightTheme()
	}
	if b.hasFaces {
		if b.primary {
			b.faces = [3]Color{t.Accent, t.AccentHover, t.AccentPressed}
		} else {
			b.faces = [3]Color{t.Surface, t.SurfaceHover, t.SurfacePressed}
		}
	}
	if b.primary {
		if !b.borderSet {
			b.borderWidth = 0
			b.borderColor = Color{}
		}
	} else if !b.borderSet {
		b.borderWidth = 1
		b.borderColor = t.Border
	}
	if !b.radiusSet {
		b.radius = t.radius()
	}
	if !b.minHeightSet {
		b.minHeight = t.spacing()*8 + 4
	}
	if b.textColor.A == 0 {
		if b.primary {
			b.textRole = textColorAccent
		} else {
			b.textRole = textColorTheme
		}
	}
	b.RequestLayout()
	b.Invalidate()
}

// SetIcon adds an SVG icon to the button. A button with no text renders as an
// icon button; with text, the icon is placed before the label.
func (b *Button) SetIcon(icon *SVG, size ...float32) *Button {
	if b == nil {
		return nil
	}
	b.icon = icon
	b.iconSize = 20
	if len(size) > 0 && size[0] > 0 {
		b.iconSize = size[0]
	}
	b.RequestLayout()
	b.Invalidate()
	return b
}

// ClearIcon removes a button icon.
func (b *Button) ClearIcon() *Button {
	if b != nil {
		b.icon = nil
		b.iconSize = 0
		b.RequestLayout()
		b.Invalidate()
	}
	return b
}

// MeasureContent includes the icon before the text.
func (b *Button) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	size := b.TextView.MeasureContent(v, c, width, height)
	if b.icon == nil {
		return size
	}
	icon := b.iconSize
	if icon <= 0 {
		icon = 20
	}
	if b.GetText() == "" {
		size.Width = icon
		size.Height = max(size.Height, icon)
	} else {
		size.Width += icon + 8
		size.Height = max(size.Height, icon)
	}
	return size
}

// DrawContent draws the optional icon and the text label.
func (b *Button) DrawContent(v *View, c Canvas, bounds Rect) {
	if b.icon == nil {
		b.TextView.DrawContent(v, c, bounds)
		return
	}
	icon := b.iconSize
	if icon <= 0 {
		icon = 20
	}
	x := bounds.Left + (bounds.Width()-icon)/2
	if b.GetText() != "" {
		x = bounds.Left
	}
	y := bounds.Top + (bounds.Height()-icon)/2
	b.icon.Draw(c, Rect{Left: x, Top: y, Right: x + icon, Bottom: y + icon}, v.resolvedTextColor(), v.Density())
	if b.GetText() != "" {
		textBounds := bounds
		textBounds.Left += icon + 8
		b.TextView.DrawContent(v, c, textBounds)
	}
}

package view

// WindowButtonState is the presentation state the maximize control draws.
type WindowButtonState uint8

const (
	// WindowButtonNormal draws a maximize glyph.
	WindowButtonNormal WindowButtonState = iota
	// WindowButtonMaximized draws a restore glyph.
	WindowButtonMaximized
)

// WindowControlsHost is implemented by a WindowHost that can drive native
// window buttons.
type WindowControlsHost interface {
	MinimizeWindow()
	ToggleWindowMaximize()
	CloseWindow()
	WindowButtonState() WindowButtonState
}

// WindowControlKind identifies one caption button.
type WindowControlKind uint8

const (
	WindowControlMinimize WindowControlKind = iota
	WindowControlMaximize
	WindowControlClose
)

// WindowControls is a horizontal strip of custom minimize, maximize/restore
// and close buttons for a hidden or frameless title bar.
type WindowControls struct {
	*LinearLayout
	host     WindowControlsHost
	minimize *WindowControlButton
	maximize *WindowControlButton
	close    *WindowControlButton
}

// NewWindowControls creates the standard three-button caption strip. Buttons
// do nothing when the context has no WindowHost.
func NewWindowControls(ctx Context) *WindowControls {
	controls := &WindowControls{LinearLayout: NewLinearLayout(ctx, Horizontal)}
	controls.host = windowControlsHostOf(ctx)
	controls.minimize = newWindowControlButton(ctx, WindowControlMinimize, controls.host)
	controls.maximize = newWindowControlButton(ctx, WindowControlMaximize, controls.host)
	controls.close = newWindowControlButton(ctx, WindowControlClose, controls.host)
	controls.AddView(controls.minimize.View, LayoutParams{Width: 46, Height: 32})
	controls.AddView(controls.maximize.View, LayoutParams{Width: 46, Height: 32})
	controls.AddView(controls.close.View, LayoutParams{Width: 46, Height: 32})
	setWindowControlLabel(controls.minimize, "Minimize")
	setWindowControlLabel(controls.maximize, "Maximize")
	setWindowControlLabel(controls.close, "Close")
	return controls
}

// SetButtonSize changes the size of every caption button in DIPs.
func (c *WindowControls) SetButtonSize(width, height float32) *WindowControls {
	if c == nil || width <= 0 || height <= 0 {
		return c
	}
	for _, button := range []*WindowControlButton{c.minimize, c.maximize, c.close} {
		button.View.lp.Width = width
		button.View.lp.Height = height
	}
	c.RequestLayout()
	return c
}

// SetButtons controls which caption buttons are visible.
func (c *WindowControls) SetButtons(minimize, maximize, close bool) *WindowControls {
	if c == nil {
		return c
	}
	apply := func(button *WindowControlButton, visible bool) {
		if button == nil {
			return
		}
		if visible {
			button.SetVisibility(Visible)
		} else {
			button.SetVisibility(Gone)
		}
	}
	apply(c.minimize, minimize)
	apply(c.maximize, maximize)
	apply(c.close, close)
	c.RequestLayout()
	return c
}

// SetLabels changes the tooltip text of the three buttons.
func (c *WindowControls) SetLabels(minimize, maximize, close string) *WindowControls {
	if c == nil {
		return c
	}
	setWindowControlLabel(c.minimize, minimize)
	setWindowControlLabel(c.maximize, maximize)
	setWindowControlLabel(c.close, close)
	return c
}

func setWindowControlLabel(button *WindowControlButton, text string) {
	if button == nil {
		return
	}
	button.SetTooltip(text)
	button.SetContentDescription(text)
}

// WindowControlButton is one caption button. It is exposed for tests and for
// applications that want to show or style a single control.
type WindowControlButton struct {
	*View
	kind    WindowControlKind
	host    WindowControlsHost
	hovered bool
	pressed bool
}

func newWindowControlButton(ctx Context, kind WindowControlKind, host WindowControlsHost) *WindowControlButton {
	button := &WindowControlButton{kind: kind, host: host}
	button.View = NewCustomView(ctx, button)
	button.SetClickable(true)
	button.SetFocusable(true)
	button.SetAccessibilityRole(AccessibilityButton)
	return button
}

// MeasureContent reports the requested caption size when no exact parent
// constraint is supplied.
func (b *WindowControlButton) MeasureContent(v *View, _ Canvas, _, _ MeasureSpec) Size {
	if v != nil && v.lp.Width > 0 && v.lp.Height > 0 {
		return Size{Width: v.lp.Width, Height: v.lp.Height}
	}
	return Size{Width: 46, Height: 32}
}

// DrawContent paints the hover/pressed background and the glyph.
func (b *WindowControlButton) DrawContent(v *View, c Canvas, bounds Rect) {
	if b == nil || v == nil || c == nil {
		return
	}
	theme := v.Theme()
	alpha := v.effectiveAlpha()
	background := Transparent
	foreground := theme.Text.Alpha(alpha)
	if b.kind == WindowControlClose && (b.hovered || b.pressed) {
		background = Hex("#c42b1c").Alpha(alpha)
		if b.pressed {
			background = Hex("#a01a0f").Alpha(alpha)
		}
		foreground = Hex("#ffffff").Alpha(alpha)
	} else if b.pressed {
		background = theme.SurfacePressed.Alpha(alpha)
	} else if b.hovered {
		background = theme.SurfaceHover.Alpha(alpha)
	}
	if background.A != 0 {
		c.DrawRect(Rect{Right: bounds.Width(), Bottom: bounds.Height()}, Paint{Color: background})
	}

	cx := bounds.Width() / 2
	cy := bounds.Height() / 2
	switch b.kind {
	case WindowControlMinimize:
		strokeLine(c, cx-5, cy, cx+5, cy, 1, foreground)
	case WindowControlMaximize:
		if b.host != nil && b.host.WindowButtonState() == WindowButtonMaximized {
			strokeOutline(c, Rect{Left: cx - 3, Top: cy - 5, Right: cx + 5, Bottom: cy + 3}, 1, foreground)
			strokeOutline(c, Rect{Left: cx - 5, Top: cy - 3, Right: cx + 3, Bottom: cy + 5}, 1, foreground)
		} else {
			strokeOutline(c, Rect{Left: cx - 5, Top: cy - 5, Right: cx + 5, Bottom: cy + 5}, 1, foreground)
		}
	case WindowControlClose:
		strokeLine(c, cx-4, cy-4, cx+4, cy+4, 1.2, foreground)
		strokeLine(c, cx+4, cy-4, cx-4, cy+4, 1.2, foreground)
	}
}

// HandleMouseEnter marks the button hovered.
func (b *WindowControlButton) HandleMouseEnter(v *View, _ *Event) {
	if b != nil {
		b.hovered = true
		v.Invalidate()
	}
}

// HandleMouseLeave clears hover and press state.
func (b *WindowControlButton) HandleMouseLeave(v *View, _ *Event) {
	if b != nil {
		b.hovered = false
		b.pressed = false
		v.Invalidate()
	}
}

// HandleMouseDown marks the button pressed.
func (b *WindowControlButton) HandleMouseDown(v *View, _ *Event) {
	if b != nil {
		b.pressed = true
		v.Invalidate()
	}
}

// HandleMouseUp clears the pressed state.
func (b *WindowControlButton) HandleMouseUp(v *View, _ *Event) {
	if b != nil {
		b.pressed = false
		v.Invalidate()
	}
}

// HandleClick performs the window action.
func (b *WindowControlButton) HandleClick(_ *View, _ *Event) {
	if b == nil || b.host == nil {
		return
	}
	switch b.kind {
	case WindowControlMinimize:
		b.host.MinimizeWindow()
	case WindowControlMaximize:
		b.host.ToggleWindowMaximize()
	case WindowControlClose:
		b.host.CloseWindow()
	}
}

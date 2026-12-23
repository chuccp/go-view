package view

// Dialog is an in-window modal dialog overlay. It dims the Window content,
// blocks input to it and restores focus when dismissed.
//
//	dialog := view.NewDialog(ctx,
//		view.WithContent(content),
//		view.WithDismiss(func() { ... }),
//	)
//	dialog.Show()
type Dialog struct {
	ctx                 Context
	content             ViewRef
	dismiss             []func()
	cancelable          bool
	cancelOutside       bool
	dismissOnDeactivate bool
	shown               bool
	dismissing          bool
	overlay             *Overlay
	panel               *View
}

// NewDialog creates a modal dialog for ctx. ctx must provide view.OverlayHost
// through OverlayHostProvider; *goview.Context does.
func NewDialog(ctx Context, options ...Option) *Dialog {
	config := configureView(options...)
	cancelable := true
	if config.cancelableSet {
		cancelable = config.cancelable
	}
	cancelOutside := true
	if config.cancelOutsideSet {
		cancelOutside = config.canceledOnOutside
	}
	dismissOnDeactivate := true
	if config.dismissOnDeactivateSet {
		dismissOnDeactivate = config.dismissOnDeactivate
	}
	return &Dialog{
		ctx:                 ctx,
		content:             config.content,
		dismiss:             config.dismissHandlers,
		cancelable:          cancelable,
		cancelOutside:       cancelOutside,
		dismissOnDeactivate: dismissOnDeactivate,
	}
}

// IsShowing reports whether the dialog is currently displayed.
func (d *Dialog) IsShowing() bool { return d != nil && d.shown }

// Show displays the dialog. It returns false when ctx does not support
// overlays or another overlay is already showing.
func (d *Dialog) Show() bool {
	if d == nil || d.ctx == nil || d.shown {
		return false
	}
	overlay := NewOverlay(d.ctx,
		WithCancelable(d.cancelable),
		WithDismissOnDeactivate(d.dismissOnDeactivate),
		WithDismiss(func() {
			if !d.shown {
				return
			}
			d.shown = false
			d.overlay = nil
			for _, handler := range d.dismiss {
				handler()
			}
		}),
	)
	theme := themeOf(d.ctx)
	colors := theme.resolvedColors()
	overlay.SetBackgroundColor(colors.Scrim)
	overlay.SetClickable(true)
	if d.cancelOutside {
		overlay.OnClick(func(*Event) { d.Dismiss() })
	}

	panel := NewFrameLayout(d.ctx)
	panelStyle := SurfaceStyle{
		Fill:        colors.SurfaceContainerHigh,
		Text:        colors.OnSurface,
		Border:      colors.OutlineVariant,
		BorderWidth: 1,
		Radius:      theme.resolvedShapes().XL,
		Elevation:   3,
	}
	panel.SetStateStyle(&StateStyleSet{
		Normal: panelStyle, Hover: panelStyle, Focused: panelStyle,
		Pressed: panelStyle, Disabled: panelStyle,
	})
	panel.Padding(20)
	panel.SetClickable(true)
	panel.OnClick(func(ev *Event) { ev.StopPropagation() })
	if d.content != nil {
		panel.AddView(d.content)
	}
	overlay.FrameLayout.AddView(panel, LayoutParams{Gravity: GravityCenter})
	if !overlay.Show() {
		return false
	}
	d.overlay = overlay
	d.panel = panel.View
	d.shown = true
	d.animateOpen(panel.View)
	return true
}

// Dismiss closes the dialog and restores content focus.
func (d *Dialog) Dismiss() {
	if d == nil || !d.shown || d.overlay == nil {
		return
	}
	if d.dismissing {
		return
	}
	if !d.animateClose(d.panel) {
		d.overlay.Dismiss()
	}
}

func (d *Dialog) animateOpen(panel *View) {
	if d == nil || panel == nil || d.ctx == nil || d.ctx.Theme().Motion.Reduced {
		return
	}
	animation := defaultDialogWindowAnimation(true)
	if resources := d.ctx.Resources(); resources != nil {
		animation = resources.dialogWindowAnimation(d.ctx, true)
	}
	animation.start(panel, false, nil)
}

func (d *Dialog) animateClose(panel *View) bool {
	if d == nil || panel == nil || d.ctx == nil || d.ctx.Theme().Motion.Reduced ||
		panel.root == nil {
		return false
	}
	d.dismissing = true
	animation := defaultDialogWindowAnimation(false)
	if resources := d.ctx.Resources(); resources != nil {
		animation = resources.dialogWindowAnimation(d.ctx, false)
	}
	animation.start(panel, false, func() {
		if d.overlay != nil {
			d.overlay.Dismiss()
		}
	})
	return true
}

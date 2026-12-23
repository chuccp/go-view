package material

import (
	"time"

	"github.com/chuccp/go-view/view"
)

type inverseSurfaceStyleProvider struct{}

func (inverseSurfaceStyleProvider) ResolveStateStyle(_ *view.View, theme *view.Theme) *view.StateStyleSet {
	colors := colorsOf(theme)
	style := view.SurfaceStyle{
		Fill:   colors.InverseSurface,
		Text:   colors.OnInverseSurface,
		Radius: shapesOf(theme).XS,
	}
	return &view.StateStyleSet{Normal: style, Hover: style, Focused: style, Pressed: style, Disabled: style}
}

// NewDialog creates the framework modal dialog. Material themes automatically
// drive its surface, scrim, border and focus behavior.
func NewDialog(ctx view.Context, options ...view.Option) *view.Dialog {
	return view.NewDialog(ctx, options...)
}

// NewAlertDialog creates the framework alert with semantic destructive colors.
func NewAlertDialog(ctx view.Context, options ...view.Option) *view.AlertDialog {
	return view.NewAlertDialog(ctx, options...)
}

// NewPopover wraps content in an elevated Material surface before showing it
// through the framework anchored overlay.
func NewPopover(ctx view.Context, content view.ViewRef, options ...view.Option) *view.Popover {
	panel := NewCard(ctx, CardElevated)
	panel.SetPadding(8, 8, 8, 8)
	panel.AddView(content, view.LayoutParams{Width: view.MatchParent})
	return view.NewPopover(ctx, panel, options...)
}

// NewProgressBar creates a compact Material progress indicator.
func NewProgressBar(ctx view.Context) *view.ProgressBar {
	progress := view.NewProgressBar(ctx)
	progress.SetHeight(4)
	return progress
}

// ShowSnackbar displays an inverse-surface transient message with an optional
// action.
func ShowSnackbar(
	ctx view.Context,
	text, action string,
	duration time.Duration,
	onAction func(),
) bool {
	if ctx == nil || text == "" {
		return false
	}
	panel := view.NewLinearLayout(ctx, view.Horizontal)
	panel.SetGap(16)
	panel.SetPadding(16, 12, 12, 12)
	panel.SetStateStyleProvider(inverseSurfaceStyleProvider{})
	message := view.NewTextView(ctx, text)
	message.SetContentDescription(text)
	panel.AddView(message, view.LayoutParams{Weight: 1, Gravity: view.GravityCenterVertical})
	var toast *view.Toast
	if action != "" {
		actionButton := NewButton(ctx, action, Tonal)
		actionButton.OnClick(func(*view.Event) {
			if onAction != nil {
				onAction()
			}
			toast.Dismiss()
		})
		panel.AddView(actionButton)
	}
	if duration <= 0 {
		duration = 4 * time.Second
	}
	toast = view.NewToast(ctx, panel, view.WithDuration(duration))
	return toast.Show()
}

// Tooltip installs Material-style tooltip text on a target view.
func Tooltip(target view.ViewRef, text string) view.ViewRef {
	if target != nil {
		target.BaseView().SetTooltip(text)
	}
	return target
}

package view

import "time"

// ToastHost supports a non-modal transient toast layer.
type ToastHost interface {
	ShowToast(v ViewRef, duration time.Duration) bool
	DismissToast(v ViewRef)
}

// ToastHostProvider exposes the low-level toast host to the view package.
type ToastHostProvider interface {
	ToastHost() ToastHost
}

// Toast is a non-modal transient View layer.
type Toast struct {
	ctx      Context
	content  ViewRef
	duration time.Duration
	host     ToastHost
	shown    bool
}

// NewToast creates a transient toast containing content.
func NewToast(ctx Context, content ViewRef, options ...Option) *Toast {
	config := configureView(options...)
	duration := config.duration
	if duration <= 0 {
		duration = 3 * time.Second
	}
	return &Toast{ctx: ctx, content: content, duration: duration}
}

// IsShowing reports whether the toast is currently mounted.
func (t *Toast) IsShowing() bool {
	return t != nil && t.content != nil && t.content.BaseView().IsAttached()
}

// Show mounts the toast without taking focus.
func (t *Toast) Show() bool {
	if t == nil || t.ctx == nil || t.content == nil || t.content.BaseView().IsAttached() {
		return false
	}
	host := toastHostOf(t.ctx)
	if host == nil || !host.ShowToast(t.content, t.duration) {
		return false
	}
	t.host = host
	t.shown = true
	return true
}

// Dismiss removes this toast if it is still current.
func (t *Toast) Dismiss() {
	if t == nil || !t.shown || t.host == nil {
		return
	}
	t.host.DismissToast(t.content)
	t.host = nil
	t.shown = false
}

// ShowToast displays a transient message above the window content.
func ShowToast(ctx Context, options ...Option) bool {
	config := configureView(options...)
	if ctx == nil || config.text == "" {
		return false
	}
	panel := NewLinearLayout(ctx, Horizontal)
	panel.SetGap(12)
	panel.Padding(12, 8)
	theme := themeOf(ctx)
	colors := theme.resolvedColors()
	panel.SetBackgroundColor(colors.InverseSurface)
	panel.SetBorder(1, colors.OutlineVariant)
	panel.SetRadius(theme.resolvedShapes().S)
	message := NewTextView(ctx, config.text)
	message.SetTextColor(colors.OnInverseSurface)
	message.SetContentDescription(config.text)
	panel.AddView(message)
	var toast *Toast
	if config.actionText != "" {
		action := NewButton(ctx, config.actionText)
		action.SetBackgroundColor(colors.InverseSurface)
		action.SetTextColor(colors.Primary)
		panel.AddView(action)
		action.OnClick(func(*Event) {
			if config.actionCallback != nil {
				config.actionCallback()
			}
			toast.Dismiss()
		})
	}
	toast = NewToast(ctx, panel, WithDuration(config.duration))
	return toast.Show()
}

func toastHostOf(ctx Context) ToastHost {
	if ctx == nil {
		return nil
	}
	provider, ok := ctx.(ToastHostProvider)
	if !ok {
		return nil
	}
	return provider.ToastHost()
}

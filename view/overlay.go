package view

// Overlay is a full-window modal View layer. It can contain any View tree and
// is mounted above the Window content while shown.
type Overlay struct {
	*FrameLayout

	ctx                 Context
	content             ViewRef
	cancelable          bool
	dismissOnDeactivate bool
	dismiss             []func()
	shown               bool
	host                OverlayHost
}

// NewOverlay creates an empty modal overlay for ctx.
func NewOverlay(ctx Context, options ...Option) *Overlay {
	config := configureView(options...)
	cancelable := true
	if config.cancelableSet {
		cancelable = config.cancelable
	}
	dismissOnDeactivate := true
	if config.dismissOnDeactivateSet {
		dismissOnDeactivate = config.dismissOnDeactivate
	}
	return &Overlay{
		FrameLayout:         NewFrameLayout(ctx),
		ctx:                 ctx,
		content:             config.content,
		cancelable:          cancelable,
		dismissOnDeactivate: dismissOnDeactivate,
		dismiss:             config.dismissHandlers,
	}
}

func (o *Overlay) mountContent() {
	if o == nil || o.content == nil || o.content.BaseView().parent != nil {
		return
	}
	o.FrameLayout.AddView(o.content, LayoutParams{
		Width:  MatchParent,
		Height: MatchParent,
	})
}

// IsShowing reports whether the overlay is currently mounted.
func (o *Overlay) IsShowing() bool {
	return o != nil && o.shown
}

// Show mounts the overlay above the current Window content.
func (o *Overlay) Show() bool {
	if o == nil || o.shown {
		return false
	}
	o.mountContent()
	host := overlayHostOf(o.ctx)
	if host == nil {
		return false
	}
	o.host = host
	if !host.ShowOverlay(o) {
		o.host = nil
		return false
	}
	o.shown = true
	host.SetOverlayCancelable(o.cancelable)
	host.SetOverlayDismissOnDeactivate(o.dismissOnDeactivate)
	host.SetOverlayDismissHandler(func() {
		if !o.shown {
			return
		}
		o.shown = false
		o.host = nil
		for _, handler := range o.dismiss {
			handler()
		}
	})
	return true
}

// Dismiss removes this overlay and every overlay above it.
func (o *Overlay) Dismiss() {
	if o == nil || !o.shown || o.host == nil {
		return
	}
	dismissOverlayView(o.host, o)
}

// HasOverlay reports whether ctx currently has any modal overlay.
func HasOverlay(ctx Context) bool {
	host := overlayHostOf(ctx)
	return host != nil && host.HasOverlay()
}

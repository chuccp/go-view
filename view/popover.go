package view

// PopoverPlacement chooses where a Popover appears relative to its anchor.
type PopoverPlacement uint8

const (
	// PopoverAuto prefers below the anchor and flips above when there is no
	// room.
	PopoverAuto PopoverPlacement = iota
	// PopoverBelow always places the content below the anchor.
	PopoverBelow
	// PopoverAbove always places the content above the anchor.
	PopoverAbove
)

// Popover shows one view anchored to another view or to a window rectangle.
// It is a modal overlay layer: clicks outside dismiss it, Escape dismisses it,
// and a Popover can open above a Dialog without closing the Dialog.
//
// The content is responsible for its own surface, border and padding; wrap it
// in a FrameLayout to draw a panel.
//
//	panel := view.NewFrameLayout(ctx)
//	panel.SetBackgroundColor(ctx.Theme().Surface)
//	panel.Padding(4)
//	panel.AddView(list)
//	view.NewPopover(ctx, panel,
//		view.WithAnchor(cell),
//		view.WithWidth(220),
//	).Show()
type Popover struct {
	ctx        Context
	content    ViewRef
	anchor     *View
	anchorR    Rect
	width      float32
	offsetX    float32
	offsetY    float32
	placement  PopoverPlacement
	dismiss    []func()
	cancelable bool
	shown      bool
	overlay    *Overlay
}

// NewPopover creates a popover that will show content.
func NewPopover(ctx Context, content ViewRef, options ...Option) *Popover {
	config := configureView(options...)
	cancelable := true
	if config.cancelableSet {
		cancelable = config.cancelable
	}
	return &Popover{
		ctx:        ctx,
		content:    content,
		anchor:     config.anchor,
		anchorR:    config.anchorRect,
		width:      config.width,
		offsetX:    config.offsetX,
		offsetY:    config.offsetY,
		placement:  config.placement,
		dismiss:    config.dismissHandlers,
		cancelable: cancelable,
	}
}

// IsShowing reports whether the popover is open.
func (p *Popover) IsShowing() bool { return p != nil && p.shown }

// Show displays the popover. It returns false when the context has no overlay
// host, the popover is already open, or the content is nil.
func (p *Popover) Show() bool {
	if p == nil || p.shown || p.content == nil {
		return false
	}
	if overlayHostOf(p.ctx) == nil {
		return false
	}
	rect := p.anchorR
	if p.anchor != nil {
		rect = p.anchor.BoundsInWindow()
	}
	layout := &popoverLayout{
		anchor:    rect,
		offsetX:   p.offsetX,
		offsetY:   p.offsetY,
		placement: p.placement,
	}
	root := NewCustomViewGroup(p.ctx, layout)
	root.SetClickable(true)
	root.OnClick(func(ev *Event) {
		if ev != nil && ev.Target == root.BaseView() {
			p.Dismiss()
		}
	})
	params := LayoutParams{Width: p.width}
	root.AddView(p.content, params)
	overlay := NewOverlay(p.ctx,
		WithContent(root),
		WithCancelable(p.cancelable),
		WithDismiss(func() {
			p.shown = false
			p.overlay = nil
			for _, handler := range p.dismiss {
				handler()
			}
		}),
	)
	if !overlay.Show() {
		return false
	}
	p.overlay = overlay
	p.shown = true
	return true
}

// Dismiss closes the popover if it is open.
func (p *Popover) Dismiss() {
	if p == nil || !p.shown || p.overlay == nil {
		return
	}
	p.overlay.Dismiss()
}

// popoverLayout positions a single child at an anchor. It is the root view of
// a Popover, so it also catches clicks outside the child.
type popoverLayout struct {
	anchor    Rect
	offsetX   float32
	offsetY   float32
	placement PopoverPlacement
}

func (l *popoverLayout) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	var out Size
	for _, child := range v.children {
		if child.visibility == Gone {
			continue
		}
		wSpec := layoutWidthSpec(child, width.Size, 0)
		hSpec := MakeMeasureSpec(max(height.Size, 1), MeasureAtMost)
		child.measure(c, wSpec, hSpec)
		out.Width = max(out.Width, child.measuredW)
		out.Height = max(out.Height, child.measuredH)
	}
	return out
}

func (l *popoverLayout) LayoutContent(v *View, bounds Rect) {
	const edge = 4
	for _, child := range v.children {
		if child.visibility == Gone {
			continue
		}
		w, h := child.measuredW, child.measuredH
		x := l.anchor.Left + l.offsetX
		y := l.anchor.Bottom + l.offsetY
		switch l.placement {
		case PopoverAbove:
			y = l.anchor.Top - h - l.offsetY
		case PopoverAuto:
			if y+h > bounds.Bottom-edge && l.anchor.Top-h-l.offsetY >= bounds.Top+edge {
				y = l.anchor.Top - h - l.offsetY
			}
		}
		if right := bounds.Right - edge; x+w > right {
			x = right - w
		}
		if x < bounds.Left+edge {
			x = bounds.Left + edge
		}
		if bottom := bounds.Bottom - edge; y+h > bottom {
			y = bottom - h
		}
		if y < bounds.Top+edge {
			y = bounds.Top + edge
		}
		child.layout(Rect{Left: x, Top: y, Right: x + w, Bottom: y + h})
	}
}

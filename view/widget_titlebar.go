package view

// TitleBarInsetsProvider reports native window controls that overlap a custom
// title bar, such as the macOS traffic lights.
type TitleBarInsetsProvider interface {
	TitleBarInsets() Insets
}

// TitleBar is a draggable desktop window title row. Leading and trailing slots
// remain clickable while the remaining row starts a native window drag.
type TitleBar struct {
	*LinearLayout
	title    *TextView
	subtitle *TextView
	leading  ViewRef
	trailing ViewRef
}

// SetSubtitle adds a muted page name after the main title.
func (b *TitleBar) SetSubtitle(text string) *TitleBar {
	if b == nil {
		return b
	}
	if text == "" {
		b.subtitle = nil
	} else {
		if b.subtitle == nil {
			b.subtitle = NewTextView(b.ctx, text)
			b.subtitle.SetTextColor(b.Theme().TextMuted)
			b.subtitle.SetTextSize(11)
			b.subtitle.SetPointerTransparent(true)
		} else {
			b.subtitle.SetText(text)
		}
	}
	b.rebuild()
	return b
}

// NewTitleBar creates a title bar with the platform window-button insets.
func NewTitleBar(ctx Context, text string) *TitleBar {
	bar := &TitleBar{}
	bar.LinearLayout = NewLinearLayout(ctx, Horizontal)
	bar.SetGravity(GravityCenterVertical)
	bar.SetGap(8)
	bar.SetBackgroundColor(themeOf(ctx).Surface)
	bar.SetWindowDrag(true)
	insets := Insets{Left: 12, Right: 12, Top: 5, Bottom: 5}
	if provider, ok := ctx.(TitleBarInsetsProvider); ok {
		native := provider.TitleBarInsets()
		insets.Left += native.Left
		insets.Right += native.Right
		insets.Top = max(insets.Top, native.Top)
		insets.Bottom = max(insets.Bottom, native.Bottom)
	}
	bar.SetPadding(insets.Left, insets.Top, insets.Right, insets.Bottom)
	bar.title = NewTextView(ctx, text)
	bar.title.SetBold(true)
	bar.title.SetPointerTransparent(true)
	bar.rebuild()
	return bar
}

// SetTitle changes the title text.
func (b *TitleBar) SetTitle(text string) *TitleBar {
	if b != nil && b.title != nil {
		b.title.SetText(text)
	}
	return b
}

// SetLeading replaces the leading slot.
func (b *TitleBar) SetLeading(v ViewRef) *TitleBar {
	if b == nil {
		return b
	}
	if b.leading != nil {
		b.RemoveView(b.leading)
	}
	b.leading = v
	b.rebuild()
	return b
}

// SetTrailing replaces controls at the right edge.
func (b *TitleBar) SetTrailing(v ViewRef) *TitleBar {
	if b == nil {
		return b
	}
	if b.trailing != nil {
		b.RemoveView(b.trailing)
	}
	b.trailing = v
	b.rebuild()
	return b
}

func (b *TitleBar) rebuild() {
	if b == nil {
		return
	}
	b.RemoveAllViews()
	if b.leading != nil {
		b.AddView(b.leading, LayoutParams{Width: 24, Height: 24})
	}
	b.AddView(b.title)
	if b.subtitle != nil {
		separator := NewTextView(b.ctx, "/")
		separator.SetTextColor(b.Theme().TextMuted)
		separator.SetPointerTransparent(true)
		b.AddView(separator)
		b.AddView(b.subtitle)
	}
	spacer := NewView(b.ctx)
	b.AddView(spacer, LayoutParams{Width: 0, Weight: 1})
	if b.trailing != nil {
		b.AddView(b.trailing)
	}
	b.RequestLayout()
}

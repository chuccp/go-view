package view

// Measurer measures a view's content. width and height describe the content
// area after padding; the returned size is the content's desired size.
type Measurer interface {
	MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size
}

// Layouter positions a container's children inside bounds. bounds is the
// content area in local coordinates, with origin 0,0.
type Layouter interface {
	LayoutContent(v *View, bounds Rect)
}

// Drawer paints a view's content. bounds is the content area in local
// coordinates. Background, border and children are drawn by the framework.
type Drawer interface {
	DrawContent(v *View, c Canvas, bounds Rect)
}

// OverlayDrawer paints decorations above a view's children, such as a
// scrollbar. bounds is the content area in local coordinates.
type OverlayDrawer interface {
	DrawOverlay(v *View, c Canvas, bounds Rect)
}

// PointerOverlay lets a custom container reserve an overlay region before
// descendants receive pointer events, such as a scrollbar drawn above content.
type PointerOverlay interface {
	HitTestPointerOverlay(v *View, x, y float32) bool
}

// AttachHandler receives an attach notification.
type AttachHandler interface {
	OnAttachedToWindow(v *View)
}

// DetachHandler receives a detach notification.
type DetachHandler interface {
	OnDetachedFromWindow(v *View)
}

// VisibilityHandler receives changes to this view or one of its ancestors.
// Native surfaces use it to leave the compositor as soon as a subtree is
// hidden, rather than waiting for a later paint that may never happen.
type VisibilityHandler interface {
	OnVisibilityChanged(v *View)
}

// WindowVisibilityHandler receives window visibility changes.
type WindowVisibilityHandler interface {
	OnWindowVisibilityChanged(v *View, visible bool)
}

// ThemeHandler receives theme changes. Built-in widgets implement it to
// refresh colors and metrics; custom widgets that cache theme-derived values
// can implement it too.
type ThemeHandler interface {
	OnThemeChanged(v *View, theme *Theme)
}

// FocusProxy forwards focus requests from a wrapper View to the control that
// actually owns keyboard input, such as the EditText inside a Material field.
type FocusProxy interface {
	RequestViewFocus(v *View) bool
}

// CaretProvider reports a text caret in the view's local coordinates (after
// padding). The window layer uses it to position IME windows.
type CaretProvider interface {
	CaretBounds(v *View) (Rect, bool)
}

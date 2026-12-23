package view

// textPaint returns the default text paint resolved from v and its ancestors.
func textPaint(v *View) Paint {
	return Paint{
		Color:    v.resolvedTextColor().Alpha(v.effectiveAlpha()),
		TextSize: v.resolvedFontSize(),
		Bold:     v.resolvedBold(),
		Align:    Start,
	}
}
func (v *View) resolvedTextColor() Color {
	theme := v.Theme()
	for n := v; n != nil; n = n.parentView() {
		if n.textColor.A != 0 {
			return n.textColor
		}
		if style, ok := n.cachedDrawStyle(); ok && style.text.A != 0 {
			return style.text
		}
		switch n.textRole {
		case textColorTheme:
			return theme.text()
		case textColorAccent:
			return theme.AccentText
		}
	}
	return theme.text()
}

func (v *View) resolvedFontSize() float32 {
	for n := v; n != nil; n = n.parentView() {
		if n.fontSize > 0 {
			return n.fontSize
		}
	}
	return v.Theme().fontSize()
}

func (v *View) resolvedBold() bool {
	for n := v; n != nil; n = n.parentView() {
		if n.bold {
			return true
		}
	}
	return false
}

// PerformClick dispatches a click event to the view.
func (v *View) PerformClick() bool {
	if v == nil || v.root == nil || !v.clickable || !v.IsShown() || v.isDisabled() {
		return false
	}
	ev := &Event{Type: EventClick, Target: v}
	v.root.dispatchEvent(ev, v, true, nil)
	return true
}

// EmitEvent dispatches a framework event from a custom widget. The event
// bubbles through ancestors from v, matching built-in change events.
func (v *View) EmitEvent(typ EventType) bool {
	if v == nil || v.root == nil || !v.IsShown() || v.isDisabled() {
		return false
	}
	ev := &Event{Type: typ, Target: v}
	v.root.dispatchEvent(ev, v, true, nil)
	return true
}

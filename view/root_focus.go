package view

func (r *viewRoot) focusFirstIn(v *View) {
	var target *View
	walkTree(v, func(n *View) {
		if target != nil || !n.focusable || !n.IsShown() || n.isDisabled() {
			return
		}
		target = n
	})
	if target != nil {
		r.setFocus(target, false)
	}
}

// SetContent replaces the content root and enqueues a layout notification.
func (r *viewRoot) setFocus(v *View, keyboard bool) {
	if r == nil {
		return
	}
	if v != nil && (!v.focusable || !v.IsShown() || v.isDisabled()) {
		v = nil
	}
	if r.focus == v {
		if v != nil {
			v.focusVisible = keyboard
			v.markInteractionChanged()
		}
		r.keyboardMode = keyboard
		return
	}
	old := r.focus
	if old != nil {
		old.focusVisible = false
		ev := &Event{Type: EventBlur, Target: old}
		r.dispatchEvent(ev, old, false, nil)
	}
	r.focus = v
	r.keyboardMode = keyboard
	if old != nil {
		old.markInteractionChanged()
	}
	if v != nil {
		v.focusVisible = keyboard
		v.markInteractionChanged()
		ev := &Event{Type: EventFocus, Target: v}
		r.dispatchEvent(ev, v, false, nil)
	}
}

func (r *viewRoot) focusNext(backwards bool) {
	list := r.focusables()
	if len(list) == 0 {
		r.setFocus(nil, true)
		return
	}
	idx := -1
	for i, v := range list {
		if v == r.focus {
			idx = i
			break
		}
	}
	var next int
	switch {
	case idx == -1 && backwards:
		next = len(list) - 1
	case idx == -1:
		next = 0
	case backwards:
		next = (idx - 1 + len(list)) % len(list)
	default:
		next = (idx + 1) % len(list)
	}
	r.setFocus(list[next], true)
}

func (r *viewRoot) focusables() []*View {
	var out []*View
	root := r.content
	if top := r.topOverlay(); top != nil {
		root = top.view
	}
	var walk func(v *View)
	walk = func(v *View) {
		if v == nil || v.visibility != Visible || v.isDisabled() {
			return
		}
		if v.focusable {
			out = append(out, v)
		}
		for _, child := range v.orderedLayerChildren() {
			walk(child)
		}
	}
	walk(root)
	return out
}

// RequestFocus moves focus to v. It returns whether v ended up focused.
func (v *View) RequestFocus() bool {
	if v == nil || v.root == nil || !v.IsShown() || v.isDisabled() {
		return false
	}
	if proxy, ok := v.content.(FocusProxy); ok {
		return proxy.RequestViewFocus(v)
	}
	if !v.focusable {
		return false
	}
	if top := v.root.topOverlay(); top != nil && !isWithinView(v, top.view) {
		return false
	}
	v.root.setFocus(v, v.root.keyboardMode)
	return v.root.focus == v
}

// ClearFocus removes focus from v if it has it.
func (v *View) ClearFocus() {
	if v == nil || v.root == nil {
		return
	}
	if v.root.focus == v {
		v.root.setFocus(nil, false)
	}
}

// HasFocus reports whether v currently owns focus.
func (v *View) HasFocus() bool { return v != nil && v.root != nil && v.root.focus == v }

// IsFocused is an alias for HasFocus.
func (v *View) IsFocused() bool { return v.HasFocus() }

// IsFocusVisible reports whether the focus ring should be shown.
func (v *View) IsFocusVisible() bool { return v != nil && v.focusVisible }

package view

import "time"

func (r *viewRoot) ShowOverlay(v ViewRef) bool {
	if r == nil || v == nil {
		return false
	}
	base := v.BaseView()
	if base == nil || base == r.content {
		return false
	}
	if base.root == r {
		return false
	}
	if base.parent != nil {
		base.parent.removeChild(base)
	} else if base.root != nil {
		if base.root == r {
			return false
		}
		base.root.SetContent(nil)
	}
	r.hideTooltip()
	r.cancelLongPress()
	r.longPressTarget = nil
	if r.press != nil {
		r.press.pressed = false
		r.press.Invalidate()
		r.press = nil
	}
	if r.hover != nil {
		r.hover.hovered = false
		r.hover = nil
	}
	r.overlays = append(r.overlays, overlayEntry{
		view:                base,
		returnFocus:         r.focus,
		cancelable:          true,
		dismissOnDeactivate: true,
	})
	r.overlay = base
	base.parent = nil
	base.attachTo(r)
	r.setFocus(nil, false)
	r.focusFirstIn(base)
	r.queue.RequestLayout()
	r.queue.Invalidate()
	return true
}

// ShowToast attaches a non-modal transient view above the content.
func (r *viewRoot) ShowToast(v ViewRef, duration time.Duration) bool {
	if r == nil || v == nil {
		return false
	}
	base := v.BaseView()
	if base == nil || base == r.content {
		return false
	}
	if r.toast != nil {
		r.DismissToast(r.toast)
	}
	if base.parent != nil {
		base.parent.removeChild(base)
	} else if base.root != nil && base.root != r {
		base.root.SetContent(nil)
	}
	r.toast = base
	if duration <= 0 {
		duration = 3 * time.Second
	}
	r.toastDeadline = time.Now().Add(duration)
	r.wakeAfter(duration)
	base.parent = nil
	base.attachTo(r)
	r.queue.RequestLayout()
	r.queue.Invalidate()
	return true
}

// DismissToast removes v if it is the current toast.
func (r *viewRoot) DismissToast(v *View) {
	if r == nil || r.toast == nil || (v != nil && v != r.toast) {
		return
	}
	old := r.toast
	r.toast = nil
	r.toastDeadline = time.Time{}
	r.forget(old)
	old.detachFromRoot()
	r.queue.RequestLayout()
	r.queue.Invalidate()
}

// DismissOverlay removes the topmost overlay and restores focus.
func (r *viewRoot) DismissOverlay() {
	if r == nil || len(r.overlays) == 0 {
		return
	}
	r.dismissOverlaysFrom(len(r.overlays) - 1)
}

// DismissOverlayView removes v and every overlay above it. It returns false
// when v is not currently an overlay of this root.
func (r *viewRoot) DismissOverlayView(v ViewRef) bool {
	if r == nil || v == nil {
		return false
	}
	base := v.BaseView()
	if base == nil {
		return false
	}
	for i := len(r.overlays) - 1; i >= 0; i-- {
		if r.overlays[i].view != base {
			continue
		}
		r.dismissOverlaysFrom(i)
		return true
	}
	return false
}

// dismissOverlaysFrom removes the layers at and above index. Dismiss handlers
// run from the top down after all layers are detached, and focus returns to
// the lowest removed layer's previous owner.
func (r *viewRoot) dismissOverlaysFrom(index int) {
	if r == nil || index < 0 || index >= len(r.overlays) {
		return
	}
	removed := append([]overlayEntry(nil), r.overlays[index:]...)
	for i := len(r.overlays) - 1; i >= index; i-- {
		entry := r.overlays[i]
		r.overlays[i] = overlayEntry{}
		r.forget(entry.view)
		entry.view.detachFromRoot()
	}
	r.overlays = r.overlays[:index]
	if len(r.overlays) == 0 {
		r.overlay = nil
	} else {
		r.overlay = r.overlays[len(r.overlays)-1].view
	}
	r.hideTooltip()
	r.queue.RequestLayout()
	r.queue.Invalidate()
	for i := len(removed) - 1; i >= 0; i-- {
		if handler := removed[i].dismiss; handler != nil {
			handler()
		}
	}
	if len(r.overlays) > 0 {
		// A dismiss handler opened another overlay; it owns focus.
		if r.focus == nil {
			r.focusFirstIn(r.overlays[len(r.overlays)-1].view)
		}
		return
	}
	returnFocus := removed[0].returnFocus
	if returnFocus != nil && returnFocus.root == r && returnFocus.IsShown() && !returnFocus.isDisabled() {
		r.setFocus(returnFocus, false)
	}
}

// dismissAllOverlays removes every layer, for content replacement and window
// deactivation.
func (r *viewRoot) dismissAllOverlays() {
	if r == nil || len(r.overlays) == 0 {
		return
	}
	r.dismissOverlaysFrom(0)
}

// dismissTransientOverlays removes the layers that opted into automatic
// dismissal when the Window loses activation. Persistent modal layers stay in
// place so switching away from the Window does not discard form input or
// close a confirmation dialog. Dismiss handlers run from top to bottom after
// every transient layer has been detached.
func (r *viewRoot) dismissTransientOverlays() {
	if r == nil || len(r.overlays) == 0 {
		return
	}
	kept := make([]overlayEntry, 0, len(r.overlays))
	removed := make([]overlayEntry, 0, len(r.overlays))
	for _, entry := range r.overlays {
		if entry.dismissOnDeactivate {
			removed = append(removed, entry)
		} else {
			kept = append(kept, entry)
		}
	}
	if len(removed) == 0 {
		return
	}
	for _, entry := range removed {
		r.forget(entry.view)
		entry.view.detachFromRoot()
	}
	r.overlays = kept
	if len(kept) == 0 {
		r.overlay = nil
	} else {
		r.overlay = kept[len(kept)-1].view
	}
	r.hideTooltip()
	r.queue.RequestLayout()
	r.queue.Invalidate()
	for i := len(removed) - 1; i >= 0; i-- {
		if handler := removed[i].dismiss; handler != nil {
			handler()
		}
	}
	if len(r.overlays) > 0 {
		// A dismiss handler may have opened another overlay, or a persistent
		// layer may simply have regained focus ownership.
		if r.focus == nil {
			r.focusFirstIn(r.overlays[len(r.overlays)-1].view)
		}
		return
	}
	returnFocus := removed[0].returnFocus
	if returnFocus != nil && returnFocus.root == r && returnFocus.IsShown() && !returnFocus.isDisabled() {
		r.setFocus(returnFocus, false)
	}
}

// SetOverlayDismissHandler installs a callback invoked when the topmost
// overlay is dismissed, whether by the application or an Escape key.
func (r *viewRoot) SetOverlayDismissHandler(fn func()) {
	if entry := r.topOverlay(); entry != nil {
		entry.dismiss = fn
	}
}

// SetOverlayCancelable controls whether Escape dismisses the topmost overlay.
func (r *viewRoot) SetOverlayCancelable(cancelable bool) {
	if entry := r.topOverlay(); entry != nil {
		entry.cancelable = cancelable
	}
}

// SetOverlayDismissOnDeactivate controls whether the topmost overlay is
// removed automatically when its Window loses activation.
func (r *viewRoot) SetOverlayDismissOnDeactivate(dismiss bool) {
	if entry := r.topOverlay(); entry != nil {
		entry.dismissOnDeactivate = dismiss
	}
}

// HasOverlay reports whether a modal overlay is showing.
func (r *viewRoot) HasOverlay() bool {
	return r != nil && len(r.overlays) > 0
}

package view

func (v *View) findViewById(id int) *View {
	if v == nil || id == NoID {
		return nil
	}
	if v.id == id {
		return v
	}
	for _, child := range v.children {
		if found := child.findViewById(id); found != nil {
			return found
		}
	}
	return nil
}

func (v *View) attachTo(r *viewRoot) {
	if v == nil {
		return
	}
	if !v.configApplied {
		v.configApplied = true
		if err := v.ApplyConfig(ViewConfig{}); err != nil {
			if reporter, ok := v.ctx.(PanicReporter); ok {
				reporter.ReportPanic(err)
			}
		}
	}
	v.root = r
	v.uiRoot.Store(r)
	if pending := RefreshKind(v.pendingRefresh.Swap(0)); pending != 0 {
		r.requestDirtyView(v, pending)
	}
	for _, state := range v.stateSlots {
		state.attach(r)
	}
	v.setEventOwnerActive(true)
	if h, ok := v.content.(AttachHandler); ok {
		h.OnAttachedToWindow(v)
	}
	v.updateStateListAnimator()
	if sync, ok := v.content.(frameSynchronizer); ok {
		r.registerFrameSync(v, sync)
	}
	r.attachPendingAnimation(v)
	for _, child := range v.children {
		child.attachTo(r)
	}
}

func (v *View) detachFromRoot() {
	if v == nil {
		return
	}
	v.setEventOwnerActive(false)
	if h, ok := v.content.(DetachHandler); ok {
		h.OnDetachedFromWindow(v)
	}
	if _, ok := v.content.(frameSynchronizer); ok && v.root != nil {
		v.root.unregisterFrameSync(v)
	}
	v.animationPending = false
	for _, state := range v.stateSlots {
		state.detach()
	}
	if v.root != nil {
		v.root.stopAnimationsIn(v, nil)
	}
	for _, child := range v.children {
		child.detachFromRoot()
	}
	v.root = nil
	v.uiRoot.Store(nil)
	v.focusVisible = false
	v.hovered = false
	v.pressed = false
	if v.visual != nil {
		v.visual.animating = false
	}
	v.clearRipple()
	v.sceneNode.release()
}

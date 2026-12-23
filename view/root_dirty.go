package view

func (r *viewRoot) markFullDirty() {
	if r == nil {
		return
	}
	r.dirtyAll = true
	r.hasDirty = true
}

func (r *viewRoot) requestDirtyView(v *View, kind RefreshKind) {
	if r == nil || v == nil || kind == 0 {
		return
	}
	r.invalidationSeq.Add(1)
	r.dirtyMu.Lock()
	if r.dirtyViews == nil {
		r.dirtyViews = make(map[*View]RefreshKind)
	}
	r.dirtyViews[v] |= kind
	r.dirtyMu.Unlock()
	r.queue.Notify(kind)
}

func (r *viewRoot) processDirtyViews() {
	if r == nil {
		return
	}
	r.dirtyMu.Lock()
	pending := r.dirtyViews
	r.dirtyViews = r.dirtyViewsSpare
	r.dirtyViewsSpare = nil
	r.dirtyMu.Unlock()
	for v, kind := range pending {
		if v == nil || v.root != r {
			continue
		}
		flags := viewCommitFlag(v.commitFlags.Swap(0))
		if flags&commitStyleSubtreeChanged != 0 {
			walkTree(v, func(n *View) {
				if n.visual != nil {
					n.visual.resolvedValid = false
				}
				n.invalidateScene()
			})
		}
		if flags&commitVisibilityChanged != 0 {
			v.notifyVisibilityChanged()
			if v.visibility != Visible && v.root.focusWithin(v) {
				v.root.setFocus(nil, false)
			}
			if v.visibility == Visible {
				v.root.resumeAnimationsIn(v)
			} else {
				v.root.pauseAnimationsIn(v)
			}
		}
		if flags&commitEnabledChanged != 0 {
			if !v.enabled && v.root.focusWithin(v) {
				v.root.setFocus(nil, false)
			}
			if !v.enabled {
				walkTree(v, func(n *View) {
					if !n.animationPending {
						return
					}
					n.animationPending = false
				})
				reason := AnimationFinishDisabled
				v.root.stopAnimationsIn(v, &reason)
			}
			walkTree(v, func(n *View) {
				n.refreshVisualState(false)
				n.invalidateScene()
			})
		}
		if flags&commitInteractionChanged != 0 {
			v.refreshVisualState(false)
			v.invalidateScene()
		}
		if flags&commitResolveVisualStyle != 0 {
			v.applyResolvedVisualStyle(false)
			v.invalidateScene()
		}
		if v.visual != nil {
			v.visual.resolvedValid = false
		}
		if kind&RefreshLayout != 0 {
			v.markLayoutInvalidation()
		}
		if kind&RefreshComposition != 0 || kind&RefreshProperty != 0 {
			v.invalidateSceneComposition()
			r.invalidateView(v)
		}
		if kind&RefreshDraw != 0 {
			v.invalidateScene()
			r.invalidateView(v)
		}
	}
	clear(pending)
	r.dirtyMu.Lock()
	if r.dirtyViewsSpare == nil {
		r.dirtyViewsSpare = pending
	}
	r.dirtyMu.Unlock()
}

func (v *View) markLayoutInvalidation() {
	if v == nil {
		return
	}
	remeasure := true
	for current := v; current != nil; current = current.parentView() {
		current.layoutSubtreeDirty = true
		if remeasure {
			current.layoutDirty = true
			current.layoutRequested = true
			current.measured = false
		}
		if current.relayoutBoundary {
			remeasure = false
		}
	}
}

func (r *viewRoot) addDirtyViewBounds(v *View) {
	if r == nil || v == nil || !v.IsShown() || v.measuredW <= 0 || v.measuredH <= 0 {
		return
	}
	r.addDirtyRect(v.visualBounds())
}

func (r *viewRoot) addDirtyRect(rect Rect) {
	if r == nil {
		return
	}
	rect.Left = clampFloat(rect.Left, 0, r.width)
	rect.Right = clampFloat(rect.Right, 0, r.width)
	rect.Top = clampFloat(rect.Top, 0, r.height)
	rect.Bottom = clampFloat(rect.Bottom, 0, r.height)
	if rect.Right <= rect.Left || rect.Bottom <= rect.Top {
		return
	}
	if !r.hasDirty || r.dirtyAll {
		r.dirtyRects = append(r.dirtyRects[:0], rect)
		r.dirtyAll = false
		r.hasDirty = true
	} else {
		r.dirtyRects = appendDirtyRegion(r.dirtyRects, rect, 8)
	}
}

func (r *viewRoot) invalidateView(v *View) {
	if r == nil {
		return
	}
	if v == nil || !v.IsShown() || v.measuredW <= 0 || v.measuredH <= 0 {
		r.markFullDirty()
		return
	}
	r.addDirtyRect(v.visualBounds())
}

func (r *viewRoot) takeDirtyRects() ([]Rect, bool) {
	if r == nil {
		return nil, false
	}
	full := !r.hasDirty || r.dirtyAll
	rects := r.dirtyRects
	r.dirtyRects = nil
	r.dirtyAll = false
	r.hasDirty = false
	if full {
		return nil, false
	}
	return rects, true
}

func (r *viewRoot) dirtyBounds() (Rect, bool) {
	if r == nil || !r.hasDirty || r.dirtyAll {
		return Rect{}, false
	}
	return unionRects(r.dirtyRects), true
}

func appendDirtyRegion(rects []Rect, rect Rect, limit int) []Rect {
	if rect.Right <= rect.Left || rect.Bottom <= rect.Top {
		return rects
	}
	next := append(rects, rect)
	for i := 0; i < len(next); i++ {
		for j := i + 1; j < len(next); j++ {
			if !dirtyRectsOverlap(next[i], next[j]) {
				continue
			}
			next[i] = unionRect(next[i], next[j])
			next = append(next[:j], next[j+1:]...)
			j--
		}
	}
	if limit > 0 {
		for len(next) > limit {
			bestI, bestJ := 0, 1
			bestArea := unionArea(next[0], next[1]) - rectArea(next[0]) - rectArea(next[1])
			for i := 0; i < len(next); i++ {
				for j := i + 1; j < len(next); j++ {
					added := unionArea(next[i], next[j]) - rectArea(next[i]) - rectArea(next[j])
					if added < bestArea {
						bestI, bestJ, bestArea = i, j, added
					}
				}
			}
			next[bestI] = unionRect(next[bestI], next[bestJ])
			next = append(next[:bestJ], next[bestJ+1:]...)
		}
	}
	return next
}

func dirtyRectsOverlap(a, b Rect) bool {
	return a.Left <= b.Right && b.Left <= a.Right && a.Top <= b.Bottom && b.Top <= a.Bottom
}

func rectArea(r Rect) float32 {
	return max(0, r.Right-r.Left) * max(0, r.Bottom-r.Top)
}

func unionArea(a, b Rect) float32 {
	return rectArea(unionRect(a, b))
}

func unionRects(rects []Rect) Rect {
	if len(rects) == 0 {
		return Rect{}
	}
	result := rects[0]
	for _, rect := range rects[1:] {
		result = unionRect(result, rect)
	}
	return result
}

func unionRect(a, b Rect) Rect {
	return Rect{
		Left:   min(a.Left, b.Left),
		Top:    min(a.Top, b.Top),
		Right:  max(a.Right, b.Right),
		Bottom: max(a.Bottom, b.Bottom),
	}
}

// ShowOverlay pushes v as a full-window modal overlay. Nested overlays are
// allowed and stack in call order; input goes to the topmost layer. It returns
// false when v is invalid or already belongs to this root's content tree.

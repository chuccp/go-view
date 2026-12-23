package view

import "time"

// renderNode is the Android RenderNode/DisplayList equivalent for one View.
// It owns immutable local drawing commands and is independent from the render
// thread that eventually consumes a FrameScene.
type renderNode struct {
	id               uint64
	commands         []drawCommand
	valid            bool
	compositionDirty bool
	snapshot         *sceneSnapshot
	sceneUsedAt      uint64
}

func (n *renderNode) invalidate() {
	if n != nil {
		n.valid = false
		n.compositionDirty = true
	}
}

func (n *renderNode) invalidateComposition() {
	if n != nil {
		n.compositionDirty = true
	}
}

func (n *renderNode) build(
	v *View,
	measure Canvas,
	stats *sceneBuildStats,
) *sceneSnapshot {
	if n == nil || v == nil || v.visibility != Visible || v.measuredW <= 0 || v.measuredH <= 0 {
		return nil
	}
	if n.snapshot != nil && n.valid && !n.compositionDirty {
		if stats != nil {
			stats.reusedNodes++
		}
		return n.snapshot
	}
	if stats != nil {
		stats.composedNodes++
	}
	if !n.valid {
		recordStarted := time.Now()
		recorder := &recordCanvas{measure: measure, nodeID: n.id}
		v.drawSelf(recorder)
		n.commands = recorder.commands
		n.valid = true
		if stats != nil {
			stats.recordedNodes++
			stats.recordDuration += time.Since(recordStarted)
		}
	} else if stats != nil {
		stats.reusedNodes++
	}

	snapshot := &sceneSnapshot{
		commands:    n.commands,
		bounds:      v.visualBoundsLocal(),
		padding:     v.padding,
		contentClip: v.contentRect(),
		clipPath:    v.clipPath.Clone(),
		clipRounded: v.clipRounded,
		clipRadii:   NormalizeCornerRadii(v.contentRect(), v.clipRadii),
		filters:     cloneFilters(v.resolvedContentFilters()),
		transform:   v.localTransformMatrix(),
		viewBounds:  Rect{Right: v.measuredW, Bottom: v.measuredH},
		blendMode:   v.blendMode,
		mask:        v.mask.Clone(),
		shader:      v.shader.Clone(),
		alpha:       v.effectiveTransform().Alpha,
		hasFreePosition: v.lp.Position == PositionIndependent ||
			v.lp.Position == PositionWindow,
		hasNativeSurface: hasNativeSurfaceContent(v.content),
		children:         make([]sceneChildSnapshot, 0, len(v.children)),
	}
	if proj := v.localProjectiveMatrix(); !proj.IsAffine() {
		snapshot.projection = &proj
	}
	filterBounds := snapshot.bounds
	for _, child := range v.orderedLayerChildren() {
		childSnapshot := child.sceneNode.build(child, measure, stats)
		if childSnapshot == nil {
			continue
		}
		escapeClip := childSnapshot.hasFreePosition
		snapshot.children = append(snapshot.children, sceneChildSnapshot{
			x:     child.bounds.Left,
			y:     child.bounds.Top,
			clipX: !escapeClip && v.overflowX != OverflowVisible,
			clipY: !escapeClip && v.overflowY != OverflowVisible,
			node:  childSnapshot,
		})
		childBounds := childSnapshot.transform.TransformRect(childSnapshot.filterBounds)
		childBounds.Left += v.padding.Left + child.bounds.Left
		childBounds.Top += v.padding.Top + child.bounds.Top
		childBounds.Right += v.padding.Left + child.bounds.Left
		childBounds.Bottom += v.padding.Top + child.bounds.Top
		filterBounds = unionRect(filterBounds, childBounds)
		snapshot.hasFreePosition = snapshot.hasFreePosition || childSnapshot.hasFreePosition
		snapshot.hasNativeSurface = snapshot.hasNativeSurface || childSnapshot.hasNativeSurface
	}
	if drawer, ok := v.content.(OverlayDrawer); ok {
		recordStarted := time.Now()
		recorder := &recordCanvas{measure: measure}
		recorder.Save()
		recorder.Translate(v.padding.Left, v.padding.Top)
		recorder.ClipRect(v.contentRect())
		drawer.DrawOverlay(v, recorder, v.contentRect())
		recorder.Restore()
		snapshot.overlay = recorder.commands
		overlayBounds := v.contentRect()
		overlayBounds.Left += v.padding.Left
		overlayBounds.Top += v.padding.Top
		overlayBounds.Right += v.padding.Left
		overlayBounds.Bottom += v.padding.Top
		filterBounds = unionRect(filterBounds, overlayBounds)
		if stats != nil {
			stats.recordDuration += time.Since(recordStarted)
		}
	}
	snapshot.filterBounds = expandContentFilterBounds(filterBounds, snapshot.filters)
	n.snapshot = snapshot
	if v.root != nil {
		v.root.sceneCacheClock++
		n.sceneUsedAt = v.root.sceneCacheClock
	}
	n.compositionDirty = false
	return snapshot
}

func (n *renderNode) release() {
	if n == nil {
		return
	}
	n.commands = nil
	n.valid = false
	n.compositionDirty = true
	n.snapshot = nil
	n.sceneUsedAt = 0
}

func (v *View) invalidateScene() {
	if v == nil {
		return
	}
	v.sceneNode.invalidate()
	v.invalidateSceneAncestors()
}

func (v *View) invalidateSceneComposition() {
	if v == nil {
		return
	}
	v.sceneNode.invalidateComposition()
	v.invalidateSceneAncestors()
}

func (v *View) invalidateSceneAncestors() {
	if v == nil {
		return
	}
	for parent := v.parent; parent != nil; parent = parent.parent {
		parent.View.sceneNode.invalidateComposition()
	}
}

package view

import "time"

func (r *viewRoot) drawNow() {
	if r.canvas == nil {
		return
	}
	started := time.Now()
	defer func() {
		if r.paintTiming != nil {
			r.paintTiming.Draw += time.Since(started)
		}
	}()
	r.syncFrameViews()
	c := r.canvas
	explicitDirty := r.hasDirty
	if !explicitDirty {
		r.frameTelemetry.FullRedrawReason = "no_damage"
	} else if r.dirtyAll {
		r.frameTelemetry.FullRedrawReason = "full_dirty"
	}
	regions, partial := r.takeDirtyRects()
	dirty := unionRects(regions)
	if canvas, ok := c.(PartialCanvas); !ok || !canvas.SupportsPartialPaint() {
		partial = false
		if r.frameTelemetry.FullRedrawReason == "" {
			r.frameTelemetry.FullRedrawReason = "backend_partial_unsupported"
		}
	}
	snapshot := r.buildFrameSnapshot(c)
	required := snapshot.requiredCapabilities()
	requiresFullDraw := required.ContentFilters || required.BackdropFilters ||
		required.BlendModes || required.PathMasks || required.LuminanceMasks ||
		required.CustomShaders || required.ProjectiveTransforms
	if requiresFullDraw {
		partial = false
		dirty = Rect{Right: r.width, Bottom: r.height}
		if r.frameTelemetry.FullRedrawReason == "" {
			r.frameTelemetry.FullRedrawReason = "composition_requires_full_redraw"
		}
	}
	r.frameTelemetry.FullRedraw = !partial
	if r.width > 0 && r.height > 0 {
		r.frameTelemetry.DamageArea = rectArea(dirty)
		r.frameTelemetry.DamageRatio = r.frameTelemetry.DamageArea / (r.width * r.height)
	}
	if canvas, ok := c.(DirtyRegionCanvas); ok {
		if intent, ok := c.(DirtyIntentCanvas); ok {
			intent.SetDirtyIntent(explicitDirty)
		}
		canvas.SetDirtyRegions(regions, partial)
	} else if canvas, ok := c.(DirtyRectCanvas); ok {
		canvas.SetDirtyRect(dirty, partial)
	}
	r.sceneGeneration++
	r.scene = &FrameScene{
		Width:            r.width,
		Height:           r.height,
		Scale:            densityOf(r.ctx),
		Generation:       r.sceneGeneration,
		Kind:             frameKind(r.frameHadLayout),
		Partial:          partial,
		Damage:           dirty,
		snapshot:         snapshot,
		required:         required,
		requiresFullDraw: requiresFullDraw,
	}
	if required.ContentFilters && !SupportsContentFilters(c) {
		r.scene.unsupported.ContentFilters = true
	}
	if required.BackdropFilters && !SupportsBackdropFilters(c) {
		r.scene.unsupported.BackdropFilters = true
	}
	if required.NativeSurfaceFilters {
		r.scene.unsupported.NativeSurfaceFilters = true
	}
	if required.BlendModes && !SupportsBlendModes(c) {
		r.scene.unsupported.BlendModes = true
	}
	if required.PathMasks && !SupportsMasks(c) {
		r.scene.unsupported.PathMasks = true
	}
	if required.LuminanceMasks && !SupportsMasks(c) {
		r.scene.unsupported.LuminanceMasks = true
	}
	if required.CustomShaders && !SupportsCustomShaders(c) {
		r.scene.unsupported.CustomShaders = true
	}
	if required.ProjectiveTransforms && !SupportsProjectiveTransforms(c) {
		r.scene.unsupported.ProjectiveTransforms = true
	}
	if sink := r.sceneSink; sink != nil {
		sink(r.scene)
	}
	replayStarted := time.Now()
	r.scene.Replay(c)
	r.frameTelemetry.Replay += time.Since(replayStarted)
	r.frameTelemetry.SceneNodes = r.scene.NodeCount()
	r.frameTelemetry.SceneCommands = r.scene.CommandCount()
	r.enforceSceneCacheBudget()
}

func (r *viewRoot) registerFrameSync(v *View, sync frameSynchronizer) {
	if r == nil || v == nil || sync == nil {
		return
	}
	if r.frameSyncViews == nil {
		r.frameSyncViews = make(map[*View]frameSynchronizer)
	}
	r.frameSyncViews[v] = sync
}

func (r *viewRoot) unregisterFrameSync(v *View) {
	if r != nil && r.frameSyncViews != nil {
		delete(r.frameSyncViews, v)
	}
}

func (r *viewRoot) syncFrameViews() {
	for view, sync := range r.frameSyncViews {
		if view == nil || view.root != r {
			delete(r.frameSyncViews, view)
			continue
		}
		sync.syncFrame()
	}
}

func (r *viewRoot) buildFrameSnapshot(c Canvas) *frameSnapshot {
	if r == nil || c == nil {
		return nil
	}
	snapshot := &frameSnapshot{}
	buildStarted := time.Now()
	measure := r.cachedMeasureCanvas()
	if !r.transparentBackground {
		recorder := &recordCanvas{measure: measure}
		t := themeOf(r.ctx)
		recorder.DrawRect(Rect{Right: r.width, Bottom: r.height}, Paint{Color: t.Background})
		snapshot.background = recorder.commands
	}
	stats := &sceneBuildStats{}
	if r.content != nil {
		snapshot.content = r.content.sceneNode.build(r.content, measure, stats)
	}
	if r.toast != nil {
		snapshot.toast = r.toast.sceneNode.build(r.toast, measure, stats)
	}
	for _, entry := range r.overlays {
		if item := entry.view.sceneNode.build(entry.view, measure, stats); item != nil {
			snapshot.overlays = append(snapshot.overlays, item)
		}
	}
	foreground := &recordCanvas{measure: measure}
	foregroundStarted := time.Now()
	r.drawFocus(foreground)
	r.drawTooltip(foreground)
	snapshot.foreground = foreground.commands
	foregroundDuration := time.Since(foregroundStarted)
	r.frameTelemetry.CompositionCount += stats.composedNodes
	r.frameTelemetry.RecordedNodes += stats.recordedNodes
	r.frameTelemetry.ReusedNodes += stats.reusedNodes
	recordDuration := stats.recordDuration + foregroundDuration
	r.frameTelemetry.Record += recordDuration
	assembleDuration := time.Since(buildStarted) - recordDuration
	if assembleDuration > 0 {
		r.frameTelemetry.Assemble += assembleDuration
	}
	return snapshot
}

func frameKind(layout bool) FrameKind {
	if layout {
		return FrameStructural
	}
	return FramePaint
}

func (r *viewRoot) drawFocus(c Canvas) {
	if !r.active || r.focus == nil || !r.focus.focusVisible || !r.focus.IsShown() || r.focus.isDisabled() {
		return
	}
	t := themeOf(r.ctx)
	width := t.FocusRingWidth
	if width <= 0 {
		width = 2
	}
	offset := t.FocusRingOffset
	b := r.focus.absoluteBounds().Inflate(offset + width/2)
	radius := r.focus.resolvedRadius() + offset + width/2
	c.DrawRoundRect(b, radius, Paint{Color: t.Focus, StrokeWidth: width})
}

func (r *viewRoot) drawTooltip(c Canvas) {
	if r == nil || c == nil || !r.tooltipVisible || r.tooltipText == "" {
		return
	}
	if r.tooltipTarget != nil && r.tooltipTarget.root != r {
		return
	}
	t := themeOf(r.ctx)
	p := Paint{Color: t.Text, TextSize: t.fontSize(), Align: Start}
	line := c.MeasureText(r.tooltipText, p)
	if line.Height <= 0 {
		line.Height = p.TextSize * 1.4
	}
	const pad = 6
	w := line.Width + pad*2
	h := line.Height + pad*2
	x := r.mouseX + 12
	y := r.mouseY + 18
	if x+w > r.width && r.width > w+2 {
		x = r.width - w - 2
	}
	if y+h > r.height && r.height > h+2 {
		y = r.height - h - 2
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	box := Rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
	c.DrawRoundRect(box, 4, Paint{Color: t.Surface})
	c.DrawRoundRect(box, 4, Paint{Color: t.Border, StrokeWidth: 1})
	c.DrawText(r.tooltipText, x+pad, y+pad+line.Height*0.8, p)
}

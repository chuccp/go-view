package view

import (
	"cmp"
	"slices"
	"time"
	"unsafe"
)

type sceneBuildStats struct {
	composedNodes  int
	recordedNodes  int
	reusedNodes    int
	recordDuration time.Duration
}

type frameSnapshot struct {
	background []drawCommand
	foreground []drawCommand
	content    *sceneSnapshot
	toast      *sceneSnapshot
	overlays   []*sceneSnapshot
}

func (s *frameSnapshot) replay(canvas Canvas) {
	if s == nil || canvas == nil {
		return
	}
	replayCommands(canvas, s.background)
	s.content.replay(canvas)
	s.toast.replay(canvas)
	for _, overlay := range s.overlays {
		overlay.replay(canvas)
	}
	replayCommands(canvas, s.foreground)
}

func (s *frameSnapshot) commandCount() int {
	if s == nil {
		return 0
	}
	count := len(s.background) + len(s.foreground)
	count += s.content.commandCount()
	count += s.toast.commandCount()
	for _, overlay := range s.overlays {
		count += overlay.commandCount()
	}
	return count
}

func (s *frameSnapshot) nodeCount() int {
	if s == nil {
		return 0
	}
	count := s.content.nodeCount() + s.toast.nodeCount()
	for _, overlay := range s.overlays {
		count += overlay.nodeCount()
	}
	return count
}

func (s *frameSnapshot) requiredCapabilities() FrameCapabilities {
	if s == nil {
		return FrameCapabilities{}
	}
	var required FrameCapabilities
	collectCommandCapabilities(s.background, &required)
	collectCommandCapabilities(s.foreground, &required)
	s.content.collectCapabilities(&required)
	s.toast.collectCapabilities(&required)
	for _, overlay := range s.overlays {
		overlay.collectCapabilities(&required)
	}
	return required
}

type sceneChildSnapshot struct {
	x     float32
	y     float32
	clipX bool
	clipY bool
	node  *sceneSnapshot
}

func (s *sceneSnapshot) collectCapabilities(required *FrameCapabilities) {
	if s == nil || required == nil {
		return
	}
	if len(s.filters) > 0 {
		required.ContentFilters = true
		if s.hasNativeSurface {
			required.NativeSurfaceFilters = true
		}
	}
	if s.blendMode != BlendNormal {
		required.BlendModes = true
	}
	if s.mask != nil {
		if s.mask.Path != nil {
			required.PathMasks = true
		}
		if s.mask.Luminance != nil {
			required.LuminanceMasks = true
		}
		if s.mask.Path == nil && s.mask.Luminance == nil {
			required.PathMasks = true
		}
	}
	if s.shader != nil {
		required.CustomShaders = true
	}
	if s.projection != nil && !s.projection.IsAffine() {
		required.ProjectiveTransforms = true
	}
	collectCommandCapabilities(s.commands, required)
	collectCommandCapabilities(s.overlay, required)
	for _, child := range s.children {
		child.node.collectCapabilities(required)
	}
}

func collectCommandCapabilities(commands []drawCommand, required *FrameCapabilities) {
	if required == nil {
		return
	}
	for _, command := range commands {
		if command.kind == commandBeginFilter && len(command.filters) > 0 {
			required.ContentFilters = true
		}
		if command.kind == commandBackdropFilter && len(command.filters) > 0 {
			required.BackdropFilters = true
			return
		}
	}
}

// SceneCacheStats describes retained immutable scene fragments.
type SceneCacheStats struct {
	Nodes    int
	Commands int
	Bytes    int
}

// sceneSnapshot is an immutable node composition. A new snapshot shares clean
// descendants with snapshots already held by a renderer.
type sceneSnapshot struct {
	commands         []drawCommand
	overlay          []drawCommand
	children         []sceneChildSnapshot
	bounds           Rect
	padding          Insets
	contentClip      Rect
	clipPath         *Path
	clipRounded      bool
	clipRadii        CornerRadii
	filters          []Filter
	filterBounds     Rect
	transform        Matrix
	projection       *ProjectiveMatrix
	viewBounds       Rect
	blendMode        BlendMode
	mask             *ViewMask
	shader           *CustomShader
	alpha            float32
	hasFreePosition  bool
	hasNativeSurface bool
}

func (s *sceneSnapshot) replay(canvas Canvas) {
	s.replayWorld(canvas, IdentityMatrix())
}

func (s *sceneSnapshot) replayWorld(canvas Canvas, parentMatrix Matrix) {
	if s == nil || canvas == nil {
		return
	}
	world := parentMatrix.Multiply(s.transform)
	transformed := world.TransformRect(s.bounds)
	projective := s.projection != nil && !s.projection.IsAffine()
	if !projective {
		if clipped, ok := canvas.(ClipBoundsCanvas); ok && !rectsIntersect(clipped.ClipBounds(), transformed) {
			return
		}
	}
	canvas.Save()
	if projective {
		ApplyProjectiveTransform(canvas, *s.projection)
	} else {
		canvas.Transform(s.transform)
	}
	canvas.Alpha(s.alpha)
	filterCanvas, filtering := canvas.(FilterCanvas)
	filtering = filtering && len(s.filters) > 0
	if filtering {
		filterCanvas.BeginFilter(s.filterBounds, cloneFilters(s.filters))
	}
	finishFilter := func() {
		if filtering {
			filterCanvas.EndFilter()
		}
	}
	needsLayer := s.blendMode != BlendNormal || s.mask != nil || s.shader != nil
	layerCanvas, layering := canvas.(LayerCanvas)
	layering = layering && needsLayer
	layerBounds := s.filterBounds
	if layering {
		layerCanvas.BeginLayer(layerBounds, LayerOptions{
			BlendMode:    s.blendMode,
			Mask:         s.mask.Clone(),
			MaskBounds:   s.viewBounds,
			SeedBackdrop: hasCommandKind(s.commands, commandBackdropFilter),
		})
	}
	finishLayer := func() {
		if !layering {
			return
		}
		if s.shader != nil {
			if shaderCanvas, ok := canvas.(ShaderCanvas); ok {
				shaderCanvas.ApplyShader(layerBounds, *s.shader.Clone())
			}
		}
		layerCanvas.EndLayer()
	}
	replayCommands(canvas, s.commands)
	if len(s.children) == 0 && len(s.overlay) == 0 {
		finishFilter()
		finishLayer()
		canvas.Restore()
		return
	}
	canvas.Save()
	canvas.Translate(s.padding.Left, s.padding.Top)
	contentWorld := world.Multiply(TranslationMatrix(s.padding.Left, s.padding.Top))
	for _, child := range s.children {
		canvas.Save()
		if (child.clipX || child.clipY) && s.clipPath != nil {
			ClipPath(canvas, s.clipPath)
		}
		switch {
		case child.clipX && child.clipY && s.clipRounded && maxRadius(s.clipRadii) > 0:
			ClipRoundRectRadii(canvas, s.contentClip, s.clipRadii)
		case child.clipX && child.clipY:
			canvas.ClipRect(s.contentClip)
		case child.clipX:
			if axis, ok := canvas.(AxisClipCanvas); ok {
				axis.ClipRectAxis(s.contentClip, true)
			} else {
				canvas.ClipRect(s.contentClip)
			}
		case child.clipY:
			if axis, ok := canvas.(AxisClipCanvas); ok {
				axis.ClipRectAxis(s.contentClip, false)
			} else {
				canvas.ClipRect(s.contentClip)
			}
		}
		canvas.Translate(child.x, child.y)
		childWorld := contentWorld.Multiply(TranslationMatrix(child.x, child.y))
		child.node.replayWorld(canvas, childWorld)
		canvas.Restore()
	}
	canvas.Save()
	canvas.ClipRect(s.contentClip)
	replayCommands(canvas, s.overlay)
	canvas.Restore()
	canvas.Restore()
	finishFilter()
	finishLayer()
	canvas.Restore()
}

func (s *sceneSnapshot) commandCount() int {
	if s == nil {
		return 0
	}
	count := len(s.commands) + len(s.overlay)
	for _, child := range s.children {
		count += child.node.commandCount()
	}
	return count
}

func (s *sceneSnapshot) nodeCount() int {
	if s == nil {
		return 0
	}
	count := 1
	for _, child := range s.children {
		count += child.node.nodeCount()
	}
	return count
}

func replayCommands(canvas Canvas, commands []drawCommand) {
	if canvas == nil || len(commands) == 0 {
		return
	}
	recorder := &recordCanvas{commands: commands}
	recorder.replay(canvas)
}

func hasCommandKind(commands []drawCommand, kind drawCommandKind) bool {
	for _, command := range commands {
		if command.kind == kind {
			return true
		}
	}
	return false
}

func (r *viewRoot) sceneCacheSnapshot() (SceneCacheStats, []*View) {
	var stats SceneCacheStats
	var views []*View
	walk := func(root *View) {
		walkTree(root, func(v *View) {
			snapshot := v.sceneNode.snapshot
			if snapshot == nil {
				return
			}
			stats.Nodes++
			stats.Commands += len(snapshot.commands) + len(snapshot.overlay)
			stats.Bytes += commandMemory(snapshot.commands)
			stats.Bytes += commandMemory(snapshot.overlay)
			stats.Bytes += len(snapshot.filters) * int(unsafe.Sizeof(Filter{}))
			stats.Bytes += cap(snapshot.children) * int(unsafe.Sizeof(sceneChildSnapshot{}))
			views = append(views, v)
		})
	}
	walk(r.content)
	for _, entry := range r.overlays {
		walk(entry.view)
	}
	walk(r.toast)
	return stats, views
}

func (r *viewRoot) enforceSceneCacheBudget() {
	if r == nil || r.sceneCacheBudget <= 0 {
		return
	}
	for {
		stats, views := r.sceneCacheSnapshot()
		if stats.Bytes <= r.sceneCacheBudget || len(views) == 0 {
			return
		}
		slices.SortFunc(views, func(a, b *View) int {
			return cmp.Compare(a.sceneNode.sceneUsedAt, b.sceneNode.sceneUsedAt)
		})
		oldest := views[0]
		oldest.sceneNode.snapshot = nil
		oldest.sceneNode.sceneUsedAt = 0
		oldest.sceneNode.compositionDirty = true
	}
}

func (r *viewRoot) clearSceneCaches() {
	if r == nil {
		return
	}
	clear := func(root *View) {
		walkTree(root, func(v *View) {
			v.sceneNode.snapshot = nil
			v.sceneNode.sceneUsedAt = 0
			v.sceneNode.compositionDirty = true
			v.sceneNode.invalidate()
		})
	}
	clear(r.content)
	for _, entry := range r.overlays {
		clear(entry.view)
	}
	clear(r.toast)
}

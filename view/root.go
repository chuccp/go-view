package view

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	longPressSlop   = 6
	doubleClickGap  = 400 * time.Millisecond
	doubleClickSlop = 4
)

var (
	longPressDelay     = 500 * time.Millisecond
	defaultTooltipWait = 600 * time.Millisecond
)

// viewRoot is the internal host behind view.ViewHost. It owns the content tree,
// the refresh notification queue, focus and input.
type viewRoot struct {
	ctx         Context
	queue       *RefreshQueue
	canvas      Canvas
	paintTiming *PaintTiming

	content         *View
	width           float32
	height          float32
	pendingWidth    float32
	pendingHeight   float32
	resizePending   bool
	sceneGeneration uint64
	scene           *FrameScene
	sceneSink       func(*FrameScene)
	frameHadLayout  bool

	// overlays is a stack; the last entry is topmost and receives input.
	// overlay mirrors the topmost view for callers that only need "is any
	// overlay showing" and for the single-overlay fast path.
	overlays     []overlayEntry
	overlay      *View
	toast        *View
	dragTarget   *View
	dragAccepted bool

	focus         *View
	keyboardMode  bool
	hover         *View
	press         *View
	pointerTarget *View
	pressStartX   float32
	pressStartY   float32
	mouseX        float32
	mouseY        float32
	mouseInside   bool
	cursor        CursorShape
	cursorKnown   bool
	active        bool
	onBack        func()

	longPressSeq    int
	longPressTarget *View
	longPressDue    time.Time

	lastClickTime   time.Time
	lastClickTarget *View
	lastClickX      float32
	lastClickY      float32

	tooltipSeq     int
	tooltipTarget  *View
	tooltipVisible bool
	tooltipText    string
	tooltipDue     time.Time

	toastDeadline time.Time

	dirtyRects            []Rect
	dirtyAll              bool
	hasDirty              bool
	transparentBackground bool

	dirtyMu         sync.Mutex
	dirtyViews      map[*View]RefreshKind
	dirtyViewsSpare map[*View]RefreshKind
	invalidationSeq atomic.Uint64
	layoutBefore    map[*View]layoutGeometry
	layoutSeen      map[*View]struct{}

	stateMu      sync.Mutex
	pendingState []stateCommitter
	stateQueued  map[stateCommitter]struct{}

	announcementMu       sync.Mutex
	pendingAnnouncements []liveAnnouncement

	sceneCacheBudget             int
	sceneCacheClock              uint64
	textMeasureCache             *textMeasureCache
	frameTelemetry               FrameTelemetry
	frameDeadline                time.Duration
	pendingLayoutAnimationFrames int
	layoutAnimationNoted         bool

	animations               map[*View]*viewAnimationState
	frameSyncViews           map[*View]frameSynchronizer
	animationFramePending    bool
	animationFrameGeneration uint64
	nextAnimationToken       uint64
	animationClock           AnimationClock
	windowVisible            bool
}

// overlayEntry is one layer in the window's modal stack. Nested widgets such
// as a ComboBox inside a Dialog push a layer instead of replacing the dialog.
type overlayEntry struct {
	view                *View
	returnFocus         *View
	dismiss             func()
	cancelable          bool
	dismissOnDeactivate bool
}

func newViewRoot(ctx Context, c Canvas, width, height float32) *viewRoot {
	return &viewRoot{
		ctx:              ctx,
		queue:            NewRefreshQueue(nil),
		canvas:           c,
		width:            width,
		height:           height,
		active:           true,
		animationClock:   newMonotonicAnimationClock(),
		windowVisible:    true,
		frameDeadline:    time.Second / 60,
		textMeasureCache: newTextMeasureCache(4096),
	}
}

func (r *viewRoot) topOverlay() *overlayEntry {
	if r == nil || len(r.overlays) == 0 {
		return nil
	}
	return &r.overlays[len(r.overlays)-1]
}

func (r *viewRoot) SetContent(v ViewRef) {
	if r == nil {
		return
	}
	if v != nil && v.BaseView() == r.content {
		return
	}
	for _, entry := range r.overlays {
		closeEventSubscriptionsInTree(entry.view)
	}
	if r.toast != nil {
		closeEventSubscriptionsInTree(r.toast)
	}
	r.dismissAllOverlays()
	r.DismissToast(nil)
	r.hideTooltip()
	r.pointerTarget = nil
	r.invalidateAnimationFrames()
	if old := r.content; old != nil {
		r.content = nil
		if old.parent != nil {
			old.parent.removeChild(old)
		} else {
			r.forget(old)
			old.detachFromRoot()
		}
		closeEventSubscriptionsInTree(old)
	}
	if v == nil {
		return
	}
	base := v.BaseView()
	if base == nil {
		return
	}
	if base.parent != nil {
		base.parent.removeChild(base)
	}
	r.content = base
	base.parent = nil
	base.attachTo(r)
	r.queue.RequestLayout()
}

// Resize changes the client size in DIPs and enqueues layout.
func (r *viewRoot) Resize(width, height float32) {
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	targetWidth, targetHeight := r.width, r.height
	if r.resizePending {
		targetWidth, targetHeight = r.pendingWidth, r.pendingHeight
	}
	if targetWidth == width && targetHeight == height {
		return
	}
	r.pendingWidth, r.pendingHeight = width, height
	r.resizePending = true
	r.markFullDirty()
	r.queue.RequestLayout()
}

// SetCanvas replaces the draw target.
func (r *viewRoot) SetCanvas(c Canvas) { r.canvas = c }

// Process drains one display-frame round. Notifications added while committing
// state, laying out or painting remain pending for the next display frame.
func (r *viewRoot) Process() {
	if r == nil {
		return
	}
	r.beginFrameTelemetry()
	stateStarted := time.Now()
	r.applyPendingResize()
	kind := r.queue.Take()
	r.processStates()
	r.processTimers()
	r.processDirtyViews()
	if !r.hasPendingStates() {
		kind |= r.queue.Take()
	}
	r.frameTelemetry.StateCommit += time.Since(stateStarted)
	defer r.processAnnouncements()
	if kind == 0 {
		return
	}
	r.frameHadLayout = kind&RefreshLayout != 0
	if kind&RefreshLayout != 0 {
		r.layoutNow()
	}
	if kind != 0 {
		r.drawNow()
	}
	r.frameHadLayout = false
}

func (r *viewRoot) beginFrameTelemetry() {
	if r != nil {
		layoutAnimationFrames := r.pendingLayoutAnimationFrames
		r.pendingLayoutAnimationFrames = 0
		r.frameTelemetry = FrameTelemetry{
			Deadline:              r.frameDeadline,
			LayoutAnimationFrames: layoutAnimationFrames,
		}
		r.layoutAnimationNoted = false
	}
}

func (r *viewRoot) noteLayoutAnimation() {
	if r == nil || r.layoutAnimationNoted {
		return
	}
	r.layoutAnimationNoted = true
	r.pendingLayoutAnimationFrames++
}

func (r *viewRoot) applyPendingResize() {
	if r == nil || !r.resizePending {
		return
	}
	r.width, r.height = r.pendingWidth, r.pendingHeight
	r.resizePending = false
	r.markFullDirty()
}

func (r *viewRoot) layoutNow() {
	started := time.Now()
	defer func() {
		if r.paintTiming != nil {
			r.paintTiming.Layout += time.Since(started)
		}
	}()
	before := r.captureLayoutGeometry()
	measureCanvas := r.cachedMeasureCanvas()
	r.frameTelemetry.LayoutCount++
	measureStarted := time.Now()
	r.remeasureRelayoutBoundaries(measureCanvas)
	if r.content != nil {
		r.content.measure(measureCanvas, MakeMeasureSpec(r.width, MeasureExactly), MakeMeasureSpec(r.height, MeasureExactly))
	}
	for _, entry := range r.overlays {
		entry.view.measure(measureCanvas, MakeMeasureSpec(r.width, MeasureExactly), MakeMeasureSpec(r.height, MeasureExactly))
	}
	if r.toast != nil {
		widthSpec := MakeMeasureSpec(max(r.width-24, 1), MeasureAtMost)
		heightSpec := MakeMeasureSpec(max(r.height-24, 1), MeasureAtMost)
		r.toast.measure(measureCanvas, widthSpec, heightSpec)
	}
	r.frameTelemetry.Measure += time.Since(measureStarted)
	layoutStarted := time.Now()
	if r.content != nil {
		r.content.layout(Rect{Right: r.width, Bottom: r.height})
	}
	for _, entry := range r.overlays {
		entry.view.layout(Rect{Right: r.width, Bottom: r.height})
	}
	if r.toast != nil {
		left := (r.width - r.toast.measuredW) / 2
		top := r.height - r.toast.measuredH - 16
		r.toast.layout(Rect{
			Left: left, Top: top,
			Right:  left + r.toast.measuredW,
			Bottom: top + r.toast.measuredH,
		})
	}
	r.frameTelemetry.Layout += time.Since(layoutStarted)
	compositionStarted := time.Now()
	r.applyLayoutDamage(before)
	r.frameTelemetry.Assemble += time.Since(compositionStarted)
}

func (r *viewRoot) remeasureRelayoutBoundaries(canvas Canvas) {
	remeasure := func(root *View) {
		walkTree(root, func(v *View) {
			if v.relayoutBoundary && v.layoutDirty && !v.measured {
				v.measure(canvas, v.lastWidthSpec, v.lastHeightSpec)
			}
		})
	}
	remeasure(r.content)
	for _, entry := range r.overlays {
		remeasure(entry.view)
	}
	remeasure(r.toast)
}

func (r *viewRoot) cachedMeasureCanvas() Canvas {
	if r == nil {
		return nil
	}
	if r.canvas == nil || r.textMeasureCache == nil {
		return r.canvas
	}
	return &cachedMeasureCanvas{Canvas: r.canvas, cache: r.textMeasureCache}
}

type layoutGeometry struct {
	bounds      Rect
	contentClip Rect
	padding     Insets
	width       float32
	height      float32
	layoutDirty bool
}

func (r *viewRoot) captureLayoutGeometry() map[*View]layoutGeometry {
	if r.layoutBefore == nil {
		r.layoutBefore = make(map[*View]layoutGeometry)
	} else {
		clear(r.layoutBefore)
	}
	geometry := r.layoutBefore
	capture := func(root *View) {
		walkTree(root, func(v *View) {
			geometry[v] = layoutGeometry{
				bounds:      v.absoluteBounds(),
				contentClip: v.contentRect(),
				padding:     v.padding,
				width:       v.measuredW,
				height:      v.measuredH,
				layoutDirty: v.layoutSelfDirty,
			}
		})
	}
	capture(r.content)
	for _, entry := range r.overlays {
		capture(entry.view)
	}
	capture(r.toast)
	return geometry
}

func (r *viewRoot) applyLayoutDamage(before map[*View]layoutGeometry) {
	if r.layoutSeen == nil {
		r.layoutSeen = make(map[*View]struct{}, len(before))
	} else {
		clear(r.layoutSeen)
	}
	seen := r.layoutSeen
	apply := func(root *View) {
		walkTree(root, func(v *View) {
			seen[v] = struct{}{}
			current := layoutGeometry{
				bounds:      v.absoluteBounds(),
				contentClip: v.contentRect(),
				padding:     v.padding,
				width:       v.measuredW,
				height:      v.measuredH,
			}
			previous, existed := before[v]
			selfChanged := !existed || previous.bounds != current.bounds ||
				previous.width != current.width || previous.height != current.height ||
				previous.padding != current.padding || previous.contentClip != current.contentClip ||
				previous.layoutDirty
			if selfChanged {
				r.startLayoutTransition(v, previous, current, existed)
				if existed {
					r.addDirtyRect(previous.bounds)
				}
				r.addDirtyRect(current.bounds)
			}
			if !selfChanged {
				v.invalidateSceneComposition()
			} else {
				v.invalidateScene()
			}
		})
	}
	apply(r.content)
	for _, entry := range r.overlays {
		apply(entry.view)
	}
	apply(r.toast)
	for v, previous := range before {
		if _, ok := seen[v]; !ok {
			r.addDirtyRect(previous.bounds)
		}
	}
	clear(before)
	clear(seen)
}

func (r *viewRoot) startLayoutTransition(
	v *View,
	previous, current layoutGeometry,
	existed bool,
) {
	if r == nil || v == nil || r.ctx == nil || v.Theme().Motion.Reduced {
		return
	}
	transition := v.effectiveLayoutTransition()
	if transition == nil {
		return
	}
	base := v.transformSnapshot()
	if !existed {
		start := base
		start.Alpha = 0
		start.TranslationY += max(transition.AppearOffsetY, 0)
		v.SetTransform(start)
		v.Animate().
			Alpha(base.Alpha).
			TranslationY(base.TranslationY).
			SetDuration(transition.AppearDuration).
			SetInterpolator(transition.Interpolator).
			Start()
		return
	}
	dx := previous.bounds.Left - current.bounds.Left
	dy := previous.bounds.Top - current.bounds.Top
	if absf(dx) < 0.01 && absf(dy) < 0.01 {
		return
	}
	start := base
	start.TranslationX += dx
	start.TranslationY += dy
	v.SetTransform(start)
	v.Animate().
		TranslationX(base.TranslationX).
		TranslationY(base.TranslationY).
		SetDuration(transition.ChangeDuration).
		SetInterpolator(transition.Interpolator).
		Start()
}

func (r *viewRoot) focusWithin(v *View) bool {
	if r == nil || r.focus == nil || v == nil {
		return false
	}
	return walkAncestors(r.focus, func(n *View) bool { return n == v })
}

func (r *viewRoot) forget(v *View) {
	if r == nil || v == nil {
		return
	}
	contains := func(target *View) bool {
		return isWithinView(target, v)
	}
	if r.focus != nil && contains(r.focus) {
		r.setFocus(nil, false)
	}
	if r.hover != nil && contains(r.hover) {
		r.hover.hovered = false
		r.hover = nil
	}
	if r.press != nil && contains(r.press) {
		r.press.pressed = false
		r.press.clearRipple()
		r.press = nil
	}
	r.stopAnimationsIn(v, nil)
}

func (r *viewRoot) setActive(active bool) {
	if r == nil || r.active == active {
		return
	}
	r.active = active
	if !active {
		r.composition("", 0)
		r.dismissTransientOverlays()
		r.hideTooltip()
		if r.press != nil {
			r.press.pressed = false
			r.press.clearRipple()
			r.press.markInteractionChanged()
			r.press = nil
		}
		if r.hover != nil {
			r.hover.hovered = false
			r.hover.clearRipple()
			r.hover.markInteractionChanged()
			r.hover = nil
		}
		// Do not touch the global cursor while another window may own it.
		r.cursor = CursorDefault
		r.cursorKnown = false
		walkTree(r.content, func(v *View) {
			if v.hovered || v.pressed {
				v.hovered = false
				v.pressed = false
				v.markInteractionChanged()
			}
		})
	}
	r.queue.Invalidate()
}

func (r *viewRoot) setBackHandler(fn func()) { r.onBack = fn }

func (r *viewRoot) notifyWindowVisibility(visible bool) {
	r.setAnimationWindowVisible(visible)
	var walk func(v *View)
	walk = func(v *View) {
		if v == nil {
			return
		}
		if h, ok := v.content.(WindowVisibilityHandler); ok {
			h.OnWindowVisibilityChanged(v, visible)
		}
		for _, child := range v.children {
			walk(child)
		}
	}
	walk(r.content)
	for _, entry := range r.overlays {
		walk(entry.view)
	}
}

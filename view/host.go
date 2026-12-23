package view

import "time"

// PaintTiming is the time spent in the retained view pipeline for one paint.
type PaintTiming struct {
	Layout time.Duration
	Draw   time.Duration
	Total  time.Duration
}

// ViewHost is the view-side integration point used by the Window layer. It
// owns a retained view tree, the refresh queue, focus and input routing. The
// Window layer supplies the Context, the client size and a wake callback; it
// never needs access to viewRoot internals.
type ViewHost struct {
	root            *viewRoot
	painted         bool
	lastPaintTiming PaintTiming
	lastTelemetry   FrameTelemetry
	frameObservers  map[uint64]frameObserver
	nextObserverID  uint64
}

type frameObserver struct {
	owner ViewRef
	fn    func()
}

// AddFrameObserver registers fn to run after each completed frame while owner
// remains attached. The returned function unregisters it early. Observers are
// intended for development tools: their mutations schedule a normal follow-up
// frame, so callers should avoid changing state unless the visible result
// differs.
func (h *ViewHost) AddFrameObserver(owner ViewRef, fn func()) func() {
	if h == nil || h.root == nil || owner == nil || fn == nil {
		return func() {}
	}
	h.nextObserverID++
	id := h.nextObserverID
	if h.frameObservers == nil {
		h.frameObservers = make(map[uint64]frameObserver)
	}
	h.frameObservers[id] = frameObserver{owner: owner, fn: fn}
	return func() {
		if h != nil && h.frameObservers != nil {
			delete(h.frameObservers, id)
		}
	}
}

// NewViewHost creates a host for a window's content. wake is called when the
// refresh queue becomes non-empty; pass nil for headless use.
func NewViewHost(ctx Context, width, height float32, wake func()) *ViewHost {
	root := newViewRoot(ctx, nil, width, height)
	if wake != nil {
		root.queue.SetWake(wake)
	}
	return &ViewHost{root: root}
}

// SetContext replaces the Context used by the host and its retained state.
// The Window layer uses this when a Window instance is recreated in place.
func (h *ViewHost) SetContext(ctx Context) {
	if h != nil && h.root != nil {
		h.root.ctx = ctx
		h.ClearTextMeasureCache()
	}
}

// SetContentView replaces the content tree. The old tree is detached.
func (h *ViewHost) SetContentView(v ViewRef) {
	if h != nil && h.root != nil {
		h.root.SetContent(v)
	}
}

// Content returns the current content root, or nil.
func (h *ViewHost) Content() *View {
	if h == nil || h.root == nil {
		return nil
	}
	return h.root.content
}

// Resize changes the client area in DIPs.
func (h *ViewHost) Resize(width, height float32) {
	if h != nil && h.root != nil {
		h.root.Resize(width, height)
	}
}

// Paint drains pending refresh notifications and paints using c. When nothing
// is pending it still paints the current tree, which is what an OS paint
// message needs after the window is uncovered.
func (h *ViewHost) Paint(c Canvas) {
	h.paintFrame(c)
}

// BuildFrame processes pending state, layouts when needed, and returns the
// latest immutable scene snapshot. c is used for text measurement and immediate
// replay; callers may pass a measure-only Canvas when another thread will
// consume the returned scene.
func (h *ViewHost) BuildFrame(c Canvas) *FrameScene {
	h.paintFrame(c)
	return h.LastFrameScene()
}

func (h *ViewHost) paintFrame(c Canvas) {
	if h == nil || h.root == nil {
		return
	}
	r := h.root
	old := r.canvas
	r.canvas = c
	started := time.Now()
	timing := PaintTiming{}
	r.paintTiming = &timing
	if r.queue.Pending() == 0 {
		if r.scene != nil {
			r.beginFrameTelemetry()
			replayStarted := time.Now()
			r.scene.Replay(c)
			r.frameTelemetry.Replay = time.Since(replayStarted)
			r.frameTelemetry.SceneNodes = r.scene.NodeCount()
			r.frameTelemetry.SceneCommands = r.scene.CommandCount()
			r.paintTiming = nil
			timing.Total = time.Since(started)
			h.lastPaintTiming = timing
			h.finishTelemetry(timing.Total)
			r.canvas = old
			h.painted = true
			h.notifyFrameObservers()
			return
		}
		r.drawNow()
	} else {
		r.Process()
	}
	r.paintTiming = nil
	timing.Total = time.Since(started)
	h.lastPaintTiming = timing
	h.finishTelemetry(timing.Total)
	r.canvas = old
	h.painted = true
	h.notifyFrameObservers()
}

func (h *ViewHost) notifyFrameObservers() {
	if h == nil || h.root == nil || len(h.frameObservers) == 0 {
		return
	}
	// Keep callbacks UI-thread ordered. An observer that mutates the tree
	// queues another frame, which is processed after these callbacks return.
	for id, observer := range h.frameObservers {
		if observer.owner == nil || observer.owner.BaseView() == nil ||
			!observer.owner.BaseView().IsAttached() {
			delete(h.frameObservers, id)
			continue
		}
		observer.fn()
	}
}

func (h *ViewHost) finishTelemetry(total time.Duration) {
	if h == nil || h.root == nil {
		return
	}
	h.root.frameTelemetry.Total = total
	h.root.frameTelemetry.Jank = h.root.frameTelemetry.Deadline > 0 &&
		total > h.root.frameTelemetry.Deadline
	h.lastTelemetry = h.root.frameTelemetry.Clone()
}

// LastPaintTiming reports the most recent layout and draw durations.
func (h *ViewHost) LastPaintTiming() PaintTiming {
	if h == nil {
		return PaintTiming{}
	}
	return h.lastPaintTiming
}

// LastFrameTelemetry returns the phase and cache counters for the latest frame.
func (h *ViewHost) LastFrameTelemetry() FrameTelemetry {
	if h == nil {
		return FrameTelemetry{}
	}
	return h.lastTelemetry
}

// SetFrameDeadline sets the target duration used for Jank reporting.
func (h *ViewHost) SetFrameDeadline(deadline time.Duration) {
	if h != nil && h.root != nil {
		h.root.frameDeadline = max(deadline, 0)
	}
}

// TextMeasureCacheStats reports shaping and measurement cache activity.
func (h *ViewHost) TextMeasureCacheStats() TextMeasureCacheStats {
	if h == nil || h.root == nil {
		return TextMeasureCacheStats{}
	}
	return h.root.textMeasureCache.stats()
}

// ClearTextMeasureCache resets cached text measurements.
func (h *ViewHost) ClearTextMeasureCache() {
	if h != nil && h.root != nil {
		h.root.textMeasureCache = newTextMeasureCache(4096)
	}
}

// SetTextMeasureCacheSize changes the text measurement entry limit.
func (h *ViewHost) SetTextMeasureCacheSize(maxEntries int) {
	if h != nil && h.root != nil {
		h.root.textMeasureCache = newTextMeasureCache(maxEntries)
	}
}

// LastFrameScene returns the latest immutable scene snapshot published by the
// UI thread. It is nil before the first paint.
func (h *ViewHost) LastFrameScene() *FrameScene {
	if h == nil || h.root == nil {
		return nil
	}
	return h.root.scene
}

// SetFrameSceneSink receives each published immutable scene on the UI thread.
// The callback must return quickly and must not access the View tree.
func (h *ViewHost) SetFrameSceneSink(sink func(*FrameScene)) {
	if h != nil && h.root != nil {
		h.root.sceneSink = sink
	}
}

// RunFrame advances all active state-driven animations by one display frame.
func (h *ViewHost) RunFrame() bool {
	if h == nil || h.root == nil {
		return false
	}
	return h.root.runFrame()
}

// NeedsFrame reports whether visual state still requires display frames.
func (h *ViewHost) NeedsFrame() bool {
	return h != nil && h.root != nil && h.root.hasRunningAnimation()
}

// NeedsPaint reports whether the retained view tree has changed since its last
// successful paint. Renderers may use this to reuse a previous frame instead of
// walking the complete view tree again.
func (h *ViewHost) NeedsPaint() bool {
	return h == nil || h.root == nil || !h.painted || h.root.queue.Pending() != 0
}

// PendingRefresh reports whether layout/draw notifications remain queued after
// the last Paint call.
func (h *ViewHost) PendingRefresh() bool {
	return h != nil && h.root != nil && h.root.queue.Pending() != 0
}

// RequestLayout asks for a full layout pass. View setters normally do this
// automatically; this is for a custom control that changed state without
// touching a View setter.
func (h *ViewHost) RequestLayout() {
	if h != nil && h.root != nil {
		h.root.markFullDirty()
		h.root.queue.RequestLayout()
	}
}

// Invalidate asks for a repaint without a layout pass.
func (h *ViewHost) Invalidate() {
	if h != nil && h.root != nil {
		h.root.markFullDirty()
		h.root.queue.Invalidate()
	}
}

// DirtyRect returns the current DIP dirty region, if the pending paint only
// needs to update a bounded area.
func (h *ViewHost) DirtyRect() (Rect, bool) {
	if h == nil || h.root == nil {
		return Rect{}, false
	}
	return h.root.dirtyBounds()
}

// SetInvalidationWake replaces the refresh wake callback. partial is true only
// when the pending paint can preserve pixels outside rect.
func (h *ViewHost) SetInvalidationWake(fn func(Rect, bool)) {
	if h == nil || h.root == nil {
		return
	}
	h.root.queue.SetWake(func() {
		if fn == nil {
			return
		}
		// The wake callback can run on a producer goroutine. Tree dirty-region
		// state belongs to the UI thread, so request a full native invalidation
		// and compute partial regions during Paint.
		fn(Rect{}, false)
	})
}

// SetSceneCacheBudget limits retained immutable scene fragments. Zero is
// unlimited; least-recently-used fragments are evicted when over budget.
func (h *ViewHost) SetSceneCacheBudget(bytes int) {
	if h == nil || h.root == nil {
		return
	}
	if bytes < 0 {
		bytes = 0
	}
	h.root.sceneCacheBudget = bytes
	h.root.enforceSceneCacheBudget()
}

// SceneCacheStats returns immutable scene fragment statistics.
func (h *ViewHost) SceneCacheStats() SceneCacheStats {
	if h == nil || h.root == nil {
		return SceneCacheStats{}
	}
	stats, _ := h.root.sceneCacheSnapshot()
	return stats
}

// ClearSceneCaches drops retained fragments while keeping published scenes
// alive for renderers that already hold them.
func (h *ViewHost) ClearSceneCaches() {
	if h != nil && h.root != nil {
		h.root.clearSceneCaches()
	}
}

// SetBackgroundTransparent controls whether the root fills the window with the
// theme background. Transparent windows set it so untouched pixels keep their
// alpha from the renderer's zeroed surface. It queues a full repaint.
func (h *ViewHost) SetBackgroundTransparent(transparent bool) {
	if h == nil || h.root == nil || h.root.transparentBackground == transparent {
		return
	}
	h.root.transparentBackground = transparent
	h.root.markFullDirty()
	h.root.queue.Invalidate()
}

// SetActive controls whether focus rings are drawn and whether hover/press
// state is retained. It is true only while the Window is Active.
func (h *ViewHost) SetActive(active bool) {
	if h != nil && h.root != nil {
		h.root.setActive(active)
	}
}

// NotifyThemeChanged re-applies theme-derived widget values and queues a full
// layout/draw pass. The Window layer calls it after replacing its theme.
func (h *ViewHost) NotifyThemeChanged() {
	if h == nil || h.root == nil {
		return
	}
	theme := themeOf(h.root.ctx)
	h.ClearTextMeasureCache()
	if theme.Motion.Reduced {
		h.root.finishAnimations(AnimationFinishReducedMotion)
	}
	walkTree(h.root.content, func(v *View) {
		v.reapplyThemeConfig()
		if handler, ok := v.content.(ThemeHandler); ok {
			handler.OnThemeChanged(v, theme)
		}
		v.resolveVisualStyle()
	})
	for _, entry := range h.root.overlays {
		walkTree(entry.view, func(v *View) {
			v.reapplyThemeConfig()
			if handler, ok := v.content.(ThemeHandler); ok {
				handler.OnThemeChanged(v, theme)
			}
			v.resolveVisualStyle()
		})
	}
	h.root.queue.RequestLayout()
}

// NotifyWindowVisibility tells custom views that the native window became
// visible or hidden. It does not affect layout or input.
func (h *ViewHost) NotifyWindowVisibility(visible bool) {
	if h != nil && h.root != nil {
		h.root.notifyWindowVisibility(visible)
	}
}

// AnimateContent plays a configured @anim resource on the window content.
// reverse uses the same visual tracks in the opposite direction.
func (h *ViewHost) AnimateContent(
	animation *WindowAnimation,
	reverse bool,
	onEnd func(),
) bool {
	if h == nil || h.root == nil || h.root.content == nil || animation == nil {
		return false
	}
	animation.start(h.root.content, reverse, onEnd)
	return true
}

// AnimateWindow uses the Theme windowAnimationStyle and its enter/exit
// references. It only animates visuals; native window size and focus are not
// changed.
func (h *ViewHost) AnimateWindow(enter bool, onEnd func()) bool {
	if h == nil || h.root == nil || h.root.content == nil || h.root.ctx == nil {
		return false
	}
	animation := defaultDialogWindowAnimation(enter)
	if resources := h.root.ctx.Resources(); resources != nil {
		animation = resources.windowAnimation(h.root.ctx, enter)
	}
	return h.AnimateContent(animation, false, onEnd)
}

// SetBackHandler installs the handler called for the default Escape action.
func (h *ViewHost) SetBackHandler(fn func()) {
	if h != nil && h.root != nil {
		h.root.setBackHandler(fn)
	}
}

// ShowOverlay displays v as a full-window modal overlay. Input is routed only
// to the overlay until it is dismissed.
func (h *ViewHost) ShowOverlay(v ViewRef) bool {
	return h != nil && h.root != nil && h.root.ShowOverlay(v)
}

// DismissOverlay removes the topmost modal overlay.
func (h *ViewHost) DismissOverlay() {
	if h != nil && h.root != nil {
		h.root.DismissOverlay()
	}
}

// DismissOverlayView removes v and every overlay above it. It reports whether
// v was an overlay of this host.
func (h *ViewHost) DismissOverlayView(v ViewRef) bool {
	return h != nil && h.root != nil && h.root.DismissOverlayView(v)
}

// OverlayCount reports how many modal layers are showing.
func (h *ViewHost) OverlayCount() int {
	if h == nil || h.root == nil {
		return 0
	}
	return len(h.root.overlays)
}

// ShowToast displays a non-modal transient view.
func (h *ViewHost) ShowToast(v ViewRef, duration time.Duration) bool {
	return h != nil && h.root != nil && h.root.ShowToast(v, duration)
}

// DismissToast removes v if it is the current toast.
func (h *ViewHost) DismissToast(v ViewRef) {
	if h == nil || h.root == nil || v == nil {
		return
	}
	h.root.DismissToast(v.BaseView())
}

// SetOverlayDismissHandler installs the overlay dismissal callback.
func (h *ViewHost) SetOverlayDismissHandler(fn func()) {
	if h != nil && h.root != nil {
		h.root.SetOverlayDismissHandler(fn)
	}
}

// SetOverlayCancelable controls whether Escape dismisses the overlay.
func (h *ViewHost) SetOverlayCancelable(cancelable bool) {
	if h != nil && h.root != nil {
		h.root.SetOverlayCancelable(cancelable)
	}
}

// SetOverlayDismissOnDeactivate controls whether the topmost modal layer is
// removed when the Window loses activation.
func (h *ViewHost) SetOverlayDismissOnDeactivate(dismiss bool) {
	if h != nil && h.root != nil {
		h.root.SetOverlayDismissOnDeactivate(dismiss)
	}
}

// HasOverlay reports whether a modal overlay is showing.
func (h *ViewHost) HasOverlay() bool {
	return h != nil && h.root != nil && h.root.HasOverlay()
}

// MouseMove routes a pointer move in window DIP coordinates.
func (h *ViewHost) MouseMove(x, y float32) {
	if h != nil && h.root != nil {
		h.root.mouseMove(x, y)
	}
}

// MouseLeave clears hover state.
func (h *ViewHost) MouseLeave() {
	if h != nil && h.root != nil {
		h.root.mouseLeave()
	}
}

// MouseDown routes a button press in window DIP coordinates.
func (h *ViewHost) MouseDown(x, y float32, button MouseButton) {
	if h != nil && h.root != nil {
		h.root.mouseDown(x, y, button)
	}
}

// MouseUp routes a button release in window DIP coordinates.
func (h *ViewHost) MouseUp(x, y float32, button MouseButton) {
	if h != nil && h.root != nil {
		h.root.mouseUp(x, y, button)
	}
}

// MouseWheel routes a wheel event in window DIP coordinates.
func (h *ViewHost) MouseWheel(x, y, deltaX, deltaY float32) {
	if h != nil && h.root != nil {
		h.root.mouseWheel(x, y, deltaX, deltaY)
	}
}

// TextInput routes committed text, including IME results, to the focused view.
func (h *ViewHost) TextInput(r rune) {
	if h != nil && h.root != nil {
		h.root.textInput(r)
	}
}

// TextInputString routes a committed string, such as an IME result, as one
// textinput event.
func (h *ViewHost) TextInputString(text string) {
	if h != nil && h.root != nil {
		h.root.textInputString(text)
	}
}

// Composition routes an IME composition update to the focused view.
func (h *ViewHost) Composition(text string, cursor int) {
	if h != nil && h.root != nil {
		h.root.composition(text, cursor)
	}
}

// CaretRect returns the focused text caret in window DIPs.
func (h *ViewHost) CaretRect() (Rect, bool) {
	if h == nil || h.root == nil || h.root.focus == nil {
		return Rect{}, false
	}
	v := h.root.focus
	if v.root != h.root || !v.IsShown() || v.isDisabled() {
		return Rect{}, false
	}
	provider, ok := v.content.(CaretProvider)
	if !ok {
		return Rect{}, false
	}
	local, ok := provider.CaretBounds(v)
	if !ok {
		return Rect{}, false
	}
	base := v.absoluteBounds()
	return Rect{
		Left:   base.Left + local.Left,
		Top:    base.Top + local.Top,
		Right:  base.Left + local.Right,
		Bottom: base.Top + local.Bottom,
	}, true
}

// KeyDown routes a key press.
func (h *ViewHost) KeyDown(code KeyCode, r rune, shift, ctrl, alt bool) {
	if h != nil && h.root != nil {
		h.root.keyDown(code, r, shift, ctrl, alt)
	}
}

// KeyUp routes a key release.
func (h *ViewHost) KeyUp(code KeyCode, r rune, shift, ctrl, alt bool) {
	if h != nil && h.root != nil {
		h.root.keyUp(code, r, shift, ctrl, alt)
	}
}

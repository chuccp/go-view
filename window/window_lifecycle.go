package window

import (
	"github.com/chuccp/go-view/internal/debugui"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func (c *windowCore) create(saved *Bundle) {
	if c == nil || c.destroyed || c.created {
		return
	}
	c.inCreate = true
	func() {
		defer func() { c.inCreate = false }()
		c.outer.OnCreate(c.ctx, saved)
	}()

	if c.life.State() == StateInitialized {
		c.life.setState(StateCreated)
		c.created = true
		c.life.dispatch(EventCreate)
	}
	c.lastConfig = c.configuration()
	c.configReady = true
	if saved != nil {
		if c.host != nil {
			c.host.RestoreViewState(saved)
		}
		c.pendingRestore = saved
	}
	c.emitWindowEvent(WindowEventCreated, nil)
	if c.finishing {
		c.closeNow()
		return
	}
	if c.visible {
		c.start()
	}
}

func (c *windowCore) show() {
	if c == nil || c.destroyed || c.finishing {
		return
	}
	if c.native != nil {
		c.native.Show()
		if c.destroyed || c.finishing || c.native == nil {
			return
		}
		c.native.Focus()
		if c.destroyed || c.finishing || c.native == nil {
			return
		}
		c.native.Invalidate()
	}
	c.handleVisible(true)
}

// showInactive maps the window without activating it or moving keyboard
// focus. Backends that cannot show without activation fall back to show.
func (c *windowCore) showInactive() {
	if c == nil || c.destroyed || c.finishing {
		return
	}
	if c.native != nil {
		if shower, ok := c.native.(system.WindowInactiveShower); ok {
			shower.ShowInactive()
		} else {
			c.native.Show()
		}
		if c.destroyed || c.finishing || c.native == nil {
			return
		}
		c.native.Invalidate()
	}
	c.handleVisible(true)
}

func (c *windowCore) hide() {
	if c == nil || c.destroyed || c.finishing || !c.visible {
		return
	}
	if state := c.life.State(); state == StateActive || state == StateShown {
		c.stop()
	}
	if c.destroyed || c.finishing {
		return
	}
	if c.native != nil {
		c.native.Hide()
	}
	c.handleVisible(false)
}

func (c *windowCore) setContentView(v view.ViewRef) {
	c.setContentViewWithLayout(v, "", "")
}

func (c *windowCore) setContentViewWithLayout(
	v view.ViewRef,
	layoutName, configurationKey string,
) {
	if c == nil || c.destroyed {
		return
	}
	if v != nil && c.content != nil && v.BaseView() == c.content.BaseView() {
		return
	}
	c.closeDebugInspectorPanel()
	c.content = v
	c.contentLayout = layoutName
	c.contentLayoutConfig = configurationKey
	c.debugInspector = nil
	hostContent := v
	if c.debugMode && v != nil {
		hostContent, c.debugInspector = debugui.Wrap(
			c.ctx,
			v,
			c.openDebugInspectorPanel,
			c.host.AddFrameObserver,
		)
	}
	c.host.SetContentView(hostContent)
	state := c.life.State()
	if c.host.Content() != nil && (state == StateShown || state == StateActive) {
		c.host.NotifyWindowVisibility(true)
	}
}

func (c *windowCore) inflateLayout(name string) (*view.View, error) {
	if c == nil || c.resources == nil {
		return nil, errNoResources
	}
	return c.resources.Inflate(c.ctx, name)
}

func (c *windowCore) setTitle(title string) {
	if c == nil || c.destroyed {
		return
	}
	if c.title == title {
		return
	}
	c.title = title
	if c.native != nil {
		c.native.SetTitle(title)
	}
	c.emitWindowEvent(WindowEventTitleChanged, nil)
}

func (c *windowCore) setSize(width, height int) {
	if c == nil || c.destroyed {
		return
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	c.handleResize(float32(width), float32(height), c.density)
	if c.native != nil {
		c.native.SetSize(width, height)
	}
}

func (c *windowCore) setPosition(x, y int) {
	if c == nil || c.destroyed || c.native == nil {
		return
	}
	c.native.SetPosition(x, y)
	if provider, ok := c.native.(system.WindowBoundsProvider); ok {
		boundsX, boundsY, _, _ := provider.WindowBounds()
		c.Moved(boundsX, boundsY)
	} else {
		c.Moved(x, y)
	}
}

func (c *windowCore) setResult(code int, data *Intent) {
	if c == nil || c.destroyed || c.finishing {
		return
	}
	if data == nil {
		data = NewIntent(nil)
	}
	c.result = &Result{Code: code, Data: data}
}

func (c *windowCore) finish() {
	if c == nil || c.destroyed || c.finishing {
		return
	}
	c.finishing = true
	if c.inCreate || c.transitionDepth > 0 {
		c.pendingFin = true
		return
	}
	c.closeNow()
}

func (c *windowCore) closeNow() {
	if c == nil || c.destroyed {
		return
	}
	if c.cancelLifecycle != nil {
		c.cancelLifecycle()
	}
	if c.ctx != nil {
		c.ctx.releaseViewActions()
	}
	c.finishing = true
	c.closing = true
	c.wasActive = c.subtreeActive()

	// If the OS activates the parent while the child is being destroyed, hold
	// the parent at Shown until the child's Result has been delivered.
	var parent *windowCore
	held := false
	if !c.rootFlag && c.parent != nil && !c.parent.destroyed && !c.parent.finishing {
		parent = c.parent
		parent.holdResume++
		held = true
		defer func() {
			if held {
				parent.releaseResumeHold()
			}
		}()
	}
	c.closeChildren()
	if c.modal && c.modalParent != nil {
		c.setWindowModal(c.modalParent, false)
		c.modal = false
	}
	if !c.destroyed {
		c.persistWindowState()
		c.teardown()
	}
	if c.appHost != nil {
		c.appHost.afterWindowClosed(c)
	}
}

func (c *windowCore) releaseResumeHold() {
	if c == nil {
		return
	}
	if c.holdResume > 0 {
		c.holdResume--
	}
	if c.holdResume != 0 || c.destroyed || c.finishing || !c.visible || !c.active {
		return
	}
	if c.life.State() == StateShown {
		c.resume()
	}
}

func (c *windowCore) subtreeActive() bool {
	if c == nil || c.destroyed {
		return false
	}
	if c.life.State() == StateActive {
		return true
	}
	for _, child := range c.children {
		if child.subtreeActive() {
			return true
		}
	}
	return false
}

func (c *windowCore) closeChildren() {
	if c == nil {
		return
	}
	children := append([]*windowCore(nil), c.children...)
	for _, child := range children {
		if child == nil || child.destroyed {
			continue
		}
		child.cascade = true
		child.finish()
	}
}

func (c *windowCore) beginTransition() {
	c.transitionDepth++
}

func (c *windowCore) endTransition() {
	if c.transitionDepth > 0 {
		c.transitionDepth--
	}
	if c.transitionDepth == 0 && c.configPending && !c.tearingDown && !c.destroyed && !c.finishing && !c.inCreate {
		switch c.life.State() {
		case StateShown, StateActive:
			c.flushPendingConfiguration()
		}
	}
	if c.transitionDepth == 0 && c.pendingFin && !c.tearingDown && !c.destroyed {
		c.pendingFin = false
		c.closeNow()
	}
}

// start enters Shown, notifies the view tree, and calls OnShow. It has no
// separate restart callback: showing again from Created always calls OnShow.
func (c *windowCore) start() {
	if c == nil || c.destroyed || c.finishing || c.life.State() != StateCreated {
		return
	}
	c.beginTransition()
	defer c.endTransition()

	c.life.setState(StateShown)
	c.host.NotifyWindowVisibility(true)
	if h, ok := c.outer.(ShowListener); ok {
		h.OnShow()
	}
	if c.destroyed {
		return
	}
	c.life.dispatch(EventShow)
	c.flushPendingConfiguration()
	if c.destroyed || c.finishing {
		return
	}
	c.restoreInstanceState()
	if c.destroyed || c.finishing {
		return
	}
	c.deliverPending()
	if c.destroyed || c.finishing {
		return
	}
	if c.active && c.visible && c.holdResume == 0 {
		c.resume()
	}
}

// resume enters Active and calls OnActivate.
func (c *windowCore) resume() {
	if c == nil || c.destroyed || c.finishing || c.life.State() != StateShown {
		return
	}
	c.beginTransition()
	defer c.endTransition()

	c.life.setState(StateActive)
	if h, ok := c.outer.(ActivateListener); ok {
		h.OnActivate()
	}
	if c.destroyed {
		return
	}
	c.life.dispatch(EventActivate)
	if c.finishing {
		return
	}
	c.host.SetActive(true)
	if c.active {
		c.focusNotified = true
		if h, ok := c.outer.(FocusListener); ok {
			h.OnWindowFocusChanged(true)
		}
	}
}

// pause leaves Active for Shown and calls OnDeactivate.
func (c *windowCore) pause() {
	if c == nil || c.destroyed || c.life.State() != StateActive {
		return
	}
	c.beginTransition()
	defer c.endTransition()

	c.life.setState(StateShown)
	if c.focusNotified {
		c.focusNotified = false
		if h, ok := c.outer.(FocusListener); ok {
			h.OnWindowFocusChanged(false)
		}
	}
	c.host.SetActive(false)
	c.active = false
	if h, ok := c.outer.(DeactivateListener); ok {
		h.OnDeactivate()
	}
	if c.destroyed {
		return
	}
	c.life.dispatch(EventDeactivate)
}

func (c *windowCore) stop() {
	c.stopWithSave(true)
}

func (c *windowCore) stopWithoutSave() {
	c.stopWithSave(false)
}

// stopWithSave enters Created and calls OnHide.
func (c *windowCore) stopWithSave(save bool) {
	if c == nil || c.destroyed {
		return
	}
	if c.life.State() == StateActive {
		c.pause()
	}
	if c.destroyed || c.life.State() != StateShown {
		return
	}
	c.beginTransition()
	defer c.endTransition()

	c.life.setState(StateCreated)
	if save && !c.finishing {
		c.saveInstanceState()
	}
	if h, ok := c.outer.(HideListener); ok {
		h.OnHide()
	}
	if c.destroyed {
		return
	}
	c.life.dispatch(EventHide)
	c.host.NotifyWindowVisibility(false)
	c.host.SetActive(false)
	c.active = false
	c.focusNotified = false
}

func (c *windowCore) teardown() {
	if c == nil || c.destroyed || c.tearingDown {
		return
	}
	if c.cancelLifecycle != nil {
		c.cancelLifecycle()
	}
	c.closeDebugInspectorPanel()
	c.tearingDown = true
	defer func() { c.tearingDown = false }()
	c.finishing = true

	switch c.life.State() {
	case StateActive, StateShown:
		c.pause()
		c.stop()
	case StateInitialized:
		c.life.setState(StateCreated)
		c.created = true
	}
	if c.destroyed {
		return
	}

	c.life.setState(StateDestroyed)
	c.destroyed = true
	if h, ok := c.outer.(DestroyListener); ok {
		h.OnDestroy()
	}
	if c.messages != nil {
		c.messages.Close()
	}
	c.life.dispatch(EventDestroy)
	if c.ctx != nil && c.ctx.window != nil {
		c.emitWindowEvent(WindowEventClosed, nil)
		c.ctx.window.events.clear()
	}
	if c.host != nil {
		c.host.SetContentView(nil)
	}
	c.pending = nil
	c.visible = false
	c.active = false

	c.wakeMu.Lock()
	c.wakeFn = nil
	c.wakeMu.Unlock()
	native := c.native
	c.native = nil
	if native != nil {
		native.Destroy()
	}
}

// Native event entry points.

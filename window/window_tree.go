package window

import (
	"fmt"
	"os"

	"github.com/chuccp/go-view/internal/system"
)

type navigationRequest struct {
	source   *windowCore
	intent   *Intent
	onResult func(*Result)
	opts     startOptions
	root     bool
	rootOpts rootWindowOptions
}

type resultDelivery struct {
	result *Result
	fn     func(*Result)
}

func (h *windowHost) factoryFor(intent *Intent) func() Window {
	if h == nil || intent == nil {
		return nil
	}
	if intent.Factory != nil {
		return intent.Factory
	}
	if intent.Target != "" {
		return h.registry[intent.Target]
	}
	return nil
}

// requestStart validates and queues a navigation request. The request runs at
// the next UI safe point, never inside the current lifecycle/event callback.
func (c *windowCore) requestStart(intent *Intent, onResult func(*Result), opts []startOptions) bool {
	return c.requestStartChild(intent, onResult, opts)
}

func (c *windowCore) requestStartRoot(intent *Intent) bool {
	if c == nil || c.appHost == nil {
		return false
	}
	return c.requestStartRootWithOptions(intent, rootWindowOptions{
		Title:     c.appHost.title,
		Width:     int(c.width + 0.5),
		Height:    int(c.height + 0.5),
		Resizable: c.resizable,
		TitleBar:  c.titleBar,
	})
}

func (c *windowCore) requestStartRootWithOptions(intent *Intent, opts rootWindowOptions) bool {
	if c == nil || c.destroyed || c.finishing || c.appHost == nil || c.appHost.closing {
		return false
	}
	if intent == nil {
		return false
	}
	if c.appHost.factoryFor(intent) == nil {
		return false
	}
	if opts.Transparent {
		provider, ok := c.appHost.platform.(system.TransparentWindowBackend)
		if !ok || !provider.SupportsTransparentWindows() {
			fmt.Fprintln(os.Stderr, "goview: transparent windows are not supported by this backend")
			return false
		}
	}
	return c.appHost.enqueueNavigation(navigationRequest{
		source:   c,
		intent:   intent,
		root:     true,
		rootOpts: opts,
	})
}

func (c *windowCore) requestStartChild(intent *Intent, onResult func(*Result), opts []startOptions) bool {
	if c == nil || c.destroyed || c.finishing || c.appHost == nil || c.appHost.closing {
		return false
	}
	if intent == nil {
		return false
	}
	if c.appHost.factoryFor(intent) == nil {
		return false
	}
	options := startOptions{}
	if len(opts) > 0 {
		options = opts[0]
	}
	if options.Modal && options.HideParent {
		return false
	}
	return c.appHost.enqueueNavigation(navigationRequest{
		source:   c,
		intent:   intent,
		onResult: onResult,
		opts:     options,
	})
}

func (h *windowHost) enqueueNavigation(req navigationRequest) bool {
	if h == nil || req.source == nil || req.intent == nil {
		return false
	}
	h.navMu.Lock()
	if h.closing {
		h.navMu.Unlock()
		return false
	}
	h.navQueue = append(h.navQueue, req)
	h.navMu.Unlock()
	if req.source.inCreate || req.source.transitionDepth > 0 {
		req.source.requestCommit()
		return true
	}
	if req.source.isUIThread() {
		h.pumpNavigation()
	} else {
		req.source.requestCommit()
	}
	return true
}

func (h *windowHost) pumpNavigation() {
	if h == nil || h.pumping {
		return
	}
	h.pumping = true
	defer func() { h.pumping = false }()

	for {
		h.navMu.Lock()
		if len(h.navQueue) == 0 || h.closing {
			h.navMu.Unlock()
			return
		}
		req := h.navQueue[0]
		h.navQueue = h.navQueue[1:]
		h.navMu.Unlock()
		if req.source == nil || req.source.destroyed || req.source.finishing {
			continue
		}
		h.startWindow(req)
	}
}

func (h *windowHost) startWindow(req navigationRequest) {
	parent := req.source
	defer func() {
		if r := recover(); r != nil {
			h.reportPanic(r)
		}
	}()
	factory := h.factoryFor(req.intent)
	if factory == nil || parent.destroyed || parent.finishing || h.closing {
		return
	}
	if !req.root && req.opts.Modal && req.opts.HideParent {
		fmt.Fprintln(os.Stderr, "goview: HideParent cannot be combined with Modal")
		return
	}
	if req.root {
		h.startRootWindow(req, factory)
		return
	}

	child, ok := h.newChildWindow(parent, factory, req)
	if !ok {
		return
	}
	h.presentChildWindow(child, parent, req)
}

func (h *windowHost) newChildWindow(
	parent *windowCore,
	factory func() Window,
	req navigationRequest,
) (*windowCore, bool) {
	width := int(parent.width + 0.5)
	height := int(parent.height + 0.5)
	if width <= 0 {
		width = 800
	}
	if height <= 0 {
		height = 600
	}
	title := h.title
	if req.opts.Title != "" {
		title = req.opts.Title
	}
	if req.opts.Width > 0 {
		width = req.opts.Width
	}
	if req.opts.Height > 0 {
		height = req.opts.Height
	}
	hideTitleBar, frameless := titleBarOptions(parent.titleBar)
	if req.opts.UseNativeTitleBar {
		hideTitleBar, frameless = false, false
	}
	resizable := parent.resizable
	if req.opts.ResizableSet {
		resizable = req.opts.Resizable
	}
	if req.opts.FixedSize {
		resizable = false
	}
	opts := system.Options{
		Title:        title,
		Width:        width,
		Height:       height,
		Resizable:    resizable,
		Parent:       parent.native,
		Cascade:      !req.opts.CenterParent,
		CenterParent: req.opts.CenterParent,
		StateKey:     req.opts.StateKey,
		Modal:        req.opts.Modal,
		NoMenu:       req.opts.NoMenu,
		NoIcon:       req.opts.NoIcon,
		HideTitleBar: hideTitleBar,
		Frameless:    frameless,
	}

	var child *windowCore
	var err error
	if panicValue := safeCall(func() {
		child, err = newWindowCore(h, factory, opts, false)
	}); panicValue != nil {
		h.reportPanic(panicValue)
		return nil, false
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "goview: start window: %v\n", err)
		return nil, false
	}
	return child, true
}

func (h *windowHost) presentChildWindow(child, parent *windowCore, req navigationRequest) {
	child.parent = parent
	child.intent = req.intent
	child.onResult = req.onResult
	child.hideParent = req.opts.HideParent
	child.modal = req.opts.Modal
	child.theme = parent.themeOrDefault()
	child.themeAuto = parent.themeAuto
	child.lightTheme = parent.lightTheme
	child.darkTheme = parent.darkTheme
	child.themeStyleLight = parent.themeStyleLight
	child.themeStyleDark = parent.themeStyleDark
	child.titleBar = parent.titleBar
	child.locale = parent.locale
	parent.children = append(parent.children, child)
	if child.hideParent {
		parent.hideRefs++
	}

	if panicValue := safeCall(func() { child.create(nil) }); panicValue != nil {
		h.reportPanic(panicValue)
		child.cascade = true
		child.finishing = true
		if !child.destroyed {
			child.closeNow()
		}
		return
	}
	if child.destroyed || child.finishing || parent.destroyed || parent.finishing {
		return
	}

	if parent.life.State() == StateActive {
		parent.pause()
	}
	if parent.destroyed || parent.finishing {
		child.cascade = true
		child.finish()
		return
	}
	h.pauseActiveExcept(child)

	child.show()
	if child.destroyed || child.finishing {
		return
	}
	if child.modal {
		if !child.setWindowModal(parent, true) {
			child.modal = false
		}
	}
	child.restoreWindowState()
	if child.life.State() == StateShown {
		child.handleActivate(true)
	}
	if child.destroyed || child.finishing || parent.destroyed || parent.finishing {
		return
	}
	if child.hideParent {
		parent.hideForChildren()
	}
}

func (h *windowHost) startRootWindow(req navigationRequest, factory func() Window) {
	parent := req.source
	rootOpts := req.rootOpts
	width := rootOpts.Width
	height := rootOpts.Height
	if width <= 0 {
		width = int(parent.width + 0.5)
	}
	if height <= 0 {
		height = int(parent.height + 0.5)
	}
	if width <= 0 {
		width = 800
	}
	if height <= 0 {
		height = 600
	}
	title := rootOpts.Title
	if title == "" {
		title = h.title
	}
	hideTitleBar, frameless := titleBarOptions(rootOpts.TitleBar)
	opts := system.Options{
		Title:          title,
		Width:          width,
		Height:         height,
		Resizable:      rootOpts.Resizable,
		Cascade:        true,
		Utility:        rootOpts.Utility,
		Popup:          rootOpts.Popup,
		Shadow:         rootOpts.Shadow,
		ImmediatePaint: rootOpts.ImmediatePaint,
		HideTitleBar:   hideTitleBar,
		Frameless:      frameless,
		Transparent:    rootOpts.Transparent,
		StateKey:       rootOpts.StateKey,
	}
	if rootOpts.Utility {
		opts.Parent = parent.native
	}
	var root *windowCore
	var err error
	if panicValue := safeCall(func() {
		root, err = newWindowCore(h, factory, opts, true)
	}); panicValue != nil {
		h.reportPanic(panicValue)
		return
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "goview: start root window: %v\n", err)
		return
	}
	root.intent = req.intent
	root.theme = parent.themeOrDefault()
	root.themeAuto = parent.themeAuto
	root.lightTheme = parent.lightTheme
	root.darkTheme = parent.darkTheme
	root.titleBar = rootOpts.TitleBar
	root.locale = parent.locale
	h.addRoot(root)

	if panicValue := safeCall(func() { root.create(nil) }); panicValue != nil {
		h.reportPanic(panicValue)
		root.cascade = true
		root.finishing = true
		if !root.destroyed {
			root.closeNow()
		}
		return
	}
	if root.destroyed || root.finishing || h.closing {
		return
	}
	if rootOpts.AlwaysOnTop {
		root.ctx.GetWindow().SetAlwaysOnTop(true)
	}
	if rootOpts.NoActivate {
		root.showInactive()
		return
	}
	h.pauseActiveExcept(root)
	root.show()
	if root.destroyed || root.finishing {
		return
	}
	if root.life.State() == StateShown {
		root.handleActivate(true)
	}
}

// pauseActiveExcept ensures only the new child is active. The real OS sends
// deactivation messages too; this keeps headless backends and explicit
// navigation deterministic.
func (h *windowHost) pauseActiveExcept(except *windowCore) {
	if h == nil {
		return
	}
	roots := h.rootSnapshot()
	var walk func(c *windowCore)
	walk = func(c *windowCore) {
		if c == nil || c == except {
			return
		}
		if c.life.State() == StateActive {
			c.pause()
		}
		if c.destroyed || c.finishing {
			return
		}
		for _, child := range append([]*windowCore(nil), c.children...) {
			walk(child)
		}
	}
	for _, root := range roots {
		walk(root)
	}
}

func (p *windowCore) hideForChildren() {
	if p == nil || p.destroyed || p.finishing {
		return
	}
	if p.life.State() == StateActive {
		p.pause()
	}
	if p.life.State() == StateShown {
		p.stop()
	}
	if p.destroyed || p.finishing {
		return
	}
	if !p.visible {
		return
	}
	p.hiddenByChild = true
	if p.native != nil {
		p.native.Hide()
	}
	// The real backend reports WM_SHOWWINDOW(false); this also covers test
	// backends and keeps the state machine in sync.
	p.handleVisible(false)
}

func (h *windowHost) afterWindowClosed(c *windowCore) {
	if c == nil {
		return
	}
	if c.rootFlag {
		h.removeRoot(c)
		return
	}
	parent := c.parent
	if parent == nil {
		return
	}
	h.detachChild(parent, c)
	if c.hideParent && parent.hideRefs > 0 {
		parent.hideRefs--
	}

	var delivery *resultDelivery
	if !c.cascade && !parent.closing && !parent.finishing && !parent.destroyed && c.onResult != nil {
		result := c.result
		if result == nil {
			result = &Result{Code: ResultCanceled}
		}
		if result.Data == nil {
			result.Data = NewIntent(nil)
		}
		delivery = &resultDelivery{result: result, fn: c.onResult}
	}
	c.result = nil
	c.onResult = nil

	if parent.closing || parent.finishing || parent.destroyed {
		return
	}
	if delivery != nil {
		parent.pending = append(parent.pending, *delivery)
	}

	restore := !c.cascade && c.hideParent && parent.hideRefs == 0 && parent.hiddenByChild
	if restore {
		parent.hiddenByChild = false
		parent.restoreAndActivate(c.wasActive)
		return
	}
	switch parent.life.State() {
	case StateActive:
		parent.deliverPending()
	case StateShown:
		if parent.visible {
			parent.deliverPending()
			if c.wasActive && !parent.destroyed && !parent.finishing {
				parent.focusAndActivate()
			}
		}
	}
}

func (h *windowHost) detachChild(parent, child *windowCore) {
	if parent == nil || child == nil {
		return
	}
	for i, c := range parent.children {
		if c == child {
			parent.children = append(parent.children[:i], parent.children[i+1:]...)
			return
		}
	}
}

func (p *windowCore) restoreAndActivate(focus bool) {
	if p == nil || p.destroyed || p.finishing {
		return
	}
	if p.native != nil {
		p.native.Show()
	}
	p.handleVisible(true)
	if p.destroyed || p.finishing {
		return
	}
	if focus {
		p.focusAndActivate()
	}
}

func (p *windowCore) focusAndActivate() {
	if p == nil || p.destroyed || p.finishing || p.life.State() == StateActive {
		return
	}
	if p.native != nil {
		p.native.Focus()
	}
	if !p.destroyed && !p.finishing && p.visible && p.life.State() == StateShown {
		p.handleActivate(true)
	}
}

func (c *windowCore) setWindowModal(parent *windowCore, modal bool) bool {
	if c == nil || parent == nil || c.native == nil || parent.native == nil {
		return false
	}
	if modal {
		c.modalParent = parent
	} else if c.modalParent == nil {
		c.modalParent = parent
	}
	backend, ok := c.native.(system.ModalWindowBackend)
	if !ok {
		c.modalParent = nil
		return false
	}
	supported := backend.SetWindowModal(c.modalParent.native, modal)
	if !modal || !supported {
		c.modalParent = nil
	}
	return supported
}

func (p *windowCore) deliverPending() {
	if p == nil || len(p.pending) == 0 {
		return
	}
	pending := p.pending
	p.pending = nil
	for _, d := range pending {
		if d.fn != nil {
			d.fn(d.result)
		}
		if p.destroyed || p.finishing {
			return
		}
	}
}

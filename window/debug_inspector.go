package window

import "github.com/chuccp/go-view/internal/debugui"

type debugInspectorWindow struct {
	owner     *windowCore
	inspector *debugui.Inspector
	core      *windowCore
	ctx       *Context
}

func (c *windowCore) openDebugInspectorPanel() {
	if c == nil || c.debugInspector == nil || c.destroyed || c.finishing {
		return
	}
	if c.debugPanel != nil && !c.debugPanel.destroyed && !c.debugPanel.finishing {
		c.debugPanel.ctx.GetWindow().Focus()
		return
	}
	if c.debugPanelOpening {
		return
	}

	panel := &debugInspectorWindow{
		owner:     c,
		inspector: c.debugInspector,
	}
	// Hide before creating the utility Window. Starting it deactivates the
	// source Window, so waiting until panel OnCreate can leave the old button
	// visible in the already painted source surface.
	c.debugInspector.SetPanelOpen(true)
	c.debugPanelOpening = true
	ok := c.ctx.StartRootWindowWithOptions(
		NewIntent(func() Window { return panel }),
		WithTitle("运行时视图检查器"),
		WithSize(600, 520),
		WithResizable(true),
		WithTitleBar(TitleBarNative),
		WithUtility(true),
		WithAlwaysOnTop(true),
		WithShadow(true),
	)
	if !ok {
		c.debugPanelOpening = false
		c.debugInspector.SetPanelOpen(false)
	}
}

func (c *windowCore) closeDebugInspectorPanel() {
	if c == nil {
		return
	}
	panel := c.debugPanel
	c.debugPanel = nil
	c.debugPanelOpening = false
	if panel != nil && panel != c && !panel.destroyed && !panel.finishing {
		panel.closeNow()
	}
}

func (w *debugInspectorWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.core = ctx.core
	w.ctx = ctx
	// Debug mode is application-wide, but the inspector is infrastructure:
	// never wrap its own Window with another Debug button.
	ctx.core.debugMode = false
	if w.owner != nil {
		w.owner.debugPanel = w.core
		w.owner.debugPanelOpening = false
	}
	ctx.SetContentView(w.inspector.MountPanel(ctx, func() {
		ctx.GetWindow().Close()
	}))
}

func (w *debugInspectorWindow) OnDestroy() {
	unmounted := false
	if w.inspector != nil {
		unmounted = w.inspector.UnmountPanel(w.ctx)
	}
	if w.owner != nil && w.owner.debugPanel == w.core {
		w.owner.debugPanel = nil
		w.owner.debugPanelOpening = false
	}
	if !unmounted && w.owner != nil && w.owner.debugPanelOpening {
		w.owner.debugPanelOpening = false
		if w.inspector != nil {
			w.inspector.SetPanelOpen(false)
		}
	}
}

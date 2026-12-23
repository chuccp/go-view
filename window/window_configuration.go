package window

import (
	"fmt"
	"os"

	internalLocale "github.com/chuccp/go-view/internal/locale"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

func (c *windowCore) themeOrDefault() *view.Theme {
	if c != nil && c.theme != nil {
		return c.theme
	}
	return view.LightTheme()
}

func (c *windowCore) densityOrOne() float32 {
	if c != nil && c.density > 0 {
		return c.density
	}
	return 1
}

func (c *windowCore) configuration() Configuration {
	return Configuration{
		Dark:    c.themeOrDefault().Dark,
		Density: c.densityOrOne(),
		Width:   int(c.width + 0.5),
		Height:  int(c.height + 0.5),
		Locale:  c.locale,
	}
}

func (c *windowCore) setTheme(theme *view.Theme, auto bool) {
	if c == nil || c.destroyed {
		return
	}
	if theme == nil {
		theme = view.LightTheme()
	}
	c.theme = theme
	c.themeAuto = auto
	if c.host != nil {
		c.host.NotifyThemeChanged()
	}
	if c.native != nil {
		c.native.Invalidate()
	}
	c.notifyConfiguration(true)
	c.emitWindowEvent(WindowEventThemeChanged, nil)
}

func (c *windowCore) handleSystemThemeChanged(dark bool) {
	if c == nil || c.destroyed || !c.themeAuto {
		return
	}
	if c.theme != nil && c.theme.Dark == dark {
		return
	}
	if dark {
		c.setTheme(c.darkThemeOrBuiltin(), true)
	} else {
		c.setTheme(c.lightThemeOrBuiltin(), true)
	}
}

// setThemeMode switches between system-following and fixed light/dark. The
// theme pair comes from UI.Themes, falling back to the built-in themes.
func (c *windowCore) setThemeMode(mode ThemeMode) {
	if c == nil || c.destroyed {
		return
	}
	switch mode {
	case ThemeLight:
		c.setTheme(c.lightThemeOrBuiltin(), false)
	case ThemeDark:
		c.setTheme(c.darkThemeOrBuiltin(), false)
	default:
		dark := false
		if provider, ok := c.platform.(system.SystemThemeProvider); ok {
			dark = provider.SystemDarkMode()
		}
		if dark {
			c.setTheme(c.darkThemeOrBuiltin(), true)
		} else {
			c.setTheme(c.lightThemeOrBuiltin(), true)
		}
	}
}

func (c *windowCore) lightThemeOrBuiltin() *view.Theme {
	if c != nil && c.lightTheme != nil {
		return c.lightTheme
	}
	return view.LightTheme()
}

func (c *windowCore) darkThemeOrBuiltin() *view.Theme {
	if c != nil && c.darkTheme != nil {
		return c.darkTheme
	}
	return view.DarkTheme()
}

func (c *windowCore) setLocale(locale string) {
	if c == nil || c.destroyed {
		return
	}
	if locale != "" {
		canonical, err := internalLocale.Canonical(locale)
		if err != nil {
			return
		}
		locale = canonical
	}
	if c.locale == locale {
		return
	}
	c.locale = locale
	c.notifyConfiguration(true)
	c.emitWindowEvent(WindowEventLocaleChanged, nil)
}

// notifyConfiguration records a configuration change. force reports even when
// the public Configuration fields did not change, which is used for custom
// theme swaps.
func (c *windowCore) notifyConfiguration(force bool) {
	if c == nil || c.destroyed {
		return
	}
	cfg := c.configuration()
	if !c.configReady {
		c.lastConfig = cfg
		return
	}
	if !force && cfg == c.lastConfig {
		return
	}
	c.lastConfig = cfg
	if c.transitionDepth == 0 && !c.inCreate && !c.finishing {
		switch c.life.State() {
		case StateShown, StateActive:
			c.configPending = false
			c.refreshQualifiedContent()
			c.dispatchConfiguration(cfg)
			return
		}
	}
	c.configPending = true
}

func (c *windowCore) dispatchConfiguration(cfg Configuration) {
	if h, ok := c.outer.(ConfigurationListener); ok {
		h.OnConfigurationChanged(&cfg)
	}
	c.emitWindowEvent(WindowEventConfigurationChanged, func(event *WindowEvent) {
		event.Configuration = cfg
	})
}

func (c *windowCore) flushPendingConfiguration() {
	if c == nil || !c.configPending {
		return
	}
	c.configPending = false
	c.refreshQualifiedContent()
	c.dispatchConfiguration(c.configuration())
}

// refreshQualifiedContent replaces content inflated through
// GetContentViewLayout only when the selected qualified resource set changes.
// Repeated configuration notifications inside one qualifier bucket are no-ops.
func (c *windowCore) refreshQualifiedContent() {
	if c == nil || c.resources == nil || c.contentLayout == "" ||
		c.finishing || c.destroyed {
		return
	}
	key, err := c.resources.LayoutConfigurationKey(c.ctx, c.contentLayout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "goview: responsive layout:", err)
		return
	}
	if key == c.contentLayoutConfig {
		return
	}
	root, err := c.resources.Inflate(c.ctx, c.contentLayout)
	if err != nil {
		c.contentLayoutConfig = key
		fmt.Fprintln(os.Stderr, "goview: responsive layout:", err)
		return
	}
	c.setContentViewWithLayout(root, c.contentLayout, key)
}

func (c *windowCore) restoreInstanceState() {
	if c == nil || c.pendingRestore == nil {
		return
	}
	saved := c.pendingRestore
	c.pendingRestore = nil
	if h, ok := c.outer.(RestoreStateListener); ok {
		h.OnRestoreInstanceState(saved)
	}
}

// saveInstanceState snapshots the view tree and the Window's own state. It is
// called on non-finishing stops and before Recreate.
func (c *windowCore) saveInstanceState() *Bundle {
	if c == nil || c.destroyed {
		return nil
	}
	saved := NewBundle()
	if c.host != nil {
		c.host.SaveViewState(saved)
	}
	if h, ok := c.outer.(SaveStateListener); ok {
		h.OnSaveInstanceState(saved)
	}
	c.savedState = saved
	return saved
}

// requestRecreate schedules a Recreate at the next UI safe point.
func (c *windowCore) requestRecreate() bool {
	if c == nil {
		return false
	}
	if !c.isUIThread() {
		return false
	}
	if c.destroyed || c.finishing || c.recreating || c.recreateScheduled {
		return false
	}
	if c.appHost == nil || c.appHost.closing {
		return false
	}
	c.recreateScheduled = true
	c.recreateScheduled = false
	return c.recreateNow()
}

// recreateNow replaces the Window instance and its content while keeping the
// native window, post queue, pending results and the window-tree record.
func (c *windowCore) recreateNow() (ok bool) {
	if c == nil || c.destroyed || c.finishing || c.recreating || c.appHost == nil || c.appHost.closing {
		return false
	}
	if c.factory == nil {
		return false
	}
	c.recreating = true
	defer func() {
		c.recreating = false
		if r := recover(); r != nil {
			c.appHost.reportPanic(r)
			if c.destroyed {
				// The old instance is already detached; allow a forced teardown.
				c.destroyed = false
			}
			if !c.destroyed {
				c.finishing = true
				c.closeNow()
			}
			ok = false
		}
	}()

	newOuter := c.factory()
	if newOuter == nil {
		fmt.Fprintln(os.Stderr, "goview: recreate: Window factory returned nil")
		return false
	}

	wasVisible := c.visible
	wasActive := c.active || c.life.State() == StateActive

	if c.life.State() == StateActive {
		c.pause()
	}
	if c.destroyed || c.finishing {
		return false
	}
	saved := c.saveInstanceState()
	if c.destroyed || c.finishing {
		return false
	}
	if c.life.State() == StateShown {
		c.stopWithoutSave()
	}
	if c.destroyed || c.finishing {
		return false
	}

	if c.cancelLifecycle != nil {
		c.cancelLifecycle()
	}
	if c.messages != nil {
		c.messages.Close()
	}
	// Destroy the old instance. Keep native, saved state, results and all
	// window-tree relationships.
	c.life.setState(StateDestroyed)
	c.destroyed = true
	if h, ok := c.outer.(DestroyListener); ok {
		h.OnDestroy()
	}
	c.life.dispatch(EventDestroy)
	if c.ctx != nil && c.ctx.window != nil {
		c.ctx.window.events.invalidateGeneration()
	}
	if c.host != nil {
		c.host.SetContentView(nil)
	}

	c.outer = newOuter
	c.destroyed = false
	c.finishing = false
	c.closing = false
	c.created = false
	c.inCreate = false
	c.tearingDown = false
	c.pendingFin = false
	c.focusNotified = false
	c.active = wasActive
	c.visible = wasVisible
	c.savedState = saved
	c.pendingRestore = saved
	c.configReady = false
	c.configPending = false
	c.life.reset()
	c.lifecycleContext, c.cancelLifecycle = newWindowLifecycleScope(c.appHost.context())
	c.ctx = &Context{
		ApplicationContext: c.appHost.applicationContextFor(c.lifecycleContext),
		core:               c,
	}
	if c.host != nil {
		c.host.SetContext(c.ctx)
	}
	c.messages = newMessageLoop()
	c.create(saved)
	if c.native != nil {
		c.native.Invalidate()
	}
	return true
}

// show makes the native window visible. OS visibility messages may arrive
// before the explicit handleVisible call, so the transition is idempotent.

package window

// StartWindow opens a child Window. The request is processed at the next UI
// safe point, after the current callback and lifecycle transition.
func (c *Context) StartWindow(intent *Intent, options ...Option) bool {
	if c == nil || c.core == nil {
		return false
	}
	config, err := configureLaunch(options...)
	if err != nil {
		return false
	}
	return c.core.requestStart(intent, nil, []startOptions{startOptionsFrom(config)})
}

// StartWindowForResult opens a child Window and delivers its Result after the
// child is destroyed. The callback may be nil.
func (c *Context) StartWindowForResult(intent *Intent, onResult func(*Result), options ...Option) bool {
	if c == nil || c.core == nil {
		return false
	}
	config, err := configureLaunch(options...)
	if err != nil {
		return false
	}
	return c.core.requestStart(intent, onResult, []startOptions{startOptionsFrom(config)})
}

// StartRootWindow opens an independent root Window tree. Closing it does not
// exit the application while another root remains open.
func (c *Context) StartRootWindow(intent *Intent, options ...Option) bool {
	if c == nil || c.core == nil {
		return false
	}
	if len(options) == 0 {
		return c.core.requestStartRoot(intent)
	}
	config, err := configureLaunch(options...)
	if err != nil {
		return false
	}
	return c.core.requestStartRootWithOptions(intent, rootWindowOptionsFrom(config))
}

// StartRootWindowWithOptions opens an independent root Window configured by
// opts. It is how a manager Window opens a separate floating Window, such as a
// transparent desktop pet: the manager keeps its own chrome while the new root
// can be frameless, transparent and always on top. Closing the new root does
// not exit the application while another root remains open.
func (c *Context) StartRootWindowWithOptions(intent *Intent, options ...Option) bool {
	if c == nil || c.core == nil {
		return false
	}
	config, err := configureLaunch(options...)
	if err != nil {
		return false
	}
	return c.core.requestStartRootWithOptions(intent, rootWindowOptionsFrom(config))
}

// StartTask is an Android-style alias for StartRootWindow.
func (c *Context) StartTask(intent *Intent, options ...Option) bool {
	return c.StartRootWindow(intent, options...)
}

func startOptionsFrom(config windowLaunchConfig) startOptions {
	return startOptions{
		HideParent:        config.hideParent,
		Title:             config.title,
		Width:             config.width,
		Height:            config.height,
		Resizable:         config.resizable,
		ResizableSet:      config.resizableSet,
		FixedSize:         config.fixedSize,
		CenterParent:      config.centerParent,
		UseNativeTitleBar: config.useNativeTitle,
		NoMenu:            config.noMenu,
		NoIcon:            config.noIcon,
		StateKey:          config.stateKey,
		Modal:             config.modal,
	}
}

func rootWindowOptionsFrom(config windowLaunchConfig) rootWindowOptions {
	return rootWindowOptions{
		Title:          config.title,
		Width:          config.width,
		Height:         config.height,
		Resizable:      config.resizable,
		TitleBar:       config.titleBar,
		Transparent:    config.transparent,
		AlwaysOnTop:    config.alwaysOnTop,
		Utility:        config.utility,
		Popup:          config.popup,
		Shadow:         config.shadow,
		ImmediatePaint: config.immediatePaint,
		NoActivate:     config.noActivate,
		StateKey:       config.stateKey,
	}
}

// SetResult records the Result delivered to the parent when this Window
// finishes. Data may be nil; it is normalized to an empty Intent.
func (c *Context) SetResult(code int, data *Intent) {
	if c == nil || c.core == nil {
		return
	}
	c.core.setResult(code, data)
}

// Back triggers the same default logic as the Escape key.
func (c *Context) Back() {
	if c == nil || c.core == nil {
		return
	}
	if c.core.isUIThread() {
		c.core.handleBackPressed()
	}
}

// Finish closes this Window. Closing the root Window exits the application.
func (c *Context) Finish() {
	if c == nil || c.core == nil {
		return
	}
	if !c.core.isUIThread() {
		c.core.requestFinish()
		return
	}
	c.core.finish()
}

// Recreate schedules replacement of this Window's instance and content while
// keeping the native window. State saved in OnSaveInstanceState and by views
// is delivered to the new instance's OnCreate; OnRestoreInstanceState runs
// before the next OnActivate.
func (c *Context) Recreate() {
	if c == nil || c.core == nil {
		return
	}
	c.core.requestRecreate()
}

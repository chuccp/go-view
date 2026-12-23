package window

// FormDialog is a native modal form-dialog instance.
type FormDialog struct {
	ctx         *Context
	config      dialogConfig
	closeActive func()
}

// SystemFormDialog creates a modal form dialog.
//
//	dialog := goview.SystemFormDialog(ctx,
//		goview.WithTitle("Edit"),
//		goview.WithContent(buildForm),
//	)
//	dialog.Show(func(result *goview.Result) { /* ... */ })
func SystemFormDialog(ctx *Context, options ...Option) *FormDialog {
	config := configureDialog(options...)
	if config.title == "" {
		config.title = "Dialog"
	}
	if config.width <= 0 {
		config.width = 520
	}
	if config.height <= 0 {
		config.height = 420
	}
	if config.submitText == "" {
		config.submitText = "OK"
	}
	if config.cancelText == "" {
		config.cancelText = "Cancel"
	}
	collect := config.collect
	config.buttons = []SystemDialogButton{
		{
			Label: config.submitText, Result: ResultOK, Primary: true,
			OnClick: func(ctx *Context, data *Bundle) bool {
				return collect == nil || collect(ctx, data)
			},
		},
		{Label: config.cancelText, Result: ResultCanceled, Cancel: true},
	}
	config.defaultIdx = 0
	config.cancelIdx = 1
	return &FormDialog{ctx: ctx, config: config}
}

// Show opens the modal form window. onResult receives the result after the
// child window closes.
func (d *FormDialog) Show(onResult func(*Result)) bool {
	if d == nil || d.ctx == nil || d.closeActive != nil {
		return false
	}
	config := d.config
	config.onControl = func(close func()) {
		d.closeActive = close
	}
	started := showSystemDialog(d.ctx, config, func(result *Result) {
		d.closeActive = nil
		if onResult != nil {
			onResult(result)
		}
	})
	if !started {
		d.closeActive = nil
	}
	return started
}

// Open is an alias for Show.
func (d *FormDialog) Open(onResult func(*Result)) bool {
	return d.Show(onResult)
}

// Close closes the currently open form window. The result callback receives
// ResultCanceled.
func (d *FormDialog) Close() bool {
	if d == nil || d.closeActive == nil {
		return false
	}
	closeActive := d.closeActive
	d.closeActive = nil
	closeActive()
	return true
}

// IsOpen reports whether the form window is currently open.
func (d *FormDialog) IsOpen() bool {
	return d != nil && d.closeActive != nil
}

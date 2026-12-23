package window

import "github.com/chuccp/go-view/view"

type systemOverlayDialog struct {
	ctx           *Context
	config        dialogConfig
	dialog        *view.Dialog
	defaultButton *view.Button
	onResult      func(*Result)
	finished      bool
}

func showSystemOverlayDialog(
	ctx *Context,
	config dialogConfig,
	onResult func(*Result),
) bool {
	if ctx == nil || ctx.core == nil {
		return false
	}
	d := &systemOverlayDialog{
		ctx:      ctx,
		config:   config,
		onResult: onResult,
	}
	if config.onOpen != nil {
		config.onOpen(ctx)
	}
	root, defaultButton := buildSystemDialogContent(ctx, config, true, d.performAction)
	root.BaseView().SetSize(float32(config.width), float32(config.height))
	dialog := view.NewDialog(ctx,
		view.WithContent(root),
		view.WithCancelable(true),
		view.WithCanceledOnTouchOutside(false),
		view.WithDismiss(d.dismiss),
	)
	if !dialog.Show() {
		return false
	}
	d.dialog = dialog
	d.defaultButton = defaultButton
	if config.onControl != nil {
		config.onControl(func() { d.Close() })
	}
	if defaultButton != nil {
		defaultButton.RequestFocus()
	}
	return true
}

func (d *systemOverlayDialog) performAction(index int) bool {
	if d == nil || d.finished || index < 0 || index >= len(d.config.buttons) {
		return false
	}
	action := d.config.buttons[index]
	data := NewBundle()
	if action.OnClick != nil && !action.OnClick(d.ctx, data) {
		return false
	}
	d.finished = true
	if d.dialog != nil {
		d.dialog.Dismiss()
		d.dialog = nil
	}
	callback := d.onResult
	d.onResult = nil
	if callback != nil {
		callback(&Result{Code: action.Result, Data: &Intent{Extras: data}})
	}
	return true
}

func (d *systemOverlayDialog) dismiss() {
	if d == nil || d.finished {
		return
	}
	d.finished = true
	d.dialog = nil
	code := ResultCanceled
	data := NewBundle()
	if index := d.config.cancelIdx; index >= 0 && index < len(d.config.buttons) {
		action := d.config.buttons[index]
		code = action.Result
		if action.OnClick != nil {
			action.OnClick(d.ctx, data)
		}
	}
	callback := d.onResult
	d.onResult = nil
	if callback != nil {
		callback(&Result{Code: code, Data: &Intent{Extras: data}})
	}
}

func (d *systemOverlayDialog) Close() bool {
	if d == nil || d.finished || d.dialog == nil {
		return false
	}
	d.dialog.Dismiss()
	return true
}

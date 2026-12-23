package window

import (
	"strconv"

	"github.com/chuccp/go-view/view"
)

// SystemDialogButton describes one action in a system-window dialog.
// OnClick may validate or collect form values into data. Returning false keeps
// the dialog open.
type SystemDialogButton struct {
	Label       string
	Result      int
	Primary     bool
	Destructive bool
	Cancel      bool
	OnClick     func(ctx *Context, data *Bundle) bool
}

// SystemDialog is a reusable modal dialog configured at construction.
type SystemDialog struct {
	ctx    *Context
	config dialogConfig
	active bool
}

// NewSystemDialog creates a modal dialog for ctx.
func NewSystemDialog(ctx *Context, options ...Option) *SystemDialog {
	config := configureDialog(options...)
	return &SystemDialog{
		ctx:    ctx,
		config: normalizeSystemDialogConfig(config),
	}
}

// Show opens the dialog as a native modal child Window. onResult runs after the
// child has closed; closing through Escape or the title-bar close box reports
// ResultCanceled.
func (d *SystemDialog) Show(onResult func(*Result)) bool {
	if d == nil || d.ctx == nil || d.active {
		return false
	}
	d.active = true
	ok := showSystemDialog(d.ctx, d.config, func(result *Result) {
		d.active = false
		if onResult != nil {
			onResult(result)
		}
	})
	if !ok {
		d.active = false
	}
	return ok
}

// IsOpen reports whether the dialog is active.
func (d *SystemDialog) IsOpen() bool { return d != nil && d.active }

func showSystemDialog(c *Context, config dialogConfig, onResult func(*Result)) bool {
	if c == nil || c.core == nil {
		return false
	}
	config = normalizeSystemDialogConfig(config)
	if config.overlay {
		return showSystemOverlayDialog(c, config, onResult)
	}
	dialog := &systemDialogWindow{config: config}
	return c.StartWindowForResult(
		NewIntent(func() Window { return dialog }),
		onResult,
		WithTitle(config.title),
		WithSize(config.width, config.height),
		WithFixedSize(!config.resizable),
		WithCenterParent(true),
		WithNativeTitleBar(true),
		WithNoMenu(true),
		WithNoIcon(config.icon == nil),
		WithModal(true),
	)
}

// MessageBoxDialog is a reusable native modal message box.
type MessageBoxDialog struct {
	ctx    *Context
	config dialogConfig
	active bool
}

// MessageBox creates a native modal message box for ctx.
func MessageBox(ctx *Context, options ...Option) *MessageBoxDialog {
	config := configureDialog(options...)
	config.width = defaultIfNonPositive(config.width, 420)
	config.height = defaultIfNonPositive(config.height, 190)
	if len(config.buttons) == 0 {
		config.buttons = []SystemDialogButton{{
			Label: "OK", Result: ResultOK, Primary: true,
		}}
	}
	if config.defaultIdx < 0 || config.defaultIdx >= len(config.buttons) {
		config.defaultIdx = 0
	}
	if config.cancelIdx >= len(config.buttons) {
		config.cancelIdx = -1
	}
	return &MessageBoxDialog{ctx: ctx, config: config}
}

// Show opens the message box. Closing through Escape or the title-bar close box
// reports ResultCanceled.
func (d *MessageBoxDialog) Show(onResult func(*Result)) bool {
	if d == nil || d.ctx == nil || d.active {
		return false
	}
	d.active = true
	ok := showSystemDialog(d.ctx, d.config, func(result *Result) {
		d.active = false
		if onResult != nil {
			onResult(result)
		}
	})
	if !ok {
		d.active = false
	}
	return ok
}

// IsOpen reports whether the message box is active.
func (d *MessageBoxDialog) IsOpen() bool { return d != nil && d.active }

func normalizeSystemDialogConfig(config dialogConfig) dialogConfig {
	if config.title == "" {
		config.title = "Dialog"
	}
	if config.width <= 0 {
		config.width = 420
	}
	if config.height <= 0 {
		config.height = 220
	}
	config.buttons = append([]SystemDialogButton(nil), config.buttons...)
	if len(config.buttons) == 0 {
		config.buttons = []SystemDialogButton{{
			Label: "OK", Result: ResultOK, Primary: true, Cancel: true,
		}}
	}
	if config.defaultIdx < 0 || config.defaultIdx >= len(config.buttons) {
		config.defaultIdx = 0
	}
	if config.cancelIdx < 0 || config.cancelIdx >= len(config.buttons) {
		config.cancelIdx = -1
		for i, button := range config.buttons {
			if button.Cancel {
				config.cancelIdx = i
				break
			}
		}
	}
	return config
}

func defaultIfNonPositive(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

type systemDialogWindow struct {
	config        dialogConfig
	ctx           *Context
	defaultButton *view.Button
}

func (w *systemDialogWindow) OnCreate(ctx *Context, _ *Bundle) {
	w.ctx = ctx
	if w.config.onOpen != nil {
		w.config.onOpen(ctx)
	}
	if w.config.onControl != nil {
		w.config.onControl(func() { ctx.Finish() })
	}
	if w.config.icon != nil {
		ctx.GetWindow().SetIcon(w.config.icon)
	}
	root, defaultButton := buildSystemDialogContent(ctx, w.config, false, w.performAction)
	w.defaultButton = defaultButton
	ctx.SetContentView(root)
}

func buildSystemDialogContent(
	ctx *Context,
	config dialogConfig,
	includeTitle bool,
	onAction func(int) bool,
) (view.ViewRef, *view.Button) {
	theme := ctx.Theme()
	root := view.NewLinearLayout(ctx, view.Vertical)
	root.SetPadding(18, 18, 18, 16)
	root.SetGap(12)
	root.SetBackgroundColor(theme.Surface)
	if includeTitle && config.title != "" {
		title := view.NewTextView(ctx, config.title)
		title.SetBold(true)
		title.SetTextSize(16)
		root.AddView(title, view.LayoutParams{Width: view.MatchParent})
	}

	body := view.NewLinearLayout(ctx, view.Vertical)
	body.SetGap(10)
	if config.message != "" {
		message := view.NewMarkdownView(ctx).SetMarkdown(config.message)
		message.SetSelectable(true)
		body.AddView(message, view.LayoutParams{Width: view.MatchParent})
	}
	if config.content != nil {
		if content := config.content(ctx); content != nil {
			body.AddView(content, view.LayoutParams{Width: view.MatchParent})
		}
	}
	scroll := view.NewScrollView(ctx)
	scroll.SetScrollbar(view.ScrollbarOptions{
		Visible:     true,
		Interactive: true,
		Width:       8,
		TrackColor:  theme.Border,
		ThumbColor:  theme.TextMuted.Alpha(0.58),
	})
	scroll.AddView(body, view.LayoutParams{Width: view.MatchParent})
	root.AddView(scroll, view.LayoutParams{
		Width: view.MatchParent, Height: view.MatchParent, Weight: 1,
	})

	actions := view.NewLinearLayout(ctx, view.Horizontal)
	actions.SetGap(8)
	actions.SetGravity(view.GravityRight | view.GravityCenterVertical)
	var defaultButton *view.Button
	for i, spec := range config.buttons {
		index := i
		spec := spec
		var button *view.Button
		if spec.Primary {
			button = view.NewPrimaryButton(ctx, spec.Label)
		} else {
			button = view.NewButton(ctx, spec.Label)
		}
		button.SetMinimumWidth(84)
		button.SetID(view.ID(systemDialogActionID(index)))
		if spec.Destructive {
			button.SetBackgroundColor(theme.Colors.Error)
			button.SetTextColor(theme.Colors.OnError)
		}
		button.OnClick(func(*view.Event) {
			onAction(index)
		})
		actions.AddView(button)
		if index == config.defaultIdx {
			defaultButton = button
		}
	}
	root.AddView(actions, view.LayoutParams{Width: view.MatchParent})
	return root, defaultButton
}

func (w *systemDialogWindow) OnActivate() {
	if w != nil && w.defaultButton != nil {
		w.defaultButton.RequestFocus()
	}
}

func (w *systemDialogWindow) OnBackPressed() bool {
	if w == nil || w.ctx == nil || w.config.cancelIdx < 0 {
		return false
	}
	w.performAction(w.config.cancelIdx)
	return true
}

func (w *systemDialogWindow) OnCloseRequested() bool {
	if w == nil || w.ctx == nil {
		return false
	}
	if w.config.cancelIdx >= 0 {
		w.performAction(w.config.cancelIdx)
		return false
	}
	return true
}

func (w *systemDialogWindow) performAction(index int) bool {
	if w == nil || w.ctx == nil || index < 0 || index >= len(w.config.buttons) {
		return false
	}
	action := w.config.buttons[index]
	data := NewBundle()
	if action.OnClick != nil && !action.OnClick(w.ctx, data) {
		return false
	}
	w.ctx.SetResult(action.Result, &Intent{Extras: data})
	w.ctx.Finish()
	return true
}

func systemDialogActionID(index int) string {
	return "goview.system-dialog.action." + strconv.Itoa(index)
}

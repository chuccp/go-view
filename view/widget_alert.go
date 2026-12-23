package view

// AlertButtonRole controls AlertDialog button styling.
type AlertButtonRole uint8

const (
	AlertNormal AlertButtonRole = iota
	AlertCancel
	AlertDestructive
)

// AlertButton describes one alert action.
type AlertButton struct {
	ID   string
	Text string
	Role AlertButtonRole
}

// AlertDialog is a rich in-window modal alert.
type AlertDialog struct {
	ctx       Context
	config    optionConfig
	dialog    *Dialog
	buttons   []*Button
	completed bool
	onResult  func(string)
}

// NewAlertDialog creates an alert.
func NewAlertDialog(ctx Context, options ...Option) *AlertDialog {
	return &AlertDialog{ctx: ctx, config: configureView(options...)}
}

// Show displays the alert and returns the selected button ID.
func (a *AlertDialog) Show(onResult func(string)) bool {
	if a == nil || a.ctx == nil {
		return false
	}
	a.completed = false
	a.onResult = onResult
	content := NewLinearLayout(a.ctx, Vertical)
	content.SetGap(12)
	if a.config.title != "" {
		title := NewTextView(a.ctx, a.config.title)
		title.SetBold(true)
		title.SetTextSize(themeOf(a.ctx).fontSize() + 3)
		content.AddView(title)
	}
	if a.config.message != "" {
		content.AddView(NewTextView(a.ctx, a.config.message))
	}
	buttonRow := NewLinearLayout(a.ctx, Horizontal)
	buttonRow.SetGravity(GravityEnd)
	buttonRow.SetGap(8)
	a.buttons = nil
	cancelID := a.config.cancelButtonID
	for _, spec := range a.config.alertButtons {
		spec := spec
		button := NewButton(a.ctx, spec.Text)
		if spec.Role == AlertDestructive {
			colors := themeOf(a.ctx).resolvedColors()
			button.SetBackgroundColor(colors.Error)
			button.SetTextColor(colors.OnError)
		}
		button.OnClick(func(*Event) {
			a.dismiss(spec.ID, onResult)
		})
		buttonRow.AddView(button)
		a.buttons = append(a.buttons, button)
		if cancelID == "" && spec.Role == AlertCancel {
			cancelID = spec.ID
		}
	}
	if len(a.buttons) == 0 {
		a.buttons = nil
	}
	content.AddView(buttonRow)
	cancelable := cancelID != ""
	if a.config.cancelableSet {
		cancelable = a.config.cancelable
	}
	a.dialog = NewDialog(a.ctx,
		WithContent(content),
		WithCancelable(cancelable),
		WithCanceledOnTouchOutside(false),
		WithDismiss(func() { a.complete(cancelID) }),
	)
	if !a.dialog.Show() {
		return false
	}
	if defaultButton := a.buttonByID(a.config.defaultButtonID); defaultButton != nil {
		defaultButton.RequestFocus()
	} else if len(a.buttons) > 0 {
		a.buttons[0].RequestFocus()
	}
	return true
}

func (a *AlertDialog) dismiss(id string, onResult func(string)) {
	if a == nil || a.dialog == nil {
		return
	}
	a.completed = true
	a.onResult = nil
	a.dialog.Dismiss()
	if onResult != nil {
		onResult(id)
	}
	for _, handler := range a.config.dismissHandlers {
		handler()
	}
}

func (a *AlertDialog) buttonByID(id string) *Button {
	for i, spec := range a.config.alertButtons {
		if spec.ID == id && i < len(a.buttons) {
			return a.buttons[i]
		}
	}
	return nil
}

func (a *AlertDialog) complete(id string) {
	if a == nil || a.completed {
		return
	}
	a.completed = true
	callback := a.onResult
	a.onResult = nil
	if callback != nil {
		callback(id)
	}
	for _, handler := range a.config.dismissHandlers {
		handler()
	}
}

package view

import (
	"errors"
	"fmt"
)

// FormValidator validates a field value. The value is the control's text, or
// checked state for checkboxes.
type FormValidator func(value any) error

// ValidationErrorPresenter lets a form delegate errors to a control that owns
// its own inline error presentation, such as a Material text field.
type ValidationErrorPresenter interface {
	SetValidationError(message string)
	ValidationError() string
}

type formFieldOptions struct {
	ID          string
	Label       string
	Description string
	Required    bool
	Validators  []FormValidator
}

// FormFieldOption configures one form field at construction.
type FormFieldOption func(*formFieldConfig)

type formFieldConfig struct {
	options formFieldOptions
	control ViewRef
}

func WithFieldID(id string) FormFieldOption {
	return func(c *formFieldConfig) { c.options.ID = id }
}

func WithLabel(label string) FormFieldOption {
	return func(c *formFieldConfig) { c.options.Label = label }
}

func WithDescription(description string) FormFieldOption {
	return func(c *formFieldConfig) { c.options.Description = description }
}

func WithRequired(required bool) FormFieldOption {
	return func(c *formFieldConfig) { c.options.Required = required }
}

func WithValidators(validators ...FormValidator) FormFieldOption {
	return func(c *formFieldConfig) {
		c.options.Validators = append([]FormValidator(nil), validators...)
	}
}

func WithControl(control ViewRef) FormFieldOption {
	return func(c *formFieldConfig) { c.control = control }
}

// FormField is one labeled control with help and error text.
type FormField struct {
	form    *Form
	options formFieldOptions
	root    *LinearLayout
	label   *TextView
	help    *TextView
	error   *TextView
	control ViewRef
}

// Form is a vertical collection of labeled fields.
type Form struct {
	*LinearLayout
	fields   []*FormField
	onSubmit func(*Form) bool
}

// NewForm creates an empty form.
func NewForm(ctx Context) *Form {
	f := &Form{}
	f.LinearLayout = NewLinearLayout(ctx, Vertical)
	f.SetGap(12)
	return f
}

// AddField appends a field.
func (f *Form) AddField(options ...FormFieldOption) *FormField {
	if f == nil {
		return nil
	}
	config := formFieldConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	optionsValue := config.options
	optionsValue.Validators = append([]FormValidator(nil), optionsValue.Validators...)
	field := &FormField{form: f, options: optionsValue}
	field.root = NewLinearLayout(f.ctx, Vertical)
	field.root.SetGap(4)
	if optionsValue.Label != "" {
		field.label = NewTextView(f.ctx, optionsValue.Label)
		field.label.SetBold(true)
		field.root.AddView(field.label)
	}
	if optionsValue.Description != "" {
		field.help = NewTextView(f.ctx, optionsValue.Description)
		field.help.SetTextColor(themeOf(f.ctx).resolvedColors().OnSurfaceVariant)
		field.help.SetTextSize(max(10, themeOf(f.ctx).fontSize()-2))
	}
	field.error = NewTextView(f.ctx)
	field.error.SetTextColor(themeOf(f.ctx).resolvedColors().Error)
	field.error.SetTextSize(max(10, themeOf(f.ctx).fontSize()-2))
	field.error.SetVisibility(Gone)
	f.fields = append(f.fields, field)
	f.AddView(field.root)
	if config.control != nil {
		field.setControl(config.control)
	}
	return field
}

func (field *FormField) setControl(control ViewRef) *FormField {
	if field == nil || control == nil {
		return field
	}
	if field.control != nil {
		field.root.RemoveView(field.control)
	}
	field.control = control
	base := control.BaseView()
	if field.options.ID != "" {
		base.SetID(ID(field.options.ID))
	}
	if field.options.Label != "" {
		base.SetContentDescription(field.options.Label)
	}
	field.root.AddView(control)
	if field.help != nil {
		field.root.AddView(field.help)
	}
	field.root.AddView(field.error)
	return field
}

// Control returns the installed input control.
func (field *FormField) Control() ViewRef {
	if field == nil {
		return nil
	}
	return field.control
}

// SetError displays a validation error.
func (field *FormField) SetError(message string) {
	if field == nil || field.error == nil {
		return
	}
	if presenter, ok := field.control.(ValidationErrorPresenter); ok {
		presenter.SetValidationError(message)
		field.error.SetText("")
		field.error.SetVisibility(Gone)
		return
	}
	if message == "" {
		field.error.SetVisibility(Gone)
		field.error.SetText("")
		return
	}
	field.error.SetText(message)
	field.error.SetVisibility(Visible)
	field.error.SetAccessibilityLiveRegion(AccessibilityLiveAssertive)
}

// Error returns the current error message.
func (field *FormField) Error() string {
	if field != nil {
		if presenter, ok := field.control.(ValidationErrorPresenter); ok {
			return presenter.ValidationError()
		}
	}
	if field == nil || field.error == nil || field.error.GetVisibility() == Gone {
		return ""
	}
	return field.error.GetText()
}

// OnSubmit installs a submit callback. Returning false keeps the form open.
func (f *Form) OnSubmit(fn func(*Form) bool) *Form {
	if f != nil {
		f.onSubmit = fn
	}
	return f
}

// Submit validates all fields and invokes the submit callback when valid.
func (f *Form) Submit() bool {
	if f == nil {
		return false
	}
	var firstInvalid *View
	for _, field := range f.fields {
		field.SetError("")
		value := formFieldValue(field.control)
		var err error
		if field.options.Required && isEmptyFormValue(value) {
			err = errors.New("This field is required")
		}
		if err == nil {
			for _, validator := range field.options.Validators {
				if validator == nil {
					continue
				}
				if err = validator(value); err != nil {
					break
				}
			}
		}
		if err != nil {
			field.SetError(err.Error())
			if firstInvalid == nil && field.control != nil {
				firstInvalid = field.control.BaseView()
			}
		}
	}
	if firstInvalid != nil {
		firstInvalid.RequestFocus()
		return false
	}
	return f.onSubmit == nil || f.onSubmit(f)
}

// OnKeyDown submits single-line forms on Enter.
func (f *Form) HandleKeyDown(_ *View, ev *Event) {
	if f == nil || ev == nil || ev.Key != KeyEnter || ev.ShiftKey || ev.CtrlKey || ev.AltKey {
		return
	}
	if edit, ok := ev.Target.content.(*EditText); ok && edit.Multiline() {
		return
	}
	if f.Submit() {
		ev.PreventDefault()
	}
}

func formFieldValue(control ViewRef) any {
	if control == nil {
		return ""
	}
	if value, ok := control.(interface{ GetText() string }); ok {
		return value.GetText()
	}
	if checked, ok := control.(interface{ IsChecked() bool }); ok {
		return checked.IsChecked()
	}
	return fmt.Sprint(control)
}

func isEmptyFormValue(value any) bool {
	switch value := value.(type) {
	case string:
		return value == ""
	case nil:
		return true
	}
	return false
}

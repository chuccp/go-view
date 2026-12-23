package material

import "github.com/chuccp/go-view/view"

// NewTabs creates the framework tab container. Material themes drive selected,
// hover and surface colors without changing tab behavior.
func NewTabs(ctx view.Context) *view.TabView {
	return view.NewTabView(ctx)
}

// NewSidebar creates a desktop navigation sidebar with a Material row rhythm.
func NewSidebar(ctx view.Context) *view.Sidebar {
	sidebar := view.NewSidebar(ctx)
	sidebar.SetRowHeight(40)
	return sidebar
}

// Form composes framework validation with Material text fields.
type Form struct {
	*view.Form
	ctx view.Context
}

type textFieldConfig struct {
	Label       string
	Description string
	Required    bool
	Validators  []view.FormValidator
	Variant     TextFieldVariant
}

// TextFieldOption configures a Material form text field.
type TextFieldOption func(*textFieldConfig)

func WithLabel(label string) TextFieldOption {
	return func(c *textFieldConfig) { c.Label = label }
}

func WithDescription(description string) TextFieldOption {
	return func(c *textFieldConfig) { c.Description = description }
}

func WithRequired(required bool) TextFieldOption {
	return func(c *textFieldConfig) { c.Required = required }
}

func WithValidators(validators ...view.FormValidator) TextFieldOption {
	return func(c *textFieldConfig) {
		c.Validators = append([]view.FormValidator(nil), validators...)
	}
}

func WithTextFieldVariant(variant TextFieldVariant) TextFieldOption {
	return func(c *textFieldConfig) { c.Variant = variant }
}

// NewForm creates a framework form with Material spacing.
func NewForm(ctx view.Context) *Form {
	form := &Form{Form: view.NewForm(ctx), ctx: ctx}
	form.SetGap(16)
	return form
}

// AddTextField appends a Material text field without duplicating the floating
// label with FormField's own label.
func (f *Form) AddTextField(
	options ...TextFieldOption,
) *view.FormField {
	if f == nil || f.Form == nil {
		return nil
	}
	config := textFieldConfig{}
	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}
	field := f.Form.AddField(
		view.WithDescription(config.Description),
		view.WithRequired(config.Required),
		view.WithValidators(config.Validators...),
		view.WithControl(NewTextField(f.ctx, config.Label, config.Variant)),
	)
	return field
}

// NewSpinner creates a themed select control.
func NewSpinner(ctx view.Context, items ...string) *view.Spinner {
	return view.NewSpinner(ctx, items...)
}

// NewComboBox creates a themed combo box.
func NewComboBox(ctx view.Context, items ...string) *view.ComboBox {
	return view.NewComboBox(ctx, items...)
}

// NewAutocomplete creates a themed autocomplete control.
func NewAutocomplete(ctx view.Context, items ...string) *view.Autocomplete {
	return view.NewAutocomplete(ctx, items...)
}

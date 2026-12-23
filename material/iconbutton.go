package material

import "github.com/chuccp/go-view/view"

// NewIconButton creates a fixed 40 DIP icon-only button while retaining
// view.Button click, focus and accessibility behavior.
func NewIconButton(
	ctx view.Context,
	icon *view.SVG,
	description string,
	variants ...ButtonVariant,
) *view.Button {
	variant := Text
	if len(variants) > 0 {
		variant = variants[0]
	}
	button := view.NewButton(ctx)
	StyleButton(button, variant)
	button.SetIcon(icon, 20)
	button.SetPadding(10, 10, 10, 10)
	button.SetMinimumWidth(40)
	button.SetMinimumHeight(40)
	button.SetContentDescription(description)
	return button
}

// StyleIconButton converts an existing icon button to the Material recipe.
func StyleIconButton(button *view.Button, variant ButtonVariant) *view.Button {
	if button == nil {
		return nil
	}
	StyleButton(button, variant)
	button.SetPadding(10, 10, 10, 10)
	button.SetMinimumWidth(40)
	button.SetMinimumHeight(40)
	return button
}

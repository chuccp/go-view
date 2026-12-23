package material

import (
	"time"

	"github.com/chuccp/go-view/view"
)

// TextFieldVariant selects a filled or outlined input surface.
type TextFieldVariant uint8

const (
	TextFieldFilled TextFieldVariant = iota
	TextFieldOutlined
)

const (
	textFieldHeight = 56
	textFieldFloatY = 4
	textFieldLabelH = 20
)

// TextField adds a Material floating label, icon slots, surface and supporting
// text around view.EditText. IME, selection, clipboard and undo remain in
// EditText.
type TextField struct {
	*view.ViewGroup

	Edit      *view.EditText
	Label     *view.TextView
	Support   *view.TextView
	Column    *view.LinearLayout
	Row       *view.FrameLayout
	Leading   view.ViewRef
	Trailing  view.ViewRef
	Variant   TextFieldVariant
	LabelText string

	errorText      string
	supportingText string
	invalid        bool
	floatProgress  float32
	floatFrom      float32
	floatTarget    float32
	floatElapsed   time.Duration
	labelAnimating bool
	frame          *view.FrameLayout
}

// NewTextField creates a Material text field with an optional label.
func NewTextField(
	ctx view.Context,
	label string,
	variants ...TextFieldVariant,
) *TextField {
	variant := TextFieldFilled
	if len(variants) > 0 {
		variant = variants[0]
	}
	field := &TextField{Variant: variant, LabelText: label}
	field.ViewGroup = view.NewCustomViewGroup(ctx, field)
	field.frame = view.NewFrameLayout(ctx)
	field.SetAccessible(false)

	field.Column = view.NewLinearLayout(ctx, view.Vertical)
	field.Column.SetGap(4)
	field.ViewGroup.AddView(field.Column, view.LayoutParams{Width: view.MatchParent})

	field.Row = view.NewFrameLayout(ctx)
	field.Column.AddView(field.Row, view.LayoutParams{
		Width: view.MatchParent, Height: textFieldHeight,
	})

	field.Edit = view.NewEditText(ctx)
	field.Edit.SetMinimumHeight(textFieldHeight)
	field.Edit.SetStateStyleProvider(field)
	field.Row.AddView(field.Edit, view.LayoutParams{
		Width: view.MatchParent, Height: view.MatchParent,
	})

	field.Label = view.NewTextView(ctx)
	field.Label.SetTextSize(12)
	field.Label.SetAccessible(false)
	field.Label.SetPointerTransparent(true)
	field.Row.AddView(field.Label, view.LayoutParams{
		Margins: view.Insets{Left: 12, Top: textFieldFloatY},
	})

	field.Support = view.NewTextView(ctx)
	field.Support.SetTextSize(12)
	field.Support.SetAccessible(false)
	field.Support.SetVisibility(view.Gone)
	field.Column.AddView(field.Support, view.LayoutParams{Width: view.MatchParent})

	field.installEditListeners()
	field.SetLabel(label)
	field.syncAppearance()
	return field
}

// MeasureContent implements view.Measurer.
func (f *TextField) MeasureContent(
	v *view.View,
	c view.Canvas,
	width, height view.MeasureSpec,
) view.Size {
	if f == nil || f.frame == nil {
		return view.Size{}
	}
	return f.frame.MeasureContent(v, c, width, height)
}

// LayoutContent implements view.Layouter.
func (f *TextField) LayoutContent(v *view.View, bounds view.Rect) {
	if f != nil && f.frame != nil {
		f.frame.LayoutContent(v, bounds)
	}
}

// WrapTextField adds Material presentation around an existing EditText.
func WrapTextField(
	ctx view.Context,
	edit *view.EditText,
	label string,
	variants ...TextFieldVariant,
) *TextField {
	field := NewTextField(ctx, label, variants...)
	if edit == nil {
		return field
	}
	field.Row.RemoveView(field.Edit)
	field.Edit = edit
	field.Edit.SetMinimumHeight(textFieldHeight)
	field.Edit.SetStateStyleProvider(field)
	field.Row.AddView(field.Edit, view.LayoutParams{
		Width: view.MatchParent, Height: view.MatchParent,
	})
	field.installEditListeners()
	field.syncAppearance()
	return field
}

func (f *TextField) installEditListeners() {
	if f == nil || f.Edit == nil {
		return
	}
	f.Edit.AddEventListener(view.EventFocus, func(*view.Event) { f.syncAppearance() })
	f.Edit.AddEventListener(view.EventBlur, func(*view.Event) { f.syncAppearance() })
	f.Edit.AddEventListener(view.EventChange, func(*view.Event) { f.syncAppearance() })
}

// AddLeadingIcon puts a 24 DIP icon before the editor.
func (f *TextField) AddLeadingIcon(icon view.ViewRef) *TextField {
	if f == nil || icon == nil {
		return f
	}
	if f.Leading != nil {
		f.Row.RemoveView(f.Leading)
	}
	f.Leading = icon
	icon.BaseView().SetPointerTransparent(true)
	f.Row.AddView(icon, view.LayoutParams{
		Width: 24, Height: 24,
		Margins: view.Insets{Left: 12, Top: 16},
	})
	f.raiseLabel()
	f.refreshLabelLayout()
	return f
}

// AddTrailingIcon puts a 24 DIP icon after the editor.
func (f *TextField) AddTrailingIcon(icon view.ViewRef) *TextField {
	if f == nil || icon == nil {
		return f
	}
	if f.Trailing != nil {
		f.Row.RemoveView(f.Trailing)
	}
	f.Trailing = icon
	f.Row.AddView(icon, view.LayoutParams{
		Width: 24, Height: 24, Gravity: view.GravityRight | view.GravityCenterVertical,
		Margins: view.Insets{Right: 12},
	})
	f.raiseLabel()
	f.refreshLabelLayout()
	return f
}

func (f *TextField) raiseLabel() {
	if f == nil || f.Label == nil {
		return
	}
	f.Row.RemoveView(f.Label)
	f.Row.AddView(f.Label, view.LayoutParams{
		Margins: view.Insets{Left: f.labelX(), Top: textFieldFloatY},
	})
}

func (f *TextField) labelX() float32 {
	if f != nil && f.Leading != nil {
		return 44
	}
	return 12
}

func (f *TextField) refreshLabelLayout() {
	if f == nil || f.Edit == nil {
		return
	}
	left := float32(12)
	right := float32(12)
	if f.Leading != nil {
		left = 44
	}
	if f.Trailing != nil {
		right = 44
	}
	f.Edit.SetPadding(left, 24, right, 6)
	if f.Label != nil {
		f.Label.SetLayoutParams(view.LayoutParams{
			Margins: view.Insets{Left: f.labelX(), Top: textFieldFloatY},
		})
	}
	f.RequestLayout()
}

// ResolveStateStyle implements view.StateStyleProvider for Edit.
func (f *TextField) ResolveStateStyle(_ *view.View, theme *view.Theme) *view.StateStyleSet {
	colors := colorsOf(theme)
	shapes := shapesOf(theme)
	opacity := opacitiesOf(theme)
	motion := motionOf(theme)

	fill := view.Transparent
	if f != nil && f.Variant == TextFieldFilled {
		fill = colors.SurfaceContainerHigh
	}
	accent := colors.Primary
	border := colors.Outline
	if f != nil && f.invalid {
		accent = colors.Error
		border = colors.Error
	}
	normal := view.SurfaceStyle{
		Fill:        fill,
		Text:        colors.OnSurface,
		Border:      border,
		BorderWidth: 1,
		Radius:      shapes.XS,
	}
	hover := normal
	hover.Border = accent
	focused := normal
	focused.Border = accent
	focused.BorderWidth = 2
	disabled := view.SurfaceStyle{
		Fill:        colors.OnSurface.Alpha(0.04),
		Text:        colors.OnSurface.Alpha(0.38),
		Border:      border.Alpha(0.38),
		BorderWidth: 1,
		Radius:      shapes.XS,
	}
	transition := motion.Short
	if motion.Reduced {
		transition = 0
	}
	return &view.StateStyleSet{
		Normal:     normal,
		Hover:      hover,
		Focused:    focused,
		Pressed:    focused,
		Disabled:   disabled,
		Layer:      accent,
		Opacity:    opacity,
		Transition: transition,
	}
}

// SetLabel changes the field label and accessible editor name.
func (f *TextField) SetLabel(label string) *TextField {
	if f == nil {
		return nil
	}
	f.LabelText = label
	f.Label.SetText(label)
	f.Label.SetVisibility(visibilityForText(label))
	f.Edit.SetContentDescription(label)
	f.refreshLabelLayout()
	f.syncAppearance()
	return f
}

// SetHint changes the editor placeholder.
func (f *TextField) SetHint(hint string) *TextField {
	if f != nil {
		f.Edit.SetHint(hint)
	}
	return f
}

// SetSupportingText changes text below the field.
func (f *TextField) SetSupportingText(text string) *TextField {
	if f == nil {
		return nil
	}
	f.supportingText = text
	f.syncSupport()
	return f
}

// SetError marks the field invalid and sets supporting error text.
func (f *TextField) SetError(err string) *TextField {
	if f == nil {
		return nil
	}
	f.errorText = err
	f.invalid = err != ""
	f.Edit.RefreshStateStyle()
	f.syncAppearance()
	f.syncSupport()
	return f
}

// Error returns the current error text.
func (f *TextField) Error() string {
	if f == nil {
		return ""
	}
	return f.errorText
}

// SetValidationError implements view.ValidationErrorPresenter.
func (f *TextField) SetValidationError(message string) {
	f.SetError(message)
}

// ValidationError implements view.ValidationErrorPresenter.
func (f *TextField) ValidationError() string {
	return f.Error()
}

// SetText changes the editor text.
func (f *TextField) SetText(text string) *TextField {
	if f != nil {
		f.Edit.SetText(text)
		f.syncAppearance()
	}
	return f
}

// GetText returns the editor text.
func (f *TextField) GetText() string {
	if f == nil {
		return ""
	}
	return f.Edit.GetText()
}

// OnChange installs an editor change handler.
func (f *TextField) OnChange(fn view.EventListener) *TextField {
	if f != nil {
		f.Edit.OnChange(fn)
	}
	return f
}

// OnSubmit installs the editor submit handler.
func (f *TextField) OnSubmit(fn func(string)) *TextField {
	if f != nil {
		f.Edit.OnSubmit(fn)
	}
	return f
}

// SetEnabled enables or disables the field.
func (f *TextField) SetEnabled(enabled bool) *TextField {
	if f != nil {
		f.View.SetEnabled(enabled)
		f.Edit.RefreshStateStyle()
		f.syncAppearance()
	}
	return f
}

// OnThemeChanged refreshes label and supporting text.
func (f *TextField) OnThemeChanged(_ *view.View, _ *view.Theme) {
	f.syncAppearance()
}

// OnDetachedFromWindow stops a label transition when the field leaves its tree.
func (f *TextField) OnDetachedFromWindow(*view.View) {
	if f != nil {
		f.labelAnimating = false
	}
}

// RequestViewFocus forwards wrapper focus restoration to the real editor.
func (f *TextField) RequestViewFocus(*view.View) bool {
	if f == nil || f.Edit == nil {
		return false
	}
	return f.Edit.RequestFocus()
}

// SaveViewState saves editor text and validation text.
func (f *TextField) SaveViewState(_ *view.View, state view.StateWriter) {
	if f == nil || state == nil {
		return
	}
	state.PutString("text", f.Edit.GetText())
	state.PutString("error", f.errorText)
}

// RestoreViewState restores editor text and validation text.
func (f *TextField) RestoreViewState(_ *view.View, state view.StateReader) {
	if f == nil || state == nil {
		return
	}
	if text, ok := state.GetString("text"); ok {
		f.SetText(text)
	}
	if errText, ok := state.GetString("error"); ok {
		f.SetError(errText)
	}
}

func (f *TextField) syncAppearance() {
	if f == nil || f.Label == nil || f.Edit == nil {
		return
	}
	target := float32(0)
	if f.Edit.HasFocus() || f.Edit.GetText() != "" {
		target = 1
	}
	if target != f.floatProgress {
		f.floatFrom = f.floatProgress
		f.floatTarget = target
		f.floatElapsed = 0
		f.labelAnimating = true
		motion := motionOf(f.Theme())
		if motion.Reduced {
			f.FinishFrameAnimation(f.View, view.AnimationFinishReducedMotion)
		} else if !f.StartAnimation() {
			f.FinishFrameAnimation(f.View, view.AnimationFinishDisabled)
		}
	}
	f.applyLabelAppearance()
	f.syncSupport()
}

// AdvanceFrame advances the floating label.
func (f *TextField) AdvanceFrame(_ *view.View, frame view.FrameTime) bool {
	if f == nil || !f.labelAnimating {
		return false
	}
	f.floatElapsed += frame.Delta
	duration := motionOf(f.Theme()).Short
	progress := float32(1)
	if duration > 0 {
		progress = float32(f.floatElapsed) / float32(duration)
	}
	if progress >= 1 {
		f.floatProgress = f.floatTarget
		f.labelAnimating = false
		f.applyLabelAppearance()
		return false
	}
	progress = easeOutCubicLabel(clamp01(progress))
	f.floatProgress = f.floatFrom + (f.floatTarget-f.floatFrom)*progress
	f.applyLabelAppearance()
	return true
}

// FinishFrameAnimation commits the requested label position.
func (f *TextField) FinishFrameAnimation(_ *view.View, _ view.AnimationFinishReason) {
	if f == nil {
		return
	}
	f.floatProgress = f.floatTarget
	f.labelAnimating = false
	f.applyLabelAppearance()
}

func easeOutCubicLabel(t float32) float32 {
	u := 1 - t
	return 1 - u*u*u
}

func (f *TextField) applyLabelAppearance() {
	if f == nil || f.Label == nil || f.Edit == nil {
		return
	}
	theme := f.Theme()
	colors := colorsOf(theme)
	labelColor := colors.OnSurfaceVariant
	if f.invalid {
		labelColor = colors.Error
	} else if f.floatProgress > 0 {
		labelColor = colors.OnSurfaceVariant.Mix(colors.Primary, f.floatProgress)
	}
	fieldFill := colors.Surface
	if f.Variant == TextFieldFilled {
		fieldFill = colors.SurfaceContainerHigh
	}
	f.Label.SetBackgroundColor(fieldFill)
	f.Label.SetTextColor(labelColor)
	f.Label.SetBold(f.floatProgress >= 0.5 || f.invalid)
	f.Label.SetPadding(4, 0, 4, 0)
	restOffset := float32((textFieldHeight-textFieldLabelH)/2) - textFieldFloatY
	f.Label.SetTranslation(0, restOffset*(1-f.floatProgress))
}

func (f *TextField) syncSupport() {
	if f == nil || f.Support == nil {
		return
	}
	text := f.supportingText
	color := colorsOf(f.Theme()).OnSurfaceVariant
	if f.invalid {
		text = f.errorText
		color = colorsOf(f.Theme()).Error
	}
	f.Support.SetText(text)
	f.Support.SetTextColor(color)
	f.Support.SetVisibility(visibilityForText(text))
	f.RequestLayout()
}

func visibilityForText(text string) view.Visibility {
	if text == "" {
		return view.Gone
	}
	return view.Visible
}

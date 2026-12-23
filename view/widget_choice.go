package view

// CheckBox is a focusable on/off choice with a text label.
type CheckBox struct {
	*View
	text            string
	checked         bool
	onCheckedChange func(bool)
}

// NewCheckBox creates a checkbox with an optional label.
func NewCheckBox(ctx Context, text ...string) *CheckBox {
	c := &CheckBox{}
	c.View = NewCustomView(ctx, c)
	c.SetClickable(true)
	c.SetFocusable(true)
	c.SetPadding(2, 3, 2, 3)
	if len(text) > 0 {
		c.text = text[0]
	}
	c.applyTheme(themeOf(ctx))
	return c
}

// SetText changes the label.
func (c *CheckBox) SetText(s string) *CheckBox {
	if c == nil || c.text == s {
		return c
	}
	c.text = s
	c.RequestLayout()
	c.Invalidate()
	return c
}

// GetText returns the label.
func (c *CheckBox) GetText() string {
	if c == nil {
		return ""
	}
	return c.text
}

// SetChecked changes the state without firing change events.
func (c *CheckBox) SetChecked(checked bool) *CheckBox {
	if c == nil {
		return nil
	}
	c.setChecked(checked, false)
	return c
}

func (c *CheckBox) setChecked(checked, notify bool) {
	if c == nil || c.checked == checked {
		return
	}
	c.checked = checked
	c.Invalidate()
	if notify {
		c.emitChange(c.View)
		if c.onCheckedChange != nil {
			c.onCheckedChange(checked)
		}
	}
}

// IsChecked reports the state.
func (c *CheckBox) IsChecked() bool { return c != nil && c.checked }

// Toggle flips the state and fires change events.
func (c *CheckBox) Toggle() *CheckBox {
	if c != nil {
		c.setChecked(!c.checked, true)
	}
	return c
}

// OnCheckedChange registers a convenience callback for user toggles.
func (c *CheckBox) OnCheckedChange(fn func(bool)) *CheckBox {
	if c != nil {
		c.onCheckedChange = fn
	}
	return c
}

// OnClick toggles the checkbox.
func (c *CheckBox) HandleClick(v *View, _ *Event) {
	if c == nil {
		return
	}
	c.setChecked(!c.checked, true)
}

// OnThemeChanged re-applies theme-derived metrics.
func (c *CheckBox) OnThemeChanged(_ *View, theme *Theme) {
	c.applyTheme(theme)
}

func (c *CheckBox) applyTheme(t *Theme) {
	if c == nil {
		return
	}
	if t == nil {
		t = LightTheme()
	}
	if !c.minHeightSet {
		c.minHeight = t.fontSize() * 1.8
	}
	c.RequestLayout()
	c.Invalidate()
}

// MeasureContent implements Measurer.
func (c *CheckBox) MeasureContent(v *View, canvas Canvas, width, height MeasureSpec) Size {
	if c == nil || canvas == nil {
		return Size{Height: v.resolvedFontSize() * 1.8}
	}
	box, line, textWidth := choiceMetrics(v, canvas, c.text)
	return Size{Width: box + 8 + textWidth, Height: max(line.Height, box)}
}

// DrawContent implements Drawer.
func (c *CheckBox) DrawContent(v *View, canvas Canvas, bounds Rect) {
	if c == nil || canvas == nil {
		return
	}
	t := v.Theme()
	box, line, _ := choiceMetrics(v, canvas, c.text)
	top := bounds.Top + (bounds.Height()-box)/2
	rect := Rect{Left: 0, Top: top, Right: box, Bottom: top + box}
	if c.checked {
		canvas.DrawRoundRect(rect, 3, Paint{Color: t.Accent})
		check := Paint{
			Color:    t.AccentText,
			TextSize: box * 0.85,
			Bold:     true,
		}
		checkWidth := canvas.MeasureText("✓", check).Width
		canvas.DrawText("✓", box/2-checkWidth/2, top+box*0.82, check)
	} else {
		canvas.DrawRoundRect(rect, 3, Paint{Color: t.Border, StrokeWidth: 1})
	}
	if c.text != "" {
		p := choicePaint(v)
		canvas.DrawText(c.text, box+8, bounds.Top+(bounds.Height()-line.Height)/2+line.Height*0.8, p)
	}
}

// SaveViewState saves label and state.
func (c *CheckBox) SaveViewState(_ *View, state StateWriter) {
	if c == nil || state == nil {
		return
	}
	state.PutString("text", c.text)
	state.PutBool("checked", c.checked)
}

// RestoreViewState restores label and state without events.
func (c *CheckBox) RestoreViewState(v *View, state StateReader) {
	if c == nil || state == nil {
		return
	}
	if text, ok := state.GetString("text"); ok {
		c.text = text
	}
	if checked, ok := state.GetBool("checked"); ok {
		c.checked = checked
	}
	if v != nil {
		v.RequestLayout()
		v.Invalidate()
	}
}

func choiceMetrics(v *View, canvas Canvas, text string) (box float32, line Size, textWidth float32) {
	p := choicePaint(v)
	line = canvas.MeasureText("Ag", p)
	box = v.resolvedFontSize() * 1.15
	if box < 14 {
		box = 14
	}
	if text != "" {
		textWidth = canvas.MeasureText(text, p).Width
	}
	return box, line, textWidth
}

func choicePaint(v *View) Paint { return textPaint(v) }

func (c *CheckBox) emitChange(v *View) {
	if v != nil && v.root != nil {
		ev := &Event{Type: EventChange, Target: v}
		v.root.dispatchEvent(ev, v, true, nil)
	}
}

// RadioButton is one option in an optional RadioGroup.
type RadioButton struct {
	*View
	text            string
	checked         bool
	onCheckedChange func(bool)
}

// NewRadioButton creates a radio option with an optional label.
func NewRadioButton(ctx Context, text ...string) *RadioButton {
	r := &RadioButton{}
	r.View = NewCustomView(ctx, r)
	r.SetClickable(true)
	r.SetFocusable(true)
	r.SetPadding(2, 3, 2, 3)
	if len(text) > 0 {
		r.text = text[0]
	}
	r.applyTheme(themeOf(ctx))
	return r
}

// SetText changes the label.
func (r *RadioButton) SetText(s string) *RadioButton {
	if r == nil || r.text == s {
		return r
	}
	r.text = s
	r.RequestLayout()
	r.Invalidate()
	return r
}

// GetText returns the label.
func (r *RadioButton) GetText() string {
	if r == nil {
		return ""
	}
	return r.text
}

// SetChecked checks this option. Inside a RadioGroup it unchecks siblings.
func (r *RadioButton) SetChecked(checked bool) *RadioButton {
	if r == nil {
		return nil
	}
	if checked {
		if group := r.group(); group != nil {
			group.selectRadio(r, false)
			return r
		}
	}
	r.setChecked(checked, false)
	return r
}

func (r *RadioButton) setChecked(checked, notify bool) {
	if r == nil || r.checked == checked {
		return
	}
	r.checked = checked
	r.Invalidate()
	if notify {
		r.emitChange(r.View)
		if r.onCheckedChange != nil {
			r.onCheckedChange(checked)
		}
	}
}

// IsChecked reports whether this option is selected.
func (r *RadioButton) IsChecked() bool { return r != nil && r.checked }

// OnCheckedChange registers a convenience callback for user selection.
func (r *RadioButton) OnCheckedChange(fn func(bool)) *RadioButton {
	if r != nil {
		r.onCheckedChange = fn
	}
	return r
}

// OnClick selects this option.
func (r *RadioButton) HandleClick(v *View, _ *Event) {
	if r == nil {
		return
	}
	if group := r.group(); group != nil {
		group.selectRadio(r, true)
		return
	}
	r.setChecked(true, true)
}

// OnThemeChanged re-applies theme-derived metrics.
func (r *RadioButton) OnThemeChanged(_ *View, theme *Theme) {
	r.applyTheme(theme)
}

func (r *RadioButton) applyTheme(t *Theme) {
	if r == nil {
		return
	}
	if t == nil {
		t = LightTheme()
	}
	if !r.minHeightSet {
		r.minHeight = t.fontSize() * 1.8
	}
	r.RequestLayout()
	r.Invalidate()
}

// MeasureContent implements Measurer.
func (r *RadioButton) MeasureContent(v *View, canvas Canvas, width, height MeasureSpec) Size {
	if r == nil || canvas == nil {
		return Size{Height: v.resolvedFontSize() * 1.8}
	}
	box, line, textWidth := choiceMetrics(v, canvas, r.text)
	return Size{Width: box + 8 + textWidth, Height: max(line.Height, box)}
}

// DrawContent implements Drawer.
func (r *RadioButton) DrawContent(v *View, canvas Canvas, bounds Rect) {
	if r == nil || canvas == nil {
		return
	}
	t := v.Theme()
	box, line, _ := choiceMetrics(v, canvas, r.text)
	top := bounds.Top + (bounds.Height()-box)/2
	rect := Rect{Left: 0, Top: top, Right: box, Bottom: top + box}
	radius := box / 2
	if r.checked {
		canvas.DrawRoundRect(rect, radius, Paint{Color: t.Accent, StrokeWidth: 1})
		dot := box * 0.22
		canvas.DrawRoundRect(
			Rect{Left: box/2 - dot, Top: box/2 + top - dot, Right: box/2 + dot, Bottom: box/2 + top + dot},
			dot,
			Paint{Color: t.Accent},
		)
	} else {
		canvas.DrawRoundRect(rect, radius, Paint{Color: t.Border, StrokeWidth: 1})
	}
	if r.text != "" {
		p := choicePaint(v)
		canvas.DrawText(r.text, box+8, bounds.Top+(bounds.Height()-line.Height)/2+line.Height*0.8, p)
	}
}

// SaveViewState saves label and state.
func (r *RadioButton) SaveViewState(_ *View, state StateWriter) {
	if r == nil || state == nil {
		return
	}
	state.PutString("text", r.text)
	state.PutBool("checked", r.checked)
}

// RestoreViewState restores label and state without events.
func (r *RadioButton) RestoreViewState(v *View, state StateReader) {
	if r == nil || state == nil {
		return
	}
	if text, ok := state.GetString("text"); ok {
		r.text = text
	}
	if checked, ok := state.GetBool("checked"); ok {
		r.checked = checked
		if checked {
			if group := r.group(); group != nil {
				group.selectRadio(r, false)
			}
		}
	}
	if v != nil {
		v.RequestLayout()
		v.Invalidate()
	}
}

func (r *RadioButton) emitChange(v *View) {
	if v != nil && v.root != nil {
		ev := &Event{Type: EventChange, Target: v}
		v.root.dispatchEvent(ev, v, true, nil)
	}
}

func (r *RadioButton) group() *RadioGroup {
	if r == nil || r.View == nil {
		return nil
	}
	for n := r.parentView(); n != nil; n = n.parentView() {
		if group, ok := n.content.(*RadioGroup); ok {
			return group
		}
	}
	return nil
}

// RadioGroup is a LinearLayout that keeps at most one RadioButton selected.
type RadioGroup struct {
	*LinearLayout
	onCheckedChange func(*RadioButton)
}

// NewRadioGroup creates a radio group with the given direction.
func NewRadioGroup(ctx Context, orientation Orientation) *RadioGroup {
	layout := NewLinearLayout(ctx, orientation)
	g := &RadioGroup{LinearLayout: layout}
	layout.View.content = g
	return g
}

// AddView adds a child and enforces the single-selection invariant.
func (g *RadioGroup) AddView(child ViewRef, params ...LayoutParams) *RadioGroup {
	if g == nil || g.LinearLayout == nil {
		return g
	}
	g.LinearLayout.AddView(child, params...)
	if rb := radioButtonOf(child); rb != nil && rb.checked {
		g.selectRadio(rb, false)
	}
	return g
}

// OnCheckedChange registers a callback invoked when the user selects an
// option.
func (g *RadioGroup) OnCheckedChange(fn func(*RadioButton)) *RadioGroup {
	if g != nil {
		g.onCheckedChange = fn
	}
	return g
}

// Checked returns the selected option, or nil.
func (g *RadioGroup) Checked() *RadioButton {
	if g == nil || g.View == nil {
		return nil
	}
	var checked *RadioButton
	walkTree(g.View, func(v *View) {
		if checked != nil {
			return
		}
		if rb, ok := v.content.(*RadioButton); ok && rb.checked {
			checked = rb
		}
	})
	return checked
}

// ClearCheck unselects all options.
func (g *RadioGroup) ClearCheck() *RadioGroup {
	if g == nil || g.View == nil {
		return g
	}
	walkTree(g.View, func(v *View) {
		if rb, ok := v.content.(*RadioButton); ok {
			rb.setChecked(false, false)
		}
	})
	return g
}

func (g *RadioGroup) selectRadio(target *RadioButton, notify bool) {
	if g == nil || g.View == nil || target == nil {
		return
	}
	changed := !target.checked
	walkTree(g.View, func(v *View) {
		if rb, ok := v.content.(*RadioButton); ok && rb != target {
			rb.setChecked(false, false)
		}
	})
	target.setChecked(true, notify)
	if notify && changed && g.onCheckedChange != nil {
		g.onCheckedChange(target)
	}
}

func (g *RadioGroup) normalizeChecked() {
	if g == nil || g.View == nil {
		return
	}
	var found *RadioButton
	walkTree(g.View, func(v *View) {
		rb, ok := v.content.(*RadioButton)
		if !ok || !rb.checked {
			return
		}
		if found == nil {
			found = rb
			return
		}
		rb.setChecked(false, false)
	})
}

func radioButtonOf(child ViewRef) *RadioButton {
	if child == nil {
		return nil
	}
	base := child.BaseView()
	if base == nil {
		return nil
	}
	rb, _ := base.Widget().(*RadioButton)
	return rb
}

// MeasureContent delegates to the linear layout.
func (g *RadioGroup) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if g == nil || g.LinearLayout == nil {
		return Size{}
	}
	return g.LinearLayout.MeasureContent(v, c, width, height)
}

// LayoutContent delegates to the linear layout.
func (g *RadioGroup) LayoutContent(v *View, bounds Rect) {
	if g != nil && g.LinearLayout != nil {
		g.LinearLayout.LayoutContent(v, bounds)
	}
}

// SaveViewState saves the selected option ID.
func (g *RadioGroup) SaveViewState(_ *View, state StateWriter) {
	if g == nil || state == nil {
		return
	}
	if checked := g.Checked(); checked != nil && checked.GetID() != NoID {
		state.PutInt("checked", checked.GetID())
	}
}

// RestoreViewState restores the selected option by ID.
func (g *RadioGroup) RestoreViewState(v *View, state StateReader) {
	if g == nil || state == nil || v == nil {
		return
	}
	id, ok := state.GetInt("checked")
	if !ok || id == NoID {
		return
	}
	if found := v.findViewById(id); found != nil {
		if rb, ok := found.content.(*RadioButton); ok {
			g.selectRadio(rb, false)
		}
	}
}

package view

// Spinner is a dropdown selector. Clicking it opens a modal option list
// overlay; selecting an option updates the Spinner and fires change events.
type Spinner struct {
	*View
	items      []string
	selected   int
	onSelected func(int, string)
	open       bool
	overlay    *Overlay
}

// NewSpinner creates a dropdown with optional initial items.
func NewSpinner(ctx Context, items ...string) *Spinner {
	s := &Spinner{items: append([]string(nil), items...), selected: -1}
	s.View = NewCustomView(ctx, s)
	s.SetClickable(true)
	s.SetFocusable(true)
	s.SetPadding(10, 4, 10, 4)
	if len(s.items) > 0 {
		s.selected = 0
	}
	s.applyTheme(themeOf(ctx))
	return s
}

// SetItems replaces the options. Selection moves to the first item when the
// previous selection is out of range.
func (s *Spinner) SetItems(items ...string) *Spinner {
	if s == nil {
		return nil
	}
	s.items = append([]string(nil), items...)
	if len(s.items) == 0 {
		s.selected = -1
	} else if s.selected < 0 || s.selected >= len(s.items) {
		s.selected = 0
	}
	s.RequestLayout()
	s.Invalidate()
	return s
}

// Items returns a copy of the options.
func (s *Spinner) Items() []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s.items...)
}

// SetSelection selects index without firing change events.
func (s *Spinner) SetSelection(index int) *Spinner {
	if s == nil {
		return nil
	}
	if index < 0 || index >= len(s.items) {
		index = -1
		if len(s.items) > 0 {
			index = 0
		}
	}
	if s.selected != index {
		s.selected = index
		s.Invalidate()
	}
	return s
}

// SelectedIndex returns the selected index, or -1.
func (s *Spinner) SelectedIndex() int {
	if s == nil {
		return -1
	}
	return s.selected
}

// SelectedText returns the selected option, or "".
func (s *Spinner) SelectedText() string {
	if s == nil || s.selected < 0 || s.selected >= len(s.items) {
		return ""
	}
	return s.items[s.selected]
}

// OnSelected registers a callback for user selection.
func (s *Spinner) OnSelected(fn func(int, string)) *Spinner {
	if s != nil {
		s.onSelected = fn
	}
	return s
}

// OnThemeChanged re-applies theme-derived colors and metrics.
func (s *Spinner) OnThemeChanged(_ *View, theme *Theme) {
	s.applyTheme(theme)
}

func (s *Spinner) applyTheme(t *Theme) {
	if s == nil {
		return
	}
	if t == nil {
		t = LightTheme()
	}
	if !s.bgSet {
		s.bg = t.Surface
	}
	if !s.borderSet {
		s.borderWidth = 1
		s.borderColor = t.Border
	}
	if !s.radiusSet {
		s.radius = t.radius()
	}
	if !s.minHeightSet {
		s.minHeight = t.fontSize()*2 + 8
	}
	s.RequestLayout()
	s.Invalidate()
}

// OnClick opens the option overlay.
func (s *Spinner) HandleClick(v *View, _ *Event) {
	if s == nil || v == nil {
		return
	}
	s.showOptions(v)
}

// MeasureContent implements Measurer.
func (s *Spinner) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if s == nil || c == nil {
		return Size{Height: v.resolvedFontSize() * 1.8}
	}
	p := s.paint(v)
	line := c.MeasureText("Ag", p)
	textWidth := float32(0)
	if selected := s.SelectedText(); selected != "" {
		textWidth = c.MeasureText(selected, p).Width
	}
	arrow := c.MeasureText("▾", p).Width
	return Size{Width: textWidth + 8 + arrow, Height: line.Height}
}

// DrawContent implements Drawer.
func (s *Spinner) DrawContent(v *View, c Canvas, bounds Rect) {
	if s == nil || c == nil {
		return
	}
	p := s.paint(v)
	line := c.MeasureText("Ag", p)
	if line.Height <= 0 {
		line.Height = v.resolvedFontSize() * 1.4
	}
	baseline := bounds.Top + (bounds.Height()-line.Height)/2 + line.Height*0.8
	if selected := s.SelectedText(); selected != "" {
		c.DrawText(selected, 0, baseline, p)
	}
	arrowPaint := p
	arrowPaint.Color = v.Theme().TextMuted.Alpha(v.effectiveAlpha())
	arrowWidth := c.MeasureText("▾", arrowPaint).Width
	c.DrawText("▾", bounds.Right-arrowWidth, baseline, arrowPaint)
}

func (s *Spinner) paint(v *View) Paint { return textPaint(v) }

func (s *Spinner) showOptions(anchor *View) {
	if s == nil || s.open || len(s.items) == 0 {
		return
	}
	abs := anchor.absoluteBounds()
	width := abs.Width()
	if width < 80 {
		width = 80
	}
	root := NewFrameLayout(s.ctx)
	root.SetClickable(true)

	panel := NewFrameLayout(s.ctx)
	t := themeOf(s.ctx)
	colors := t.resolvedColors()
	panelStyle := SurfaceStyle{
		Fill: colors.SurfaceContainerHigh, Text: colors.OnSurface,
		Border: colors.OutlineVariant, BorderWidth: 1,
		Radius: t.resolvedShapes().M, Elevation: 2,
	}
	panel.SetStateStyle(&StateStyleSet{
		Normal: panelStyle, Hover: panelStyle, Focused: panelStyle,
		Pressed: panelStyle, Disabled: panelStyle,
	})
	panel.Padding(4)
	panel.SetClickable(true)
	panel.OnClick(func(ev *Event) { ev.StopPropagation() })

	list := NewLinearLayout(s.ctx, Vertical)
	for i, label := range s.items {
		item := newSpinnerItem(s.ctx, label, i == s.selected)
		item.OnClick(func(*Event) { s.choose(i) })
		list.AddView(item, LayoutParams{Width: MatchParent})
	}
	var body ViewRef = list
	if len(s.items) > 6 {
		scroll := NewScrollView(s.ctx)
		scroll.SetHeight(200)
		scroll.AddView(list)
		body = scroll
	}
	panel.AddView(body, LayoutParams{Width: MatchParent})
	root.AddView(panel, LayoutParams{
		Width:   width,
		Gravity: GravityTop | GravityLeft,
		Margins: Insets{Left: abs.Left, Top: abs.Bottom + 2},
	})

	overlay := NewOverlay(s.ctx,
		WithContent(root),
		WithCancelable(true),
		WithDismiss(func() {
			s.open = false
			s.overlay = nil
			s.Invalidate()
		}),
	)
	root.OnClick(func(*Event) { overlay.Dismiss() })
	if !overlay.Show() {
		return
	}
	s.overlay = overlay
	s.open = true
}

func (s *Spinner) choose(index int) {
	if s == nil || index < 0 || index >= len(s.items) {
		return
	}
	changed := index != s.selected
	s.selected = index
	s.Invalidate()
	if s.open && s.overlay != nil {
		s.overlay.Dismiss()
	}
	if !changed {
		return
	}
	if s.View != nil && s.View.root != nil {
		ev := &Event{Type: EventChange, Target: s.View}
		s.View.root.dispatchEvent(ev, s.View, true, nil)
	}
	if s.onSelected != nil {
		s.onSelected(index, s.items[index])
	}
}

// SaveViewState saves the selected index.
func (s *Spinner) SaveViewState(_ *View, state StateWriter) {
	if s == nil || state == nil {
		return
	}
	state.PutInt("selected", s.selected)
}

// RestoreViewState restores the selected index without events.
func (s *Spinner) RestoreViewState(v *View, state StateReader) {
	if s == nil || state == nil {
		return
	}
	if selected, ok := state.GetInt("selected"); ok {
		s.SetSelection(selected)
	}
	if v != nil {
		v.Invalidate()
	}
}

// spinnerItem is one option row in the dropdown.
type spinnerItem struct {
	*View
	label    string
	selected bool
}

func newSpinnerItem(ctx Context, label string, selected bool) *spinnerItem {
	item := &spinnerItem{label: label, selected: selected}
	item.View = NewCustomView(ctx, item)
	item.SetClickable(true)
	item.SetFocusable(true)
	item.SetPadding(10, 6, 10, 6)
	return item
}

// MeasureContent implements Measurer.
func (item *spinnerItem) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if item == nil || c == nil {
		return Size{Height: v.resolvedFontSize() * 1.8}
	}
	p := item.paint(v)
	line := c.MeasureText("Ag", p)
	tw := c.MeasureText(item.label, p).Width
	return Size{Width: tw, Height: line.Height}
}

// DrawContent implements Drawer.
func (item *spinnerItem) DrawContent(v *View, c Canvas, bounds Rect) {
	if item == nil || c == nil {
		return
	}
	t := v.Theme()
	switch {
	case v.pressed:
		c.DrawRect(bounds, Paint{Color: t.SurfacePressed})
	case v.hovered:
		c.DrawRect(bounds, Paint{Color: t.SurfaceHover})
	}
	p := item.paint(v)
	if item.selected {
		p.Color = t.Accent
	}
	line := c.MeasureText("Ag", p)
	if line.Height <= 0 {
		line.Height = v.resolvedFontSize() * 1.4
	}
	c.DrawText(item.label, 0, bounds.Top+(bounds.Height()-line.Height)/2+line.Height*0.8, p)
}

func (item *spinnerItem) paint(v *View) Paint {
	return Paint{
		Color:    v.Theme().text().Alpha(v.effectiveAlpha()),
		TextSize: v.resolvedFontSize(),
		Bold:     v.resolvedBold(),
		Align:    Start,
	}
}

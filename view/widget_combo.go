package view

import "strings"

// ComboBox is an editable text field with an anchored suggestion list. The
// field accepts arbitrary text; choosing a suggestion only replaces its value.
type ComboBox struct {
	*EditText

	items         []string
	filtered      []int
	selected      int
	highlighted   int
	open          bool
	overlay       *Overlay
	popup         *comboBoxPopup
	onSelected    func(int, string)
	filterOnInput bool
	autoOpen      bool
	caseSensitive bool
	maxVisible    int
}

// Autocomplete is a ComboBox that opens and filters as the user types.
type Autocomplete struct {
	*ComboBox
}

// NewComboBox creates an editable selector with optional initial suggestions.
func NewComboBox(ctx Context, items ...string) *ComboBox {
	field := NewEditText(ctx)
	combo := &ComboBox{
		EditText:      field,
		selected:      -1,
		highlighted:   -1,
		filterOnInput: true,
		maxVisible:    8,
	}
	field.View.content = combo
	field.SetPadding(8, 4, 28, 4)
	combo.SetItems(items...)
	combo.SetAccessibilityRole(AccessibilityTextField)
	return combo
}

// NewAutocomplete creates a ComboBox that opens suggestions while typing.
func NewAutocomplete(ctx Context, items ...string) *Autocomplete {
	combo := NewComboBox(ctx, items...)
	combo.autoOpen = true
	field := &Autocomplete{ComboBox: combo}
	combo.View.content = field
	return field
}

// SetItems replaces the suggestions. The current text is preserved.
func (c *ComboBox) SetItems(items ...string) *ComboBox {
	if c == nil {
		return nil
	}
	c.items = append([]string(nil), items...)
	c.updateSelectedFromText()
	c.refreshFiltered()
	if c.open {
		c.rebuildPopup()
	}
	c.RequestLayout()
	c.Invalidate()
	return c
}

// Items returns a copy of the suggestions.
func (c *ComboBox) Items() []string {
	if c == nil {
		return nil
	}
	return append([]string(nil), c.items...)
}

// SetText changes the current value without firing a selection callback.
func (c *ComboBox) SetText(text string) *ComboBox {
	if c == nil {
		return nil
	}
	c.EditText.SetText(text)
	c.updateSelectedFromText()
	c.refreshFiltered()
	return c
}

// Value returns the current editable value.
func (c *ComboBox) Value() string {
	if c == nil {
		return ""
	}
	return c.GetText()
}

// SetValue changes the current editable value without firing callbacks.
func (c *ComboBox) SetValue(value string) *ComboBox {
	return c.SetText(value)
}

// OnSelected installs a callback for a suggestion chosen by the user.
func (c *ComboBox) OnSelected(fn func(index int, value string)) *ComboBox {
	if c != nil {
		c.onSelected = fn
	}
	return c
}

// SetFilterOnInput controls whether suggestions are filtered by the current
// value. Filtering is enabled by default.
func (c *ComboBox) SetFilterOnInput(enabled bool) *ComboBox {
	if c == nil {
		return nil
	}
	c.filterOnInput = enabled
	c.refreshFiltered()
	if c.open {
		c.rebuildPopup()
	}
	return c
}

// SetOpenOnInput controls whether typing opens the suggestion list.
func (c *ComboBox) SetOpenOnInput(enabled bool) *ComboBox {
	if c != nil {
		c.autoOpen = enabled
	}
	return c
}

// SetCaseSensitive controls suggestion matching. Matching is case-insensitive
// by default.
func (c *ComboBox) SetCaseSensitive(sensitive bool) *ComboBox {
	if c == nil {
		return nil
	}
	c.caseSensitive = sensitive
	c.updateSelectedFromText()
	c.refreshFiltered()
	if c.open {
		c.rebuildPopup()
	}
	return c
}

// SetMaxVisibleItems limits the visible popup rows before scrolling.
func (c *ComboBox) SetMaxVisibleItems(count int) *ComboBox {
	if c == nil {
		return nil
	}
	c.maxVisible = max(count, 1)
	if c.open {
		c.rebuildPopup()
	}
	return c
}

// IsOpen reports whether the suggestion list is showing.
func (c *ComboBox) IsOpen() bool { return c != nil && c.open }

// SelectedIndex returns the index of the exact matching suggestion, or -1.
func (c *ComboBox) SelectedIndex() int {
	if c == nil {
		return -1
	}
	return c.selected
}

// SetSelectedIndex changes the value to a suggestion without firing callbacks.
// Out-of-range values clear the exact selection and leave the text unchanged.
func (c *ComboBox) SetSelectedIndex(index int) *ComboBox {
	if c == nil {
		return nil
	}
	if index < 0 || index >= len(c.items) {
		c.selected = -1
		return c
	}
	c.EditText.SetText(c.items[index])
	c.selected = index
	c.refreshFiltered()
	return c
}

// Open shows the filtered suggestions.
func (c *ComboBox) Open() *ComboBox {
	if c == nil || c.View == nil || c.open || len(c.items) == 0 {
		return c
	}
	c.refreshFiltered()
	if len(c.filtered) == 0 {
		return c
	}
	popup := newComboBoxPopup(c)
	root := popup.View
	abs := c.View.absoluteBounds()
	width := max(abs.Width(), 140)
	popup.setAnchor(width, abs)
	overlay := NewOverlay(c.ctx,
		WithContent(root),
		WithCancelable(true),
		WithDismiss(func() {
			c.open = false
			c.popup = nil
			c.overlay = nil
			c.Invalidate()
		}),
	)
	if !overlay.Show() {
		return c
	}
	c.overlay = overlay
	c.popup = popup
	c.open = true
	if c.highlighted < 0 || c.highlighted >= len(c.filtered) {
		c.highlighted = 0
	}
	c.rebuildPopup()
	c.Invalidate()
	return c
}

// Close hides the suggestion list.
func (c *ComboBox) Close() *ComboBox {
	if c == nil || !c.open || c.overlay == nil {
		return c
	}
	c.overlay.Dismiss()
	return c
}

// OnClick opens the suggestion list.
func (c *ComboBox) HandleClick(_ *View, _ *Event) {
	if c == nil || c.open {
		return
	}
	c.Open()
}

// OnTextInput edits the value and refreshes filtered suggestions.
func (c *ComboBox) HandleTextInput(v *View, ev *Event) {
	if c == nil || c.EditText == nil {
		return
	}
	c.EditText.HandleTextInput(c.View, ev)
	c.afterValueEdit()
}

// OnKeyDown handles popup navigation before normal field editing.
func (c *ComboBox) HandleKeyDown(v *View, ev *Event) {
	if c == nil || c.EditText == nil || ev == nil {
		return
	}
	if c.open {
		c.handlePopupKey(ev)
		return
	}
	switch {
	case ev.Key == KeyDown || (ev.AltKey && ev.Key == KeyDown):
		if c.Open().open {
			ev.PreventDefault()
		}
		return
	case ev.Key == KeyEscape && c.GetText() != "":
		c.SetText("")
		ev.PreventDefault()
		return
	}
	c.EditText.HandleKeyDown(c.View, ev)
}

// DrawContent draws the field value and disclosure arrow.
func (c *ComboBox) DrawContent(v *View, canvas Canvas, bounds Rect) {
	if c == nil || c.EditText == nil {
		return
	}
	c.EditText.DrawContent(v, canvas, bounds)
	p := c.EditText.paint(v)
	p.Color = v.Theme().TextMuted.Alpha(v.effectiveAlpha())
	size := canvas.MeasureText("▾", p)
	x := bounds.Right - size.Width
	line := canvas.MeasureText("Ag", p)
	y := bounds.Top + (bounds.Height()-line.Height)/2 + line.Height*0.8
	canvas.DrawText("▾", x, y, p)
}

// MeasureContent includes room for the disclosure arrow.
func (c *ComboBox) MeasureContent(v *View, canvas Canvas, width, height MeasureSpec) Size {
	if c == nil || c.EditText == nil {
		return Size{}
	}
	size := c.EditText.MeasureContent(v, canvas, width, height)
	if canvas != nil {
		size.Width += canvas.MeasureText("▾", c.EditText.paint(v)).Width + 10
	}
	return size
}

// SaveViewState saves the editable value, selection and suggestion selection.
func (c *ComboBox) SaveViewState(v *View, state StateWriter) {
	if c == nil || c.EditText == nil {
		return
	}
	c.EditText.SaveViewState(v, state)
	state.PutInt("comboSelection", c.selected)
}

// RestoreViewState restores the editable value and selection.
func (c *ComboBox) RestoreViewState(v *View, state StateReader) {
	if c == nil || c.EditText == nil {
		return
	}
	c.EditText.RestoreViewState(v, state)
	if selected, ok := state.GetInt("comboSelection"); ok {
		c.selected = selected
	}
	c.refreshFiltered()
}

func (c *ComboBox) afterValueEdit() {
	c.updateSelectedFromText()
	c.refreshFiltered()
	c.highlighted = 0
	if c.open {
		if len(c.filtered) == 0 {
			c.Close()
			return
		}
		c.rebuildPopup()
		return
	}
	if c.autoOpen && len(c.filtered) > 0 {
		c.Open()
	}
}

func (c *ComboBox) handlePopupText(ev *Event) {
	if c == nil || ev == nil {
		return
	}
	c.EditText.HandleTextInput(c.View, ev)
	c.afterValueEdit()
}

func (c *ComboBox) handlePopupKey(ev *Event) {
	if c == nil || ev == nil || !c.open {
		return
	}
	switch ev.Key {
	case KeyEscape:
		c.Close()
		ev.PreventDefault()
	case KeyEnter:
		if c.highlighted >= 0 && c.highlighted < len(c.filtered) {
			c.choose(c.filtered[c.highlighted])
		}
		ev.PreventDefault()
	case KeyUp:
		if len(c.filtered) > 0 {
			c.highlighted = (c.highlighted - 1 + len(c.filtered)) % len(c.filtered)
			c.rebuildPopup()
		}
		ev.PreventDefault()
	case KeyDown:
		if len(c.filtered) > 0 {
			c.highlighted = (c.highlighted + 1) % len(c.filtered)
			c.rebuildPopup()
		}
		ev.PreventDefault()
	case KeyHome:
		c.highlighted = 0
		c.rebuildPopup()
		ev.PreventDefault()
	case KeyEnd:
		if len(c.filtered) > 0 {
			c.highlighted = len(c.filtered) - 1
			c.rebuildPopup()
		}
		ev.PreventDefault()
	case KeyTab:
		c.Close()
	}
}

func (c *ComboBox) choose(index int) {
	if c == nil || index < 0 || index >= len(c.items) {
		return
	}
	value := c.items[index]
	c.EditText.SetText(value)
	c.selected = index
	c.refreshFiltered()
	c.Close()
	if c.onSelected != nil {
		c.onSelected(index, value)
	}
	if c.View != nil && c.View.root != nil {
		ev := &Event{Type: EventChange, Target: c.View}
		c.View.root.dispatchEvent(ev, c.View, true, nil)
	}
	c.Invalidate()
}

func (c *ComboBox) refreshFiltered() {
	c.filtered = c.filtered[:0]
	query := strings.TrimSpace(c.Value())
	for i, item := range c.items {
		if !c.filterOnInput || query == "" || c.matches(item, query) {
			c.filtered = append(c.filtered, i)
		}
	}
	if len(c.filtered) == 0 {
		c.highlighted = -1
		return
	}
	if c.highlighted < 0 {
		c.highlighted = 0
	}
	if c.highlighted >= len(c.filtered) {
		c.highlighted = len(c.filtered) - 1
	}
}

func (c *ComboBox) matches(item, query string) bool {
	if c.caseSensitive {
		return strings.Contains(item, query)
	}
	return strings.Contains(strings.ToLower(item), strings.ToLower(query))
}

func (c *ComboBox) updateSelectedFromText() {
	value := c.Value()
	c.selected = -1
	for i, item := range c.items {
		equal := item == value
		if !c.caseSensitive {
			equal = strings.EqualFold(item, value)
		}
		if equal {
			c.selected = i
			break
		}
	}
}

func (c *ComboBox) rebuildPopup() {
	if c == nil || c.popup == nil || !c.open {
		return
	}
	c.popup.rebuild()
}

// SetOpenOnInput is retained on Autocomplete for chain-friendly configuration.
func (a *Autocomplete) SetOpenOnInput(enabled bool) *Autocomplete {
	if a != nil {
		a.ComboBox.SetOpenOnInput(enabled)
	}
	return a
}

type comboBoxPopup struct {
	*FrameLayout
	owner *ComboBox
	panel *FrameLayout
	list  *LinearLayout
}

func newComboBoxPopup(owner *ComboBox) *comboBoxPopup {
	root := NewFrameLayout(owner.ctx)
	p := &comboBoxPopup{FrameLayout: root, owner: owner}
	root.View.content = p
	root.SetFocusable(true)
	root.SetClickable(true)
	root.SetAccessibilityRole(AccessibilityGroup)
	root.OnClick(func(*Event) { owner.Close() })

	theme := root.Theme()
	colors := theme.resolvedColors()
	panel := NewFrameLayout(owner.ctx)
	panelStyle := SurfaceStyle{
		Fill: colors.SurfaceContainerHigh, Text: colors.OnSurface,
		Border: colors.OutlineVariant, BorderWidth: 1,
		Radius: theme.resolvedShapes().M, Elevation: 2,
	}
	panel.SetStateStyle(&StateStyleSet{
		Normal: panelStyle, Hover: panelStyle, Focused: panelStyle,
		Pressed: panelStyle, Disabled: panelStyle,
	})
	panel.Padding(4)
	panel.SetClickable(true)
	panel.OnClick(func(ev *Event) { ev.StopPropagation() })

	list := NewLinearLayout(owner.ctx, Vertical)
	p.panel = panel
	p.list = list
	root.AddView(panel)
	return p
}

func (p *comboBoxPopup) setAnchor(width float32, anchor Rect) {
	if p == nil || p.panel == nil {
		return
	}
	p.panel.SetLayoutParams(LayoutParams{
		Width:   width,
		Gravity: GravityTop | GravityLeft,
		Margins: Insets{Left: anchor.Left, Top: anchor.Bottom + 2},
	})
}

func (p *comboBoxPopup) rebuild() {
	if p == nil || p.owner == nil || p.list == nil {
		return
	}
	p.list.RemoveAllViews()
	rowHeight := p.owner.Theme().fontSize()*2 + 6
	for logical, index := range p.owner.filtered {
		item := &comboBoxItem{
			label:       p.owner.items[index],
			highlighted: logical == p.owner.highlighted,
		}
		item.View = NewCustomView(p.owner.ctx, item)
		item.SetClickable(true)
		item.SetPadding(10, 5, 10, 5)
		item.SetMinimumHeight(rowHeight)
		item.OnClick(func(*Event) { p.owner.choose(index) })
		p.list.AddView(item, LayoutParams{Width: MatchParent})
	}
	visibleRows := min(len(p.owner.filtered), p.owner.maxVisible)
	if visibleRows < 1 {
		visibleRows = 1
	}
	height := float32(visibleRows)*rowHeight + 8
	p.panel.SetHeight(height)
	var body ViewRef = p.list
	if len(p.owner.filtered) > p.owner.maxVisible {
		scroll := NewScrollView(p.owner.ctx)
		scroll.SetHeight(height - 8)
		scroll.AddView(p.list)
		body = scroll
	}
	p.panel.RemoveAllViews()
	p.panel.AddView(body, LayoutParams{Width: MatchParent, Height: MatchParent})
	p.FrameLayout.RequestLayout()
	p.FrameLayout.Invalidate()
}

func (p *comboBoxPopup) HandleTextInput(_ *View, ev *Event) {
	if p != nil && p.owner != nil {
		p.owner.handlePopupText(ev)
	}
}

func (p *comboBoxPopup) HandleKeyDown(_ *View, ev *Event) {
	if p != nil && p.owner != nil {
		p.owner.handlePopupKey(ev)
	}
}

type comboBoxItem struct {
	*View
	label       string
	highlighted bool
}

func (item *comboBoxItem) MeasureContent(v *View, canvas Canvas, _, _ MeasureSpec) Size {
	if item == nil || canvas == nil {
		return Size{Height: v.resolvedFontSize() * 1.8}
	}
	p := item.paint(v)
	line := canvas.MeasureText("Ag", p)
	return Size{Width: canvas.MeasureText(item.label, p).Width, Height: line.Height}
}

func (item *comboBoxItem) DrawContent(v *View, canvas Canvas, bounds Rect) {
	if item == nil || canvas == nil {
		return
	}
	theme := v.Theme()
	switch {
	case v.pressed:
		canvas.DrawRect(bounds, Paint{Color: theme.SurfacePressed})
	case item.highlighted:
		canvas.DrawRect(bounds, Paint{Color: theme.SurfaceHover})
	}
	p := item.paint(v)
	if item.highlighted {
		p.Color = theme.Accent
	}
	line := canvas.MeasureText("Ag", p)
	canvas.DrawText(item.label, bounds.Left, bounds.Top+(bounds.Height()-line.Height)/2+line.Height*0.8, p)
}

func (item *comboBoxItem) paint(v *View) Paint { return textPaint(v) }

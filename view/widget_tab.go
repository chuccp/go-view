package view

import "strconv"

type tabItem struct {
	id       string
	title    string
	button   *LinearLayout
	label    *TextView
	close    *TextView
	content  *View
	leading  ViewRef
	closable bool
	dirty    bool
	tooltip  string
}

// TabSpec describes one rich tab entry.
type TabSpec struct {
	ID       string
	Title    string
	Leading  ViewRef
	Closable bool
	Dirty    bool
	Tooltip  string
}

// TabView switches between retained page contents with a horizontal tab bar.
// It supports mouse selection, Left/Right keys and selected-index state restore.
type TabView struct {
	*ViewGroup
	tabs             []tabItem
	tabBar           *LinearLayout
	pageHost         *FrameLayout
	selected         int
	onSelected       func(int)
	onClose          func(int) bool
	onContext        func(int, TabSpec, *Event)
	closable         bool
	scrollX          float32
	viewportW        float32
	pendingSelection int
}

// NewTabView creates an empty tab container.
func NewTabView(ctx Context) *TabView {
	t := &TabView{selected: -1, pendingSelection: -1}
	t.ViewGroup = NewCustomViewGroup(ctx, t)
	t.SetFocusable(true)
	t.tabBar = NewLinearLayout(ctx, Horizontal)
	t.tabBar.SetGap(2)
	t.pageHost = NewFrameLayout(ctx)
	t.AddView(t.tabBar, LayoutParams{Width: MatchParent})
	t.AddView(t.pageHost, LayoutParams{Width: MatchParent, Height: MatchParent})
	t.View.OnKeyDown(t.onKeyDown)
	t.applyTheme(themeOf(ctx))
	return t
}

// AddTab appends a page and returns the TabView for chaining.
func (t *TabView) AddTab(label string, content ViewRef) *TabView {
	t.AddTabSpec(TabSpec{Title: label, Closable: t.closable}, content)
	return t
}

// AddTabSpec appends a tab with a stable ID and optional presentation. It
// returns the tab index, or -1 when content is nil.
func (t *TabView) AddTabSpec(spec TabSpec, content ViewRef) int {
	if t == nil || content == nil || content.BaseView() == nil {
		return -1
	}
	if spec.ID == "" {
		spec.ID = "tab-" + strconv.Itoa(len(t.tabs)+1)
	}
	if spec.Title == "" {
		spec.Title = spec.ID
	}
	page := content.BaseView()
	button := NewLinearLayout(t.ctx, Horizontal)
	button.SetGap(6)
	button.SetPadding(10, 8, 10, 8)
	button.SetGravity(GravityCenterVertical)
	button.SetClickable(true)
	button.SetFocusable(true)
	button.SetRadius(6)
	if spec.Leading != nil {
		button.AddView(spec.Leading, LayoutParams{Width: 16, Height: 16})
	}
	tabLabel := NewTextView(t.ctx, tabTitle(spec.Title, spec.Dirty))
	tabLabel.SetClickable(true)
	tabLabel.SetFocusable(true)
	tabLabel.SetGravity(GravityCenterHorizontal)
	tabLabel.SetTooltip(spec.Tooltip)
	index := len(t.tabs)
	tabLabel.OnClick(func(*Event) { t.SelectTab(index) })
	tabLabel.OnKeyDown(t.onKeyDown)
	button.OnClick(func(*Event) { t.SelectTab(index) })
	button.OnKeyDown(t.onKeyDown)
	button.OnContextMenu(func(ev *Event) {
		if t.onContext != nil {
			t.onContext(index, TabSpec{
				ID: spec.ID, Title: spec.Title, Leading: spec.Leading,
				Closable: spec.Closable, Dirty: spec.Dirty, Tooltip: spec.Tooltip,
			}, ev)
		}
	})
	button.AddView(tabLabel)
	closeLabel := NewTextView(t.ctx, "×")
	closeLabel.SetClickable(true)
	closeLabel.SetFocusable(true)
	closeLabel.SetPadding(2, 8, 8, 8)
	closeLabel.SetGravity(GravityCenterHorizontal)
	closeLabel.SetTooltip("Close tab")
	closeLabel.SetVisibility(Gone)
	closeLabel.OnClick(func(ev *Event) {
		ev.StopPropagation()
		t.closeTab(index)
	})
	closeLabel.OnKeyDown(t.onKeyDown)
	t.tabBar.AddView(button)
	t.tabBar.AddView(closeLabel)
	t.pageHost.AddView(page, LayoutParams{Width: MatchParent, Height: MatchParent})
	item := tabItem{
		id: spec.ID, title: spec.Title, button: button, label: tabLabel,
		close: closeLabel, content: page, leading: spec.Leading,
		closable: spec.Closable, dirty: spec.Dirty, tooltip: spec.Tooltip,
	}
	t.tabs = append(t.tabs, item)
	if spec.Closable {
		closeLabel.SetVisibility(Visible)
	} else {
		closeLabel.SetVisibility(Gone)
	}
	if t.pendingSelection >= 0 && t.pendingSelection < len(t.tabs) {
		t.selected = t.pendingSelection
		t.pendingSelection = -1
	}
	if t.selected < 0 {
		t.selected = 0
	}
	t.applySelection()
	t.applyTheme(themeOf(t.ctx))
	t.applyClosable()
	t.RequestLayout()
	t.Invalidate()
	return index
}

// RemoveTab removes a page and keeps a valid selected index when possible.
func (t *TabView) RemoveTab(index int) *TabView {
	if t == nil || index < 0 || index >= len(t.tabs) {
		return t
	}
	item := t.tabs[index]
	t.tabBar.RemoveView(item.button)
	t.tabBar.RemoveView(item.close)
	t.pageHost.RemoveView(item.content)
	t.tabs = append(t.tabs[:index], t.tabs[index+1:]...)
	if t.selected > index {
		t.selected--
	}
	if t.selected >= len(t.tabs) {
		t.selected = len(t.tabs) - 1
	}
	if len(t.tabs) == 0 {
		t.selected = -1
	}
	t.applySelection()
	t.applyClosable()
	t.RequestLayout()
	t.Invalidate()
	return t
}

// TabCount returns the number of pages.
func (t *TabView) TabCount() int {
	if t == nil {
		return 0
	}
	return len(t.tabs)
}

// SelectTab changes the selected page and reports the change.
func (t *TabView) SelectTab(index int) *TabView {
	if t == nil || index < 0 || index >= len(t.tabs) || t.selected == index {
		return t
	}
	t.selected = index
	t.applySelection()
	t.ensureTabVisible(index)
	t.RequestLayout()
	t.Invalidate()
	if t.onSelected != nil {
		t.onSelected(index)
	}
	return t
}

// SetSelection changes the selected page without invoking the callback.
func (t *TabView) SetSelection(index int) *TabView {
	if t == nil || index < 0 || index >= len(t.tabs) || t.selected == index {
		return t
	}
	t.selected = index
	t.applySelection()
	t.ensureTabVisible(index)
	t.RequestLayout()
	t.Invalidate()
	return t
}

// SelectedIndex returns the selected page index, or -1.
func (t *TabView) SelectedIndex() int {
	if t == nil {
		return -1
	}
	return t.selected
}

// TabAt returns the label and content at index.
func (t *TabView) TabAt(index int) (string, *View, bool) {
	if t == nil || index < 0 || index >= len(t.tabs) {
		return "", nil, false
	}
	return t.tabs[index].title, t.tabs[index].content, true
}

// TabID returns the stable ID of a tab.
func (t *TabView) TabID(index int) string {
	if t == nil || index < 0 || index >= len(t.tabs) {
		return ""
	}
	return t.tabs[index].id
}

// SetTabTitle updates one title without rebuilding its page.
func (t *TabView) SetTabTitle(index int, title string) *TabView {
	if t == nil || index < 0 || index >= len(t.tabs) || title == "" {
		return t
	}
	t.tabs[index].title = title
	t.tabs[index].label.SetText(tabTitle(title, t.tabs[index].dirty))
	t.RequestLayout()
	t.Invalidate()
	return t
}

// SetTabDirty updates the dirty marker without rebuilding its page.
func (t *TabView) SetTabDirty(index int, dirty bool) *TabView {
	if t == nil || index < 0 || index >= len(t.tabs) {
		return t
	}
	t.tabs[index].dirty = dirty
	t.tabs[index].label.SetText(tabTitle(t.tabs[index].title, dirty))
	t.RequestLayout()
	t.Invalidate()
	return t
}

// SetTabClosable overrides the global close-button setting for one tab.
func (t *TabView) SetTabClosable(index int, closable bool) *TabView {
	if t == nil || index < 0 || index >= len(t.tabs) {
		return t
	}
	t.tabs[index].closable = closable
	t.applyClosable()
	return t
}

// SetTabTooltip updates the hover tooltip of one tab.
func (t *TabView) SetTabTooltip(index int, tooltip string) *TabView {
	if t == nil || index < 0 || index >= len(t.tabs) {
		return t
	}
	t.tabs[index].tooltip = tooltip
	t.tabs[index].label.SetTooltip(tooltip)
	return t
}

// OnTabContextMenu reports a right-click on one tab.
func (t *TabView) OnTabContextMenu(fn func(int, TabSpec, *Event)) *TabView {
	if t != nil {
		t.onContext = fn
	}
	return t
}

// OnTabSelected registers a callback for user or programmatic selection.
func (t *TabView) OnTabSelected(fn func(int)) *TabView {
	if t != nil {
		t.onSelected = fn
	}
	return t
}

// SetTabsClosable shows a close button for each tab.
func (t *TabView) SetTabsClosable(closable bool) *TabView {
	if t == nil || t.closable == closable {
		return t
	}
	t.closable = closable
	t.applyClosable()
	t.RequestLayout()
	t.Invalidate()
	return t
}

// OnTabClose is called before a user closes a tab. Returning false keeps it.
func (t *TabView) OnTabClose(fn func(int) bool) *TabView {
	if t != nil {
		t.onClose = fn
	}
	return t
}

func (t *TabView) closeTab(index int) {
	if t == nil || index < 0 || index >= len(t.tabs) {
		return
	}
	if t.onClose != nil && !t.onClose(index) {
		return
	}
	t.RemoveTab(index)
}

func (t *TabView) applyClosable() {
	if t == nil {
		return
	}
	for _, item := range t.tabs {
		if t.closable || item.closable {
			item.close.SetVisibility(Visible)
		} else {
			item.close.SetVisibility(Gone)
		}
	}
}

func (t *TabView) applySelection() {
	for i, item := range t.tabs {
		visible := i == t.selected
		if visible {
			item.content.SetVisibility(Visible)
			item.label.SetTextColor(t.Theme().Accent)
			item.button.SetBackgroundColor(t.Theme().Surface)
			item.label.SetBold(true)
			item.close.SetTextColor(t.Theme().Accent)
		} else {
			item.content.SetVisibility(Invisible)
			item.label.SetTextColor(t.Theme().TextMuted)
			item.button.SetBackgroundColor(Transparent)
			item.label.SetBold(false)
			item.close.SetTextColor(t.Theme().TextMuted)
		}
	}
}

func (t *TabView) onKeyDown(ev *Event) {
	if t == nil || ev == nil || len(t.tabs) == 0 {
		return
	}
	switch ev.Key {
	case KeyLeft:
		t.SelectTab((t.selected - 1 + len(t.tabs)) % len(t.tabs))
		ev.PreventDefault()
		ev.StopPropagation()
	case KeyRight:
		t.SelectTab((t.selected + 1) % len(t.tabs))
		ev.PreventDefault()
		ev.StopPropagation()
	}
}

// MeasureContent implements Measurer.
func (t *TabView) MeasureContent(_ *View, c Canvas, width, height MeasureSpec) Size {
	t.viewportW = width.Size
	t.tabBar.measure(c, MakeMeasureSpec(1<<20, MeasureAtMost), MakeMeasureSpec(height.Size, MeasureAtMost))
	tabHeight := t.tabBar.measuredH
	pageHeight := max(0, height.Size-tabHeight)
	pageSpec := MakeMeasureSpec(pageHeight, height.Mode)
	t.pageHost.measure(c, MakeMeasureSpec(width.Size, MeasureExactly), pageSpec)
	return Size{
		Width:  max(t.tabBar.measuredW, t.pageHost.measuredW),
		Height: tabHeight + t.pageHost.measuredH,
	}
}

// LayoutContent implements Layouter.
func (t *TabView) LayoutContent(_ *View, bounds Rect) {
	barHeight := t.tabBar.measuredH
	t.viewportW = bounds.Width()
	t.scrollX = clampFloat(t.scrollX, 0, t.maxTabScroll())
	t.tabBar.layout(Rect{
		Left:   -t.scrollX,
		Right:  t.tabBar.measuredW - t.scrollX,
		Bottom: barHeight,
	})
	t.pageHost.layout(Rect{
		Top:    barHeight,
		Right:  bounds.Width(),
		Bottom: bounds.Bottom,
	})
}

// TabScrollX returns the horizontal tab-bar offset.
func (t *TabView) TabScrollX() float32 {
	if t == nil {
		return 0
	}
	return t.scrollX
}

// ScrollTabsTo scrolls the tab bar horizontally.
func (t *TabView) ScrollTabsTo(offset float32) *TabView {
	if t == nil {
		return nil
	}
	t.scrollX = clampFloat(offset, 0, t.maxTabScroll())
	t.RequestLayout()
	t.Invalidate()
	return t
}

// ScrollTabsBy scrolls the tab bar by delta.
func (t *TabView) ScrollTabsBy(delta float32) *TabView {
	if t == nil {
		return nil
	}
	return t.ScrollTabsTo(t.scrollX + delta)
}

func (t *TabView) maxTabScroll() float32 {
	return max(0, t.tabBar.measuredW-t.viewportW)
}

func (t *TabView) ensureTabVisible(index int) {
	if t == nil || index < 0 || index >= len(t.tabs) || t.viewportW <= 0 {
		return
	}
	item := t.tabs[index]
	left := item.button.bounds.Left
	right := item.button.bounds.Right
	if t.closable || item.closable {
		right = item.close.bounds.Right
	}
	if left < t.scrollX {
		t.ScrollTabsTo(left)
	} else if right > t.scrollX+t.viewportW {
		t.ScrollTabsTo(right - t.viewportW)
	}
}

// OnWheel scrolls the tab bar horizontally.
func (t *TabView) HandleWheel(v *View, ev *Event) {
	if t == nil || v == nil || ev == nil || t.maxTabScroll() <= 0 {
		return
	}
	abs := v.absoluteBounds()
	if ev.ClientY > abs.Top+t.tabBar.measuredH {
		return
	}
	delta := ev.DeltaX
	if delta == 0 {
		delta = ev.DeltaY
	}
	if delta != 0 {
		t.ScrollTabsBy(delta * 36)
		ev.PreventDefault()
		ev.StopPropagation()
	}
}

// DrawContent paints the tab-bar background.
func (t *TabView) DrawContent(v *View, c Canvas, bounds Rect) {
	if t == nil || c == nil || v == nil {
		return
	}
	theme := v.Theme()
	c.DrawRect(Rect{Right: bounds.Width(), Bottom: t.tabBar.measuredH}, Paint{Color: theme.Surface})
}

// DrawOverlay paints the active tab underline above the labels.
func (t *TabView) DrawOverlay(v *View, c Canvas, _ Rect) {
	if t == nil || c == nil || v == nil || t.selected < 0 || t.selected >= len(t.tabs) {
		return
	}
	label := t.tabs[t.selected].button
	left := t.tabBar.bounds.Left + label.bounds.Left
	right := t.tabBar.bounds.Left + label.bounds.Right
	bottom := t.tabBar.bounds.Bottom
	c.DrawRect(Rect{Left: left, Top: bottom - 2, Right: right, Bottom: bottom}, Paint{Color: v.Theme().Accent})
}

func tabTitle(title string, dirty bool) string {
	if dirty {
		return title + " •"
	}
	return title
}

// OnThemeChanged updates tab colors.
func (t *TabView) OnThemeChanged(_ *View, theme *Theme) {
	t.applyTheme(theme)
}

func (t *TabView) applyTheme(theme *Theme) {
	if t == nil {
		return
	}
	if theme == nil {
		theme = LightTheme()
	}
	t.tabBar.SetBackgroundColor(theme.Surface)
	t.applySelection()
}

// SaveViewState stores the selected tab.
func (t *TabView) SaveViewState(_ *View, state StateWriter) {
	if t != nil && state != nil {
		state.PutInt("selectedTab", t.selected)
	}
}

// RestoreViewState restores the selected tab.
func (t *TabView) RestoreViewState(_ *View, state StateReader) {
	if t == nil || state == nil {
		return
	}
	if index, ok := state.GetInt("selectedTab"); ok {
		t.SetSelection(index)
	}
}

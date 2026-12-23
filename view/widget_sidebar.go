package view

import "slices"

// SidebarItem is one selectable navigation entry.
type SidebarItem struct {
	ID       string
	Label    string
	Icon     *Image
	Badge    string
	Disabled bool
}

// SidebarSection groups sidebar items under an optional heading.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// Sidebar displays grouped selectable navigation rows.
type Sidebar struct {
	*View
	sections      []SidebarSection
	entries       []sidebarEntry
	selected      string
	rowHeight     float32
	sectionHeight float32
	scrollY       float32
	onSelected    func(SidebarItem)
}

type sidebarEntry struct {
	section int
	item    int
	top     float32
	height  float32
}

// NewSidebar creates an empty sidebar.
func NewSidebar(ctx Context) *Sidebar {
	s := &Sidebar{rowHeight: 34, sectionHeight: 28}
	s.View = NewCustomView(ctx, s)
	s.SetFocusable(true)
	s.SetClickable(true)
	s.SetAccessibilityRole(AccessibilityGroup)
	return s
}

// SetSections replaces sidebar content.
func (s *Sidebar) SetSections(sections []SidebarSection) *Sidebar {
	if s == nil {
		return nil
	}
	s.sections = cloneSidebarSections(sections)
	s.rebuildEntries()
	s.scrollY = 0
	if scroll := enclosingScrollView(s.View); scroll != nil {
		scroll.ScrollToTop()
	}
	s.RequestLayout()
	s.Invalidate()
	return s
}

// SetSelectedID selects an item by ID.
func (s *Sidebar) SetSelectedID(id string) *Sidebar {
	if s == nil {
		return nil
	}
	if item, ok := s.itemByID(id); ok && !item.Disabled {
		s.selected = id
		s.revealItem(id)
		s.Invalidate()
	}
	return s
}

// SelectedID returns the selected item ID.
func (s *Sidebar) SelectedID() string {
	if s == nil {
		return ""
	}
	return s.selected
}

// OnSelected installs a selection callback.
func (s *Sidebar) OnSelected(fn func(SidebarItem)) *Sidebar {
	if s != nil {
		s.onSelected = fn
	}
	return s
}

// SetRowHeight sets item row height in DIPs.
func (s *Sidebar) SetRowHeight(height float32) *Sidebar {
	if s == nil || height <= 0 {
		return s
	}
	s.rowHeight = height
	s.rebuildEntries()
	s.RequestLayout()
	s.Invalidate()
	return s
}

// SetSectionHeight sets section heading height in DIPs.
func (s *Sidebar) SetSectionHeight(height float32) *Sidebar {
	if s == nil || height <= 0 {
		return s
	}
	s.sectionHeight = height
	s.rebuildEntries()
	s.RequestLayout()
	s.Invalidate()
	return s
}

func cloneSidebarSections(sections []SidebarSection) []SidebarSection {
	out := make([]SidebarSection, len(sections))
	for i, section := range sections {
		out[i] = section
		out[i].Items = append([]SidebarItem(nil), section.Items...)
	}
	return out
}

func (s *Sidebar) rebuildEntries() {
	s.entries = s.entries[:0]
	var top float32
	for sectionIndex, section := range s.sections {
		if section.Title != "" {
			top += s.sectionHeight
		}
		for itemIndex := range section.Items {
			s.entries = append(s.entries, sidebarEntry{
				section: sectionIndex,
				item:    itemIndex,
				top:     top,
				height:  s.rowHeight,
			})
			top += s.rowHeight
		}
	}
}

func (s *Sidebar) itemByID(id string) (SidebarItem, bool) {
	for _, section := range s.sections {
		for _, item := range section.Items {
			if item.ID == id {
				return item, true
			}
		}
	}
	return SidebarItem{}, false
}

func (s *Sidebar) totalHeight() float32 {
	if len(s.entries) == 0 {
		return 0
	}
	last := s.entries[len(s.entries)-1]
	return last.top + last.height
}

// MeasureContent implements Measurer.
func (s *Sidebar) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	if s == nil {
		return Size{}
	}
	desiredWidth := float32(160)
	if c != nil {
		p := s.labelPaint(v, false)
		for _, section := range s.sections {
			if section.Title != "" {
				desiredWidth = max(desiredWidth, c.MeasureText(section.Title, p).Width+24)
			}
			for _, item := range section.Items {
				w := c.MeasureText(item.Label, p).Width + 48
				if item.Badge != "" {
					w += c.MeasureText(item.Badge, p).Width + 24
				}
				desiredWidth = max(desiredWidth, w)
			}
		}
	}
	return Size{Width: desiredWidth, Height: s.totalHeight()}
}

// DrawContent implements Drawer.
func (s *Sidebar) DrawContent(v *View, c Canvas, bounds Rect) {
	if s == nil || v == nil || c == nil {
		return
	}
	t := v.Theme()
	c.DrawRect(bounds, Paint{Color: t.Surface})
	selected := t.Accent.Alpha(0.16)
	for _, entry := range s.entries {
		item := s.sections[entry.section].Items[entry.item]
		top := entry.top - s.scrollY
		if top+entry.height < bounds.Top || top > bounds.Bottom {
			continue
		}
		row := Rect{Left: 6, Top: top + 1, Right: bounds.Right - 6, Bottom: top + entry.height - 1}
		if item.ID == s.selected {
			c.DrawRoundRect(row, 6, Paint{Color: selected})
		}
		x := float32(12)
		if item.Icon != nil {
			icon := Rect{Left: x, Top: top + (entry.height-18)/2, Right: x + 18, Bottom: top + (entry.height+18)/2}
			c.DrawImage(item.Icon, icon, Paint{Color: RGBA(255, 255, 255, v.effectiveAlpha())})
			x += 26
		}
		p := s.labelPaint(v, item.Disabled)
		if item.ID == s.selected {
			p.Bold = true
		}
		textY := top + (entry.height-p.TextSize*1.4)/2 + p.TextSize*1.1
		c.DrawText(item.Label, x, textY, p)
		if item.Badge != "" {
			bp := s.labelPaint(v, false)
			bp.Color = t.TextMuted
			bp.TextSize = max(10, bp.TextSize-2)
			size := c.MeasureText(item.Badge, bp)
			bx := bounds.Right - size.Width - 12
			br := Rect{Left: bx - 6, Top: top + entry.height/2 - 9, Right: bx + size.Width + 6, Bottom: top + entry.height/2 + 9}
			c.DrawRoundRect(br, 9, Paint{Color: t.Border.Alpha(0.5)})
			c.DrawText(item.Badge, bx, top+entry.height/2+size.Height*0.25, bp)
		}
	}
	var sectionTop float32
	for _, section := range s.sections {
		if section.Title != "" {
			y := sectionTop - s.scrollY
			if y+s.sectionHeight > 0 && y < bounds.Bottom {
				p := s.labelPaint(v, false)
				p.Color = t.TextMuted
				p.TextSize = max(10, p.TextSize-2)
				p.Bold = true
				c.DrawText(section.Title, 12, y+s.sectionHeight*0.75, p)
			}
			sectionTop += s.sectionHeight
		}
		sectionTop += float32(len(section.Items)) * s.rowHeight
	}
}

func (s *Sidebar) labelPaint(v *View, disabled bool) Paint {
	c := v.resolvedTextColor().Alpha(v.effectiveAlpha())
	if disabled {
		c = v.Theme().TextMuted.Alpha(0.6 * v.effectiveAlpha())
	}
	return Paint{Color: c, TextSize: v.resolvedFontSize(), Bold: v.resolvedBold()}
}

// OnMouseDown selects the item under the pointer.
func (s *Sidebar) HandleMouseDown(v *View, ev *Event) {
	if s == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	v.RequestFocus()
	if entry, ok := s.entryAt(ev.OffsetY); ok {
		item := s.sections[entry.section].Items[entry.item]
		if item.Disabled {
			return
		}
		s.selectItem(item)
		ev.PreventDefault()
	}
}

// OnWheel scrolls the sidebar.
func (s *Sidebar) HandleWheel(v *View, ev *Event) {
	if s == nil || ev == nil || ev.DeltaY == 0 {
		return
	}
	if enclosingScrollView(v) != nil {
		return
	}
	maxScroll := max(0, s.totalHeight()-v.GetHeight())
	s.scrollY = clampFloat(s.scrollY+ev.DeltaY*36, 0, maxScroll)
	s.Invalidate()
	ev.PreventDefault()
	ev.StopPropagation()
}

// OnKeyDown navigates enabled items.
func (s *Sidebar) HandleKeyDown(v *View, ev *Event) {
	if s == nil || ev == nil {
		return
	}
	if ev.Key != KeyUp && ev.Key != KeyDown {
		return
	}
	index := s.selectedEntryIndex()
	step := 1
	if ev.Key == KeyUp {
		step = -1
	}
	for next := index + step; next >= 0 && next < len(s.entries); next += step {
		item := s.sections[s.entries[next].section].Items[s.entries[next].item]
		if !item.Disabled {
			s.selectItem(item)
			s.revealItem(item.ID)
			ev.PreventDefault()
			return
		}
	}
}

func (s *Sidebar) selectedEntryIndex() int {
	return slices.IndexFunc(s.entries, func(entry sidebarEntry) bool {
		return s.sections[entry.section].Items[entry.item].ID == s.selected
	})
}

func (s *Sidebar) entryAt(y float32) (sidebarEntry, bool) {
	y += s.scrollY
	for _, entry := range s.entries {
		if y >= entry.top && y < entry.top+entry.height {
			return entry, true
		}
	}
	return sidebarEntry{}, false
}

func (s *Sidebar) selectItem(item SidebarItem) {
	if item.ID == s.selected {
		return
	}
	s.selected = item.ID
	s.Invalidate()
	if s.onSelected != nil {
		s.onSelected(item)
	}
}

func (s *Sidebar) revealItem(id string) {
	for _, entry := range s.entries {
		item := s.sections[entry.section].Items[entry.item]
		if item.ID != id {
			continue
		}
		if revealInScrollView(s.View, entry.top, entry.top+entry.height) {
			return
		}
		height := s.GetHeight()
		if entry.top < s.scrollY {
			s.scrollY = entry.top
		} else if entry.top+entry.height > s.scrollY+height {
			s.scrollY = entry.top + entry.height - height
		}
		s.scrollY = max(s.scrollY, 0)
		s.Invalidate()
		return
	}
}

// SaveViewState stores selection and scroll.
func (s *Sidebar) SaveViewState(_ *View, state StateWriter) {
	if s != nil && state != nil {
		state.PutString("selected", s.selected)
		if enclosingScrollView(s.View) == nil {
			state.PutFloat("scrollY", s.scrollY)
		}
	}
}

// RestoreViewState restores selection and scroll.
func (s *Sidebar) RestoreViewState(v *View, state StateReader) {
	if s == nil || state == nil {
		return
	}
	if id, ok := state.GetString("selected"); ok {
		s.selected = id
	}
	if scroll, ok := state.GetFloat("scrollY"); ok {
		s.scrollY = max(scroll, 0)
	}
	if v != nil {
		v.Invalidate()
	}
}

package view

import (
	"slices"
	"strings"
)

// TreeNode describes one tree entry.
type TreeNode struct {
	ID    string
	Label string
	Icon  *Image
	// SVG is an optional vector icon used when Icon is nil.
	SVG      *SVG
	Children []TreeNode
	Disabled bool
	// Color overrides the row text color, for example to highlight a
	// pinned or errored node.
	Color Color
	// Background overrides the normal row background unless the row is
	// selected. It is useful for pinned, warning or loading rows.
	Background Color
	// Badge is secondary text drawn at the trailing edge of the row.
	Badge string
	// Trailing is optional secondary text drawn in a fixed trailing action
	// area. OnTrailingClick receives clicks in that area.
	Trailing        string
	TrailingColor   Color
	OnTrailingClick func(TreeNode)
	// HasChildren keeps the expand marker visible for a lazy node whose
	// Children have not been loaded yet.
	HasChildren bool
}

// TreeView displays an expandable hierarchy.
type TreeView struct {
	*View
	nodes          []TreeNode
	expanded       map[string]bool
	selected       string
	onSelect       func(TreeNode)
	onNodeClick    func(TreeNode, *Event)
	onNodeDblClick func(TreeNode, *Event)
	onNodeContext  func(TreeNode, *Event)
	onExpand       func(TreeNode, bool)
	rowHeight      float32
	indent         float32
	viewportTop    float32
	viewportHeight float32
	entries        []treeEntry
}

type treeEntry struct {
	node   TreeNode
	depth  int
	parent string
}

// NewTreeView creates an empty tree.
func NewTreeView(ctx Context) *TreeView {
	t := &TreeView{
		expanded:  make(map[string]bool),
		rowHeight: 30,
		indent:    18,
	}
	t.View = NewCustomView(ctx, t)
	t.SetFocusable(true)
	t.SetClickable(true)
	t.SetAccessibilityRole(AccessibilityGroup)
	return t
}

// SetNodes replaces tree data.
func (t *TreeView) SetNodes(nodes []TreeNode) *TreeView {
	if t == nil {
		return nil
	}
	t.nodes = cloneTreeNodes(nodes)
	t.rebuildEntries()
	t.RequestLayout()
	t.Invalidate()
	return t
}

// SetExpanded expands or collapses an item.
func (t *TreeView) SetExpanded(id string, expanded bool) *TreeView {
	if t == nil {
		return nil
	}
	changed := t.expanded[id] != expanded
	if expanded {
		t.expanded[id] = true
	} else {
		delete(t.expanded, id)
	}
	t.rebuildEntries()
	t.RequestLayout()
	t.Invalidate()
	if changed && t.onExpand != nil {
		if node, ok := t.nodeByID(id); ok {
			t.onExpand(node, expanded)
		}
	}
	return t
}

func (t *TreeView) nodeByID(id string) (TreeNode, bool) {
	var found TreeNode
	ok := false
	var walk func([]TreeNode)
	walk = func(nodes []TreeNode) {
		for _, node := range nodes {
			if ok {
				return
			}
			if node.ID == id {
				found = node
				ok = true
				return
			}
			walk(node.Children)
		}
	}
	walk(t.nodes)
	return found, ok
}

func (t *TreeView) nodeExpandable(node TreeNode) bool {
	return len(node.Children) > 0 || node.HasChildren
}

// ExpandAll expands every node.
func (t *TreeView) ExpandAll() *TreeView {
	if t == nil {
		return nil
	}
	var walk func([]TreeNode)
	walk = func(nodes []TreeNode) {
		for _, node := range nodes {
			if len(node.Children) > 0 {
				t.expanded[node.ID] = true
				walk(node.Children)
			}
		}
	}
	walk(t.nodes)
	t.rebuildEntries()
	t.RequestLayout()
	t.Invalidate()
	return t
}

// CollapseAll collapses every node.
func (t *TreeView) CollapseAll() *TreeView {
	if t == nil {
		return nil
	}
	t.expanded = make(map[string]bool)
	t.rebuildEntries()
	t.RequestLayout()
	t.Invalidate()
	return t
}

// SetSelectedID selects a node.
func (t *TreeView) SetSelectedID(id string) *TreeView {
	if t == nil {
		return nil
	}
	for _, entry := range t.entries {
		if entry.node.ID == id && !entry.node.Disabled {
			t.selected = id
			t.Invalidate()
			break
		}
	}
	return t
}

// Selected returns the selected node.
func (t *TreeView) Selected() (TreeNode, bool) {
	if t == nil {
		return TreeNode{}, false
	}
	for _, entry := range t.entries {
		if entry.node.ID == t.selected {
			return entry.node, true
		}
	}
	return TreeNode{}, false
}

// OnSelect installs a selection callback.
func (t *TreeView) OnSelect(fn func(TreeNode)) *TreeView {
	if t != nil {
		t.onSelect = fn
	}
	return t
}

// OnNodeClick installs a left-click callback that also receives the input
// event and its modifiers. It runs after OnSelect.
func (t *TreeView) OnNodeClick(fn func(TreeNode, *Event)) *TreeView {
	if t != nil {
		t.onNodeClick = fn
	}
	return t
}

// OnNodeDblClick installs a double-click callback. When no callback is
// installed a double click toggles the node's expansion.
func (t *TreeView) OnNodeDblClick(fn func(TreeNode, *Event)) *TreeView {
	if t != nil {
		t.onNodeDblClick = fn
	}
	return t
}

// OnNodeContextMenu installs a right-click callback. The target node is
// selected before the callback runs.
func (t *TreeView) OnNodeContextMenu(fn func(TreeNode, *Event)) *TreeView {
	if t != nil {
		t.onNodeContext = fn
	}
	return t
}

// OnExpand installs a callback for SetExpanded and arrow clicks. ExpandAll and
// CollapseAll do not fire it.
func (t *TreeView) OnExpand(fn func(TreeNode, bool)) *TreeView {
	if t != nil {
		t.onExpand = fn
	}
	return t
}

// IsExpanded reports whether a node is expanded.
func (t *TreeView) IsExpanded(id string) bool {
	return t != nil && t.expanded[id]
}

// SetRowHeight changes row height.
func (t *TreeView) SetRowHeight(height float32) *TreeView {
	if t != nil && height > 0 {
		t.rowHeight = height
		t.RequestLayout()
		t.Invalidate()
	}
	return t
}

func (t *TreeView) contentHeight() float32 {
	if t == nil {
		return 0
	}
	return float32(len(t.entries)) * t.rowHeight
}

func (t *TreeView) setScrollViewport(top, height float32) {
	if t == nil {
		return
	}
	if t.viewportTop == top && t.viewportHeight == height {
		return
	}
	t.viewportTop = max(0, top)
	t.viewportHeight = max(0, height)
	t.Invalidate()
}

func cloneTreeNodes(nodes []TreeNode) []TreeNode {
	out := make([]TreeNode, len(nodes))
	for i, node := range nodes {
		out[i] = node
		out[i].Children = cloneTreeNodes(node.Children)
	}
	return out
}

func (t *TreeView) rebuildEntries() {
	t.entries = t.entries[:0]
	var walk func([]TreeNode, int, string)
	walk = func(nodes []TreeNode, depth int, parent string) {
		for _, node := range nodes {
			t.entries = append(t.entries, treeEntry{node: node, depth: depth, parent: parent})
			if len(node.Children) > 0 && t.expanded[node.ID] {
				walk(node.Children, depth+1, node.ID)
			}
		}
	}
	walk(t.nodes, 0, "")
}

// MeasureContent implements Measurer.
func (t *TreeView) MeasureContent(v *View, c Canvas, _, _ MeasureSpec) Size {
	if t == nil {
		return Size{}
	}
	width := float32(160)
	if c != nil {
		p := Paint{TextSize: v.resolvedFontSize()}
		for _, entry := range t.entries {
			width = max(width, float32(entry.depth)*t.indent+c.MeasureText(entry.node.Label, p).Width+60)
		}
	}
	return Size{Width: width, Height: float32(len(t.entries)) * t.rowHeight}
}

// DrawContent implements Drawer.
func (t *TreeView) DrawContent(v *View, c Canvas, bounds Rect) {
	if t == nil || v == nil || c == nil {
		return
	}
	theme := v.Theme()
	textColor := v.resolvedTextColor()
	if textColor.A == 0 {
		textColor = theme.Colors.OnSurface
		if textColor.A == 0 {
			textColor = theme.text()
		}
	}
	p := Paint{Color: textColor, TextSize: v.resolvedFontSize()}
	viewportTop := t.viewportTop
	viewportHeight := t.viewportHeight
	if viewportHeight <= 0 {
		viewportHeight = bounds.Height()
	}
	first := max(0, int(viewportTop/t.rowHeight))
	last := min(len(t.entries), first+int(viewportHeight/t.rowHeight)+2)
	for index := first; index < last; index++ {
		entry := t.entries[index]
		y := float32(index) * t.rowHeight
		row := Rect{Top: y + 1, Right: bounds.Right, Bottom: y + t.rowHeight - 1}
		if entry.node.ID == t.selected {
			c.DrawRoundRect(row, 5, Paint{Color: theme.Accent.Alpha(0.16)})
		} else if entry.node.Background.A != 0 {
			c.DrawRoundRect(row, 5, Paint{Color: entry.node.Background})
		}
		x := float32(entry.depth) * t.indent
		if t.nodeExpandable(entry.node) {
			marker := "›"
			if t.expanded[entry.node.ID] {
				marker = "⌄"
			}
			c.DrawText(marker, x+4, y+t.rowHeight*0.7, p)
		}
		x += 22
		cp := p
		switch {
		case entry.node.Disabled:
			cp.Color = theme.TextMuted
		case entry.node.Color.A != 0:
			cp.Color = entry.node.Color
		}
		if entry.node.Icon != nil {
			c.DrawImage(entry.node.Icon, Rect{Left: x, Top: y + 6, Right: x + 18, Bottom: y + 24}, Paint{})
			x += 24
		} else if entry.node.SVG != nil {
			entry.node.SVG.Draw(c, Rect{Left: x, Top: y + 6, Right: x + 18, Bottom: y + 24}, cp.Color, v.Density())
			x += 24
		}
		labelRight := bounds.Right - 6
		if entry.node.Trailing != "" {
			tp := Paint{Color: theme.TextMuted, TextSize: max(p.TextSize-1, 8)}
			if entry.node.TrailingColor.A != 0 {
				tp.Color = entry.node.TrailingColor
			}
			trailing := c.MeasureText(entry.node.Trailing, tp)
			labelRight = max(x, bounds.Right-6-trailing.Width-10)
			c.DrawText(entry.node.Trailing, bounds.Right-6-trailing.Width, y+t.rowHeight*0.7, tp)
		}
		if entry.node.Badge != "" {
			bp := Paint{Color: theme.TextMuted, TextSize: max(p.TextSize-1, 8)}
			badgeText := c.MeasureText(entry.node.Badge, bp)
			badgeWidth := badgeText.Width + 10
			badge := Rect{
				Left:   max(bounds.Right-badgeWidth-6, x),
				Top:    y + 4,
				Right:  bounds.Right - 6,
				Bottom: y + t.rowHeight - 4,
			}
			c.DrawRoundRect(badge, 7, Paint{Color: theme.SurfaceHover})
			c.DrawText(entry.node.Badge, badge.Left+5, y+t.rowHeight*0.7, bp)
			labelRight = badge.Left - 6
		}
		labelWidth := max(labelRight-x, 24)
		label := ellipsizeText(c, entry.node.Label, cp, labelWidth)
		if label != "" {
			DrawTextLayout(c, label, x, y+t.rowHeight*0.7, cp)
		}
	}
}

// OnMouseDown selects or expands a row.
func (t *TreeView) HandleMouseDown(v *View, ev *Event) {
	if t == nil || ev == nil || ev.Button != MouseLeft {
		return
	}
	v.RequestFocus()
	index := int(ev.OffsetY / t.rowHeight)
	if index < 0 || index >= len(t.entries) {
		return
	}
	entry := t.entries[index]
	if entry.node.Disabled {
		return
	}
	markerRight := float32(entry.depth)*t.indent + 26
	if entry.node.OnTrailingClick != nil && ev.OffsetX >= v.GetWidth()-36 {
		entry.node.OnTrailingClick(entry.node)
		return
	}
	if t.nodeExpandable(entry.node) && ev.OffsetX <= markerRight {
		t.SetExpanded(entry.node.ID, !t.expanded[entry.node.ID])
		return
	}
	t.selected = entry.node.ID
	t.Invalidate()
	if t.onSelect != nil {
		t.onSelect(entry.node)
	}
	if t.onNodeClick != nil {
		t.onNodeClick(entry.node, ev)
	}
}

// HandleDblClick opens a node. Without an OnNodeDblClick callback a double
// click toggles expansion, matching the arrow.
func (t *TreeView) HandleDblClick(v *View, ev *Event) {
	if t == nil || ev == nil {
		return
	}
	index := int(ev.OffsetY / t.rowHeight)
	if index < 0 || index >= len(t.entries) {
		return
	}
	entry := t.entries[index]
	if entry.node.Disabled {
		return
	}
	if t.onNodeDblClick != nil {
		t.onNodeDblClick(entry.node, ev)
		return
	}
	if t.nodeExpandable(entry.node) {
		t.SetExpanded(entry.node.ID, !t.expanded[entry.node.ID])
	}
}

// HandleContextMenu selects a node and reports a right click.
func (t *TreeView) HandleContextMenu(v *View, ev *Event) {
	if t == nil || ev == nil {
		return
	}
	index := int(ev.OffsetY / t.rowHeight)
	if index < 0 || index >= len(t.entries) {
		return
	}
	entry := t.entries[index]
	if entry.node.Disabled {
		return
	}
	t.selected = entry.node.ID
	t.Invalidate()
	if t.onNodeContext != nil {
		t.onNodeContext(entry.node, ev)
	}
}

// OnKeyDown navigates and expands the tree.
func (t *TreeView) HandleKeyDown(_ *View, ev *Event) {
	if t == nil || ev == nil || len(t.entries) == 0 {
		return
	}
	index := t.selectedIndex()
	if index < 0 {
		index = 0
	}
	entry := t.entries[index]
	switch ev.Key {
	case KeyUp:
		for index--; index >= 0; index-- {
			if !t.entries[index].node.Disabled {
				t.chooseEntry(index)
				break
			}
		}
	case KeyDown:
		for index++; index < len(t.entries); index++ {
			if !t.entries[index].node.Disabled {
				t.chooseEntry(index)
				break
			}
		}
	case KeyRight:
		if len(entry.node.Children) > 0 {
			if !t.expanded[entry.node.ID] {
				t.SetExpanded(entry.node.ID, true)
			} else if index+1 < len(t.entries) && t.entries[index+1].depth > entry.depth {
				t.chooseEntry(index + 1)
			}
		}
	case KeyLeft:
		if t.expanded[entry.node.ID] {
			t.SetExpanded(entry.node.ID, false)
		} else if entry.parent != "" {
			for i, candidate := range t.entries {
				if candidate.node.ID == entry.parent {
					t.chooseEntry(i)
					break
				}
			}
		}
	default:
		return
	}
	ev.PreventDefault()
}

func (t *TreeView) selectedIndex() int {
	return slices.IndexFunc(t.entries, func(entry treeEntry) bool {
		return entry.node.ID == t.selected
	})
}

func (t *TreeView) chooseEntry(index int) {
	if index < 0 || index >= len(t.entries) {
		return
	}
	entry := t.entries[index]
	t.selected = entry.node.ID
	t.revealIndex(index)
	t.Invalidate()
	if t.onSelect != nil {
		t.onSelect(entry.node)
	}
}

func (t *TreeView) revealIndex(index int) {
	top := float32(index) * t.rowHeight
	revealInScrollView(t.View, top, top+t.rowHeight)
}

// SaveViewState stores expansion and selection.
func (t *TreeView) SaveViewState(_ *View, state StateWriter) {
	if t == nil || state == nil {
		return
	}
	ids := make([]string, 0, len(t.expanded))
	for id, open := range t.expanded {
		if open {
			ids = append(ids, id)
		}
	}
	state.PutString("expanded", strings.Join(ids, "\x1f"))
	state.PutString("selected", t.selected)
}

// RestoreViewState restores expansion and selection.
func (t *TreeView) RestoreViewState(v *View, state StateReader) {
	if t == nil || state == nil {
		return
	}
	if value, ok := state.GetString("expanded"); ok {
		t.expanded = make(map[string]bool)
		for _, id := range strings.Split(value, "\x1f") {
			if id != "" {
				t.expanded[id] = true
			}
		}
		t.rebuildEntries()
	}
	if id, ok := state.GetString("selected"); ok {
		t.SetSelectedID(id)
	}
	if v != nil {
		v.RequestLayout()
		v.Invalidate()
	}
}

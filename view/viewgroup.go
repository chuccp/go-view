package view

import "slices"

// ViewGroup is a View that can contain other views.
type ViewGroup struct {
	*View
}

// NewViewGroup creates an empty container. It has no layout behavior; use
// LinearLayout, FlexLayout, GridLayout, FrameLayout or a custom Layouter.
func NewViewGroup(ctx Context) *ViewGroup {
	return &ViewGroup{View: NewView(ctx)}
}

// NewCustomViewGroup creates a container whose layout behavior is content.
func NewCustomViewGroup(ctx Context, content any) *ViewGroup {
	return &ViewGroup{View: NewCustomView(ctx, content)}
}

// AddView appends child. If child already has a parent it is moved here. The
// optional params replace the child's layout parameters.
func (g *ViewGroup) AddView(child ViewRef, params ...LayoutParams) *ViewGroup {
	if g == nil || g.View == nil || child == nil {
		return g
	}
	base := child.BaseView()
	if base == nil || base == g.View {
		return g
	}
	if isWithinView(g.View, base) {
		return g // would create a cycle
	}
	if len(params) > 0 {
		base.lp = params[0].clone()
	}
	if base.parent == g {
		g.RequestLayout()
		return g
	}
	if base.parent != nil {
		base.parent.removeChild(base)
	} else if base.root != nil {
		// The view was the content root of another window; detach it there.
		base.root.SetContent(nil)
	}
	base.parent = g
	g.children = append(g.children, base)
	g.layerChildren = nil
	g.arrangedChildren = nil
	if g.root != nil {
		base.attachTo(g.root)
	}
	g.RequestLayout()
	return g
}

// RemoveView removes child and returns whether it was found.
func (g *ViewGroup) RemoveView(child ViewRef) bool {
	if g == nil || child == nil {
		return false
	}
	base := child.BaseView()
	if base == nil {
		return false
	}
	removed := g.removeChild(base)
	if removed {
		g.RequestLayout()
	}
	return removed
}

func (g *ViewGroup) removeChild(child *View) bool {
	if g == nil || g.View == nil || child == nil {
		return false
	}
	for i, c := range g.children {
		if c != child {
			continue
		}
		if child.root != nil {
			child.root.forget(child)
		}
		child.detachFromRoot()
		g.children = append(g.children[:i], g.children[i+1:]...)
		g.layerChildren = nil
		g.arrangedChildren = nil
		child.parent = nil
		return true
	}
	return false
}

// RemoveAllViews removes every child.
func (g *ViewGroup) RemoveAllViews() {
	if g == nil || g.View == nil {
		return
	}
	for _, child := range g.children {
		if child.root != nil {
			child.root.forget(child)
		}
		child.detachFromRoot()
		child.parent = nil
	}
	g.children = nil
	g.RequestLayout()
}

// ReplaceContent replaces all children with content using fill-parent layout.
// An empty content value only clears the group.
func (g *ViewGroup) ReplaceContent(content ViewRef) {
	if g == nil || g.View == nil {
		return
	}
	g.RemoveAllViews()
	if content == nil {
		return
	}
	g.AddView(content, LayoutParams{Width: MatchParent, Height: MatchParent})
}

// GetChildCount returns the number of children.
func (g *ViewGroup) GetChildCount() int {
	if g == nil || g.View == nil {
		return 0
	}
	return len(g.children)
}

// GetChildAt returns the child at index, or nil.
func (g *ViewGroup) GetChildAt(index int) *View {
	if g == nil || g.View == nil || index < 0 || index >= len(g.children) {
		return nil
	}
	return g.children[index]
}

// IndexOfChild returns the child's index, or -1.
func (g *ViewGroup) IndexOfChild(child ViewRef) int {
	if g == nil || g.View == nil || child == nil {
		return -1
	}
	return slices.Index(g.children, child.BaseView())
}

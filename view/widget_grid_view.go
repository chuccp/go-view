package view

// GridAdapter supplies cells to GridView. BindView may reuse convertView and
// must return either that view or a newly created ViewRef.
type GridAdapter interface {
	Count() int
	BindView(ctx Context, position int, convertView ViewRef) ViewRef
}

// GridView is the convenience API for VirtualListView + GridLayoutManager.
type GridView struct {
	*VirtualListView
	adapter GridAdapter
	grid    *GridLayoutManager
	bridge  *gridAdapterBridge
}

type gridAdapterBridge struct {
	ctx     Context
	adapter GridAdapter
}

// NewGridView creates a virtualized grid.
func NewGridView(ctx Context) *GridView {
	grid := NewGridLayoutManager(0).SetCellSize(96, 96).SetGap(8)
	list := NewVirtualListView(ctx)
	list.SetLayoutManager(grid)
	return &GridView{grid: grid, VirtualListView: list}
}

// SetAdapter replaces the grid data source.
func (g *GridView) SetAdapter(adapter GridAdapter) *GridView {
	if g == nil {
		return nil
	}
	g.adapter = adapter
	g.bridge = &gridAdapterBridge{ctx: g.ctx, adapter: adapter}
	g.VirtualListView.SetAdapter(g.bridge)
	return g
}

// Adapter returns the current grid adapter.
func (g *GridView) Adapter() GridAdapter {
	if g == nil {
		return nil
	}
	return g.adapter
}

// SetCellSize sets nominal grid cell dimensions.
func (g *GridView) SetCellSize(width, height float32) *GridView {
	if g != nil {
		g.grid.SetCellSize(width, height)
		g.RequestLayout()
	}
	return g
}

// SetGap sets spacing between cells.
func (g *GridView) SetGap(gap float32) *GridView {
	if g != nil {
		g.grid.SetGap(gap)
		g.RequestLayout()
	}
	return g
}

// SetColumnCount sets a fixed column count. Zero enables automatic columns.
func (g *GridView) SetColumnCount(columns int) *GridView {
	if g != nil {
		g.grid.SetColumnCount(columns)
		g.RequestLayout()
	}
	return g
}

// SetScrollbarVisible controls the grid scrollbar.
func (g *GridView) SetScrollbarVisible(visible bool) *GridView {
	if g != nil {
		options := g.scrollbar.Options()
		options.Visible = visible
		g.SetScrollbar(options)
	}
	return g
}

// SetScrollbarWidth sets the grid scrollbar thickness.
func (g *GridView) SetScrollbarWidth(width float32) *GridView {
	if g != nil {
		options := g.scrollbar.Options()
		options.Width = width
		g.SetScrollbar(options)
	}
	return g
}

// NotifyDataSetChanged rebinds the visible grid.
func (g *GridView) NotifyDataSetChanged() {
	if g != nil {
		g.VirtualListView.NotifyDataSetChanged()
	}
}

// ScrollTo sets the vertical grid offset.
func (g *GridView) ScrollTo(offset float32) *GridView {
	if g != nil {
		g.VirtualListView.ScrollTo(offset)
	}
	return g
}

// ScrollToPosition reveals a grid position.
func (g *GridView) ScrollToPosition(position int) *GridView {
	if g != nil {
		g.VirtualListView.ScrollToPosition(position)
	}
	return g
}

// GetChildAtPosition returns the attached item at position.
func (g *GridView) GetChildAtPosition(position int) ViewRef {
	if g == nil {
		return nil
	}
	return g.VirtualListView.GetChildAtPosition(position)
}

func (a *gridAdapterBridge) Count() int {
	if a == nil || a.adapter == nil {
		return 0
	}
	return max(a.adapter.Count(), 0)
}

func (*gridAdapterBridge) ViewType(int) ItemViewType { return 0 }

func (*gridAdapterBridge) CreateViewHolder(Context, ItemViewType) *ViewHolder {
	return &ViewHolder{Position: -1, StableID: NoStableID}
}

func (a *gridAdapterBridge) BindViewHolder(holder *ViewHolder, position int, _ ...any) {
	if a == nil || a.adapter == nil || holder == nil {
		return
	}
	var convert ViewRef
	if holder.View != nil {
		convert = holder.View
	}
	holder.View = a.adapter.BindView(a.ctx, position, convert)
}

func (a *gridAdapterBridge) StableID(position int) int64 {
	if stable, ok := a.adapter.(StableIDAdapter); ok {
		return stable.StableID(position)
	}
	return NoStableID
}

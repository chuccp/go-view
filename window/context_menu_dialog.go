package window

import (
	"math"

	"github.com/chuccp/go-view/view"
)

const (
	contextMenuWidth = 264
)

// ContextMenuResult reports the selected context-menu item.
type ContextMenuResult = view.ContextMenuResult

// ContextMenuDialog is a reusable transient context menu. It uses a separate
// borderless popup surface so the menu may extend beyond the owner Window.
type ContextMenuDialog struct {
	ctx           *Context
	items         []view.ContextMenuItem
	popup         *textContextMenuPopup
	popover       *view.Popover
	overlay       bool
	menuWidth     float32
	onResult      func(*ContextMenuResult)
	generation    uint64
	hasSelection  bool
	selectedIndex int
}

// ContextMenu creates a context menu for ctx.
func ContextMenu(ctx *Context, items []view.ContextMenuItem, options ...Option) *ContextMenuDialog {
	config := configureDialog(options...)
	return &ContextMenuDialog{
		ctx:       ctx,
		items:     append([]view.ContextMenuItem(nil), items...),
		overlay:   config.overlay,
		menuWidth: defaultIfNonPositiveFloat(config.menuWidth, contextMenuWidth),
	}
}

// NewContextMenu creates a context menu owned by c.
func (c *Context) NewContextMenu(items []view.ContextMenuItem) view.ContextMenuSession {
	return ContextMenu(c, items)
}

// Show opens the menu at client coordinates x,y. The panel appears at the
// pointer and may cross the owner Window boundary; it is constrained only by
// the nearest display work area.
func (m *ContextMenuDialog) Show(
	x, y float32,
	onResult func(*ContextMenuResult),
) bool {
	if m == nil || m.ctx == nil || len(m.items) == 0 {
		return false
	}
	if active := m.ctx.menu; active != nil {
		active.Close()
	}
	m.generation++
	generation := m.generation
	m.onResult = onResult
	m.hasSelection = false
	m.selectedIndex = -1
	if m.overlay {
		return m.showOverlay(generation, x, y)
	}
	return m.showPopup(generation, x, y)
}

func (m *ContextMenuDialog) showPopup(generation uint64, x, y float32) bool {
	width, height := contextMenuPanelSize(m.items, int(math.Round(float64(m.menuWidth))))
	placement := placeContextMenu(m.ctx, x, y, width, height)
	popup := &textContextMenuPopup{
		parent:     m.ctx,
		owner:      m,
		generation: generation,
		items:      append([]view.ContextMenuItem(nil), m.items...),
		screenX:    placement.windowX,
		screenY:    placement.windowY,
		width:      placement.windowWidth,
		height:     placement.windowHeight,
	}
	ok := m.ctx.StartRootWindowWithOptions(
		NewIntent(func() Window { return popup }),
		WithTitle("Context menu"),
		WithSize(popup.width, popup.height),
		WithTitleBar(TitleBarFrameless),
		WithAlwaysOnTop(true),
		WithUtility(true),
		WithPopup(true),
		WithShadow(true),
		withImmediatePaint(),
	)
	if !ok {
		m.detach()
		return false
	}
	m.popup = popup
	m.ctx.menu = m
	return true
}

func (m *ContextMenuDialog) showOverlay(generation uint64, x, y float32) bool {
	panel := view.BuildContextMenuViewWithSelection(
		m.ctx,
		m.items,
		func(index int) {
			m.hasSelection = true
			m.selectedIndex = index
		},
		func() { m.Close() },
	)
	popover := view.NewPopover(m.ctx, panel,
		view.WithAnchorRect(view.Rect{
			Left: float32(math.Round(float64(x))),
			Top:  float32(math.Round(float64(y))),
		}),
		view.WithWidth(m.menuWidth),
		view.WithDismiss(func() {
			m.popover = nil
			if generation != m.generation {
				return
			}
			if m.hasSelection {
				m.selected(generation, m.selectedIndex)
				return
			}
			m.dismissed(generation)
		}),
	)
	if !popover.Show() {
		m.detach()
		return false
	}
	m.popover = popover
	m.ctx.menu = m
	return true
}

// Close dismisses the menu. The result callback receives Dismissed=true.
func (m *ContextMenuDialog) Close() bool {
	if m == nil {
		return false
	}
	if m.popover != nil && m.popover.IsShowing() {
		m.popover.Dismiss()
		m.detach()
		return true
	}
	if m.popup != nil {
		m.popup.close()
		m.detach()
		return true
	}
	return false
}

// IsOpen reports whether the popup is currently visible.
func (m *ContextMenuDialog) IsOpen() bool {
	if m == nil {
		return false
	}
	if m.popover != nil {
		return m.popover.IsShowing()
	}
	return m.popup != nil && !m.popup.closing
}

func (m *ContextMenuDialog) selected(generation uint64, index int) {
	if m == nil || generation != m.generation || index < 0 || index >= len(m.items) {
		return
	}
	callback := m.onResult
	result := &ContextMenuResult{Index: index, Item: m.items[index]}
	m.onResult = nil
	m.hasSelection = false
	m.detach()
	if callback != nil {
		callback(result)
	}
}

func (m *ContextMenuDialog) dismissed(generation uint64) {
	if m == nil || generation != m.generation {
		return
	}
	callback := m.onResult
	m.onResult = nil
	m.hasSelection = false
	m.detach()
	if callback != nil {
		callback(&ContextMenuResult{Index: -1, Dismissed: true})
	}
}

func (m *ContextMenuDialog) detach() {
	if m != nil && m.ctx != nil && m.ctx.menu == m {
		m.ctx.menu = nil
	}
}

type textContextMenuPopup struct {
	parent        *Context
	ctx           *Context
	items         []view.ContextMenuItem
	owner         *ContextMenuDialog
	generation    uint64
	screenX       int
	screenY       int
	width         int
	height        int
	closing       bool
	hasSelection  bool
	selectedIndex int
}

type contextMenuPlacement struct {
	panelX       int
	panelY       int
	windowX      int
	windowY      int
	windowWidth  int
	windowHeight int
}

func placeContextMenu(ctx *Context, x, y float32, width, height int) contextMenuPlacement {
	originX, originY := ctx.GetWindow().ClientOrigin()
	panelX := originX + int(math.Round(float64(x)))
	panelY := originY + int(math.Round(float64(y)))
	work := view.Rect{
		Right:  float32(panelX + width + 1),
		Bottom: float32(panelY + height + 1),
	}
	if ctx != nil && ctx.core != nil && ctx.core.appHost != nil {
		screens := ctx.core.appHost.screenManager()
		if display, ok := screens.Nearest(view.Rect{
			Left: float32(panelX), Top: float32(panelY),
			Right: float32(panelX), Bottom: float32(panelY),
		}); ok {
			work = display.WorkArea
		}
	}
	if panelX+width > int(math.Round(float64(work.Right))) {
		panelX = int(math.Round(float64(work.Right))) - width
	}
	if panelY+height > int(math.Round(float64(work.Bottom))) {
		panelY = int(math.Round(float64(work.Bottom))) - height
	}
	if panelX < int(math.Round(float64(work.Left))) {
		panelX = int(math.Round(float64(work.Left)))
	}
	if panelY < int(math.Round(float64(work.Top))) {
		panelY = int(math.Round(float64(work.Top)))
	}
	return contextMenuPlacement{
		panelX:       panelX,
		panelY:       panelY,
		windowX:      panelX,
		windowY:      panelY,
		windowWidth:  width,
		windowHeight: height,
	}
}

func contextMenuPanelSize(items []view.ContextMenuItem, width int) (int, int) {
	rows := 0
	for _, item := range items {
		if !item.Separator {
			rows++
		}
	}
	separators := len(items) - rows
	return max(width, 1), max(rows*38+separators*11+18, 32)
}

func (p *textContextMenuPopup) OnCreate(ctx *Context, _ *Bundle) {
	p.ctx = ctx
	root := view.NewFrameLayout(ctx)
	content := view.BuildContextMenuViewWithSelection(
		ctx,
		p.items,
		func(index int) {
			p.hasSelection = true
			p.selectedIndex = index
		},
		p.close,
	)
	root.AddView(content, view.LayoutParams{
		Width:  view.MatchParent,
		Height: view.MatchParent,
	})
	ctx.SetContentView(root)
	ctx.GetWindow().SetPosition(p.screenX, p.screenY)
	ctx.GetWindow().SetAlwaysOnTop(true)
	ctx.GetWindow().SetBorderVisible(false)
	ctx.GetWindow().SetCornerRadius(8)
}

func (p *textContextMenuPopup) OnActivate() {
	if p != nil && p.ctx != nil {
		p.ctx.GetWindow().SetPosition(p.screenX, p.screenY)
	}
}

func (p *textContextMenuPopup) OnDeactivate() {
	p.close()
}

func (p *textContextMenuPopup) OnBackPressed() bool {
	p.close()
	return true
}

func (p *textContextMenuPopup) OnDestroy() {
	if p == nil || p.owner == nil {
		return
	}
	if p.owner.popup == p {
		p.owner.popup = nil
	}
	if p.hasSelection {
		p.owner.selected(p.generation, p.selectedIndex)
		return
	}
	p.owner.dismissed(p.generation)
}

func (p *textContextMenuPopup) close() {
	if p == nil || p.closing {
		return
	}
	p.closing = true
	if p.ctx != nil {
		p.ctx.Finish()
	}
}

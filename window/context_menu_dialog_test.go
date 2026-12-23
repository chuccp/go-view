package window

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestContextMenuUsesPointerPosition(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	actionRan := false
	menu := ContextMenu(root.ctx, []view.ContextMenuItem{
		{Label: "复制", Shortcut: "Ctrl+C", Action: func() { actionRan = true }},
		{Label: "全选", Shortcut: "Ctrl+A"},
	})
	var result *ContextMenuResult
	if !menu.Show(20, 30, func(value *ContextMenuResult) { result = value }) {
		t.Fatal("ContextMenu.Show returned false")
	}
	if len(backend.windows) != 2 {
		t.Fatalf("native window count = %d, want owner and popup", len(backend.windows))
	}
	popup := menu.popup
	if popup == nil || popup.ctx == nil {
		t.Fatal("context menu popup was not created")
	}
	if popup.screenX != 20 || popup.screenY != 30 {
		t.Fatalf("popup position = %d,%d", popup.screenX, popup.screenY)
	}
	if backend.windows[1].borderVisible {
		t.Fatal("popup retained its native border")
	}
	if !backend.opts.Shadow {
		t.Fatal("popup did not request a native shadow")
	}
	if !backend.opts.ImmediatePaint {
		t.Fatal("popup did not request immediate paint")
	}
	rows := popup.ctx.BaseView().FindViewsByTag[view.View]("TextContextMenuItem")
	if len(rows) != 2 || !rows[0].PerformClick() {
		t.Fatal("context menu row did not dispatch")
	}
	if !actionRan {
		t.Fatal("context menu action did not run")
	}
	if result == nil || result.Index != 0 || result.Item.Label != "复制" || result.Dismissed {
		t.Fatalf("context menu result = %+v", result)
	}
	if menu.IsOpen() {
		t.Fatal("selected context menu remained open")
	}
}

func TestContextMenuOverflowsOwnerAndAvoidsScreenEdges(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("main", nil))
	menu := ContextMenu(root.ctx, []view.ContextMenuItem{{Label: "复制"}})
	if !menu.Show(1900, 1070, nil) {
		t.Fatal("ContextMenu.Show returned false")
	}
	popup := menu.popup
	if popup == nil {
		t.Fatal("context menu popup was not created")
	}
	width, height := contextMenuPanelSize(menu.items, int(menu.menuWidth))
	if popup.screenX+width > 1920 {
		t.Fatalf("popup right edge exceeds display: %d", popup.screenX+width)
	}
	if popup.screenY+height > 1080 {
		t.Fatalf("popup bottom edge exceeds display: %d", popup.screenY+height)
	}
	if popup.screenX <= int(root.width) {
		t.Fatal("popup was clamped to the owner Window instead of the display")
	}
}

func TestContextMenuDialogCloseReportsDismissal(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("main", nil))
	menu := ContextMenu(root.ctx, []view.ContextMenuItem{{Label: "复制"}})
	var result *ContextMenuResult
	if !menu.Show(20, 30, func(value *ContextMenuResult) { result = value }) {
		t.Fatal("ContextMenu.Show returned false")
	}
	if !menu.Close() {
		t.Fatal("ContextMenu.Close returned false")
	}
	if result == nil || !result.Dismissed || result.Index != -1 {
		t.Fatalf("dismiss result = %+v", result)
	}
}

func TestContextMenuOverlayModeUsesInWindowPopover(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	menu := ContextMenu(root.ctx,
		[]view.ContextMenuItem{{Label: "复制"}},
		WithOverlay(true),
	)
	if !menu.Show(20, 30, nil) {
		t.Fatal("overlay ContextMenu.Show returned false")
	}
	if len(backend.windows) != 1 {
		t.Fatalf("native window count = %d, want only the owner", len(backend.windows))
	}
	if !menu.IsOpen() || !view.HasOverlay(root.ctx) {
		t.Fatal("overlay context menu is not showing")
	}
	if !menu.Close() || menu.IsOpen() || view.HasOverlay(root.ctx) {
		t.Fatal("overlay context menu did not close")
	}
}

func TestContextMenuReplacesPreviousActiveMenu(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("main", nil))
	first := ContextMenu(root.ctx, []view.ContextMenuItem{{Label: "复制"}})
	if !first.Show(20, 30, nil) {
		t.Fatal("first ContextMenu.Show returned false")
	}
	second := ContextMenu(root.ctx, []view.ContextMenuItem{{Label: "删除"}})
	if !second.Show(40, 50, nil) {
		t.Fatal("second ContextMenu.Show returned false")
	}
	if first.IsOpen() {
		t.Fatal("previous context menu remained active")
	}
	if !second.IsOpen() || root.ctx.menu != second {
		t.Fatal("new context menu is not the single active menu")
	}
}

func TestContextMenuUsesOpaqueImmediateSurface(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	menu := ContextMenu(root.ctx, []view.ContextMenuItem{{Label: "复制"}})
	if !menu.Show(20, 30, nil) {
		t.Fatal("ContextMenu.Show returned false")
	}
	if backend.opts.Transparent {
		t.Fatalf("popup unexpectedly used transparency: %+v", backend.opts)
	}
	if !backend.opts.ImmediatePaint || menu.popup == nil {
		t.Fatal("context menu did not use the immediate popup surface")
	}
}

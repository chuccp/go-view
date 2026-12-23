package window

import "testing"

func TestPopupMenuConvertsStateAndDispatchesToContext(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	clicked := ""
	menu := NewMenu(
		MenuItem{Label: "Visible", Type: MenuItemCheckbox, Checked: true},
		MenuItem{Label: "Hidden", Hidden: true},
		MenuItem{Label: "Choice", Type: MenuItemRadio, Checked: true, Action: func(ctx *Context) {
			if ctx == root.ctx {
				clicked = "choice"
			}
		}},
	)
	if !NewPopupMenu(root.ctx).Show(menu, 20, 30) {
		t.Fatal("PopupMenu returned false")
	}
	native := backend.windows[0]
	if len(native.contextMenuItems) != 3 {
		t.Fatalf("context menu items = %+v", native.contextMenuItems)
	}
	if native.contextMenuItems[0].Type != MenuItemCheckbox ||
		!native.contextMenuItems[0].Checked {
		t.Fatalf("checkbox item = %+v", native.contextMenuItems[0])
	}
	if !native.contextMenuItems[1].Hidden {
		t.Fatalf("hidden item = %+v", native.contextMenuItems[1])
	}
	choice := native.contextMenuItems[2]
	if choice.Type != MenuItemRadio || !choice.Checked || choice.ID == 0 {
		t.Fatalf("radio item = %+v", choice)
	}
	native.contextMenuFn(choice.ID)
	if clicked != "choice" {
		t.Fatalf("clicked = %q", clicked)
	}
}

func TestMenuRefreshReinstallsNativeMenu(t *testing.T) {
	root, host, backend := newRootCore(t, newTestWindow("main", nil))
	menu := NewMenu(
		MenuItem{Label: "View", Children: []MenuItem{
			{Label: "Sidebar", Type: MenuItemCheckbox, Checked: false},
		}},
	)
	if err := host.configureMenu(menu); err != nil {
		t.Fatal(err)
	}
	if got := backend.menu[0].Children[0].Checked; got {
		t.Fatal("initial menu item is checked")
	}
	menu.Items[0].Children[0].Checked = true
	menu.Refresh()
	if !backend.menu[0].Children[0].Checked {
		t.Fatal("Menu.Refresh did not reinstall dynamic state")
	}
	if host.menu != menu || backend.menuFn == nil {
		t.Fatal("menu installation metadata was lost")
	}
	_ = root
}

package system

// Shortcut describes a menu keyboard accelerator. Ctrl maps to Command on
// macOS.
type Shortcut struct {
	Key     string
	Ctrl    bool
	Shift   bool
	Alt     bool
	Command bool
}

// MenuItem is a native menu node. Menu entries branch when Children is not
// empty and invoke ID through the MenuBackend handler otherwise.
type MenuItemType uint8

const (
	MenuItemNormal MenuItemType = iota
	MenuItemCheckbox
	MenuItemRadio
)

type MenuItem struct {
	ID        int
	Label     string
	Shortcut  Shortcut
	Disabled  bool
	Hidden    bool
	Type      MenuItemType
	Checked   bool
	Separator bool
	Children  []MenuItem
}

// MenuBackend installs an application menu bar. The handler receives the ID of
// the selected actionable item.
type MenuBackend interface {
	SetMenu(items []MenuItem, handler func(id int))
}

// ContextMenuBackend presents a native popup menu at a window-local DIP
// position and blocks until the menu closes.
type ContextMenuBackend interface {
	PopupContextMenu(items []MenuItem, handler func(id int), x, y float32) bool
}

// Tray describes a system tray/status item and its context menu.
type Tray struct {
	Title   string
	Tooltip string
	Items   []MenuItem
}

// TrayBackend installs or removes (nil) a system tray item.
type TrayBackend interface {
	SetTray(tray *Tray, handler func(id int))
}

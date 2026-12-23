package window

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/chuccp/go-view/i18n"
	"github.com/chuccp/go-view/internal/locale"
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

// canonicalMenuKey normalizes a shortcut key name. Named keys are lower case;
// single printable characters keep their lower-case form.
func canonicalMenuKey(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", false
	}
	lower := strings.ToLower(key)
	switch lower {
	case "return":
		lower = "enter"
	}
	switch lower {
	case "enter", "tab", "escape", "space", "backspace", "delete", "insert",
		"home", "end", "pageup", "pagedown", "up", "down", "left", "right",
		"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10",
		"f11", "f12", "f13", "f14", "f15", "f16", "f17", "f18", "f19",
		"f20", "f21", "f22", "f23", "f24":
		return lower, true
	}
	if utf8.RuneCountInString(key) == 1 {
		return strings.ToLower(key), true
	}
	return "", false
}

// MenuAction receives the active Window Context when a menu item is selected.
type MenuAction func(*Context)

// MenuItemType controls native menu item behavior.
type MenuItemType = system.MenuItemType

const (
	MenuItemNormal   = system.MenuItemNormal
	MenuItemCheckbox = system.MenuItemCheckbox
	MenuItemRadio    = system.MenuItemRadio
)

// MenuRole expands an item into a standard native menu. A role supplies a
// localized label when Label is empty and an action when Action is nil.
type MenuRole uint8

const (
	MenuRoleNone MenuRole = iota
	// MenuRoleFile is the File menu; an empty one gets Quit.
	MenuRoleFile
	// MenuRoleEdit is the standard Undo/Redo/Cut/Copy/Paste/Select All menu.
	MenuRoleEdit
	// MenuRoleView is the View menu; an empty one gets Toggle Full Screen.
	MenuRoleView
	// MenuRoleWindow is the Window menu. macOS already installs one.
	MenuRoleWindow
	// MenuRoleQuit quits the application.
	MenuRoleQuit
	// Standard edit and window commands.
	MenuRoleUndo
	MenuRoleRedo
	MenuRoleCut
	MenuRoleCopy
	MenuRolePaste
	MenuRoleSelectAll
	MenuRoleMinimize
	MenuRoleMaximize
	MenuRoleClose
	MenuRoleFullscreen
)

// MenuItem describes one native menu entry.
type MenuItem struct {
	Label     string
	Shortcut  string
	Action    MenuAction
	Role      MenuRole
	Disabled  bool
	Hidden    bool
	Type      MenuItemType
	Checked   bool
	Separator bool
	Children  []MenuItem
}

// Menu is the application menu bar.
type Menu struct {
	Items   []MenuItem
	refresh func()
}

// PopupMenu displays native context menus for one Window context.
type PopupMenu struct {
	ctx *Context
}

// NewPopupMenu creates a native popup-menu component for ctx.
func NewPopupMenu(ctx *Context) *PopupMenu {
	return &PopupMenu{ctx: ctx}
}

// Tray describes a system tray/status item and its context menu.
type Tray struct {
	Title   string
	Tooltip string
	Items   []MenuItem
}

// NewMenu creates a menu bar.
func NewMenu(items ...MenuItem) *Menu {
	return &Menu{Items: append([]MenuItem(nil), items...)}
}

// Refresh rebuilds the installed native menu after Items or item state changes.
func (m *Menu) Refresh() {
	if m != nil && m.refresh != nil {
		m.refresh()
	}
}

// MenuSeparator creates a native separator item.
func MenuSeparator() MenuItem {
	return MenuItem{Separator: true}
}

// roleTranslations are built-in labels used when the application has not
// registered a catalog containing the corresponding menu.* key.
var roleTranslations = map[string]map[string]string{
	"en": {
		"menu.file": "File", "menu.edit": "Edit", "menu.view": "View",
		"menu.window": "Window", "menu.quit": "Quit",
		"menu.undo": "Undo", "menu.redo": "Redo", "menu.cut": "Cut",
		"menu.copy": "Copy", "menu.paste": "Paste", "menu.selectAll": "Select All",
		"menu.minimize": "Minimize", "menu.maximize": "Maximize",
		"menu.close": "Close", "menu.fullscreen": "Toggle Full Screen",
	},
	"zh-hans": {
		"menu.file": "文件", "menu.edit": "编辑", "menu.view": "视图",
		"menu.window": "窗口", "menu.quit": "退出",
		"menu.undo": "撤销", "menu.redo": "重做", "menu.cut": "剪切",
		"menu.copy": "复制", "menu.paste": "粘贴", "menu.selectAll": "全选",
		"menu.minimize": "最小化", "menu.maximize": "最大化",
		"menu.close": "关闭", "menu.fullscreen": "切换全屏",
	},
	"zh-hant": {
		"menu.file": "檔案", "menu.edit": "編輯", "menu.view": "檢視",
		"menu.window": "視窗", "menu.quit": "結束",
		"menu.undo": "復原", "menu.redo": "重做", "menu.cut": "剪下",
		"menu.copy": "拷貝", "menu.paste": "貼上", "menu.selectAll": "全選",
		"menu.minimize": "縮到最小", "menu.maximize": "縮放",
		"menu.close": "關閉", "menu.fullscreen": "切換全螢幕",
	},
}

func roleText(key, fallback string) string {
	if catalog := i18n.DefaultCatalog(); catalog != nil {
		if text := catalog.Format(i18n.Locale(), key, nil); text != key {
			return text
		}
	}
	tag := roleTranslationTag(i18n.Locale())
	if text := roleTranslations[tag][key]; text != "" {
		return text
	}
	if text := roleTranslations["en"][key]; text != "" {
		return text
	}
	return fallback
}

func roleTranslationTag(tag string) string {
	base, ok := locale.Base(tag)
	if !ok {
		return "en"
	}
	if base == "zh" || base == "yue" {
		if script, ok := locale.Script(tag); ok && script == "Hant" {
			return "zh-hant"
		}
		return "zh-hans"
	}
	return base
}

func expandMenuItems(items []MenuItem, nativeWindowMenu bool) []MenuItem {
	result := make([]MenuItem, 0, len(items))
	for _, item := range items {
		resolved, keep := applyMenuRole(item, nativeWindowMenu)
		if !keep {
			continue
		}
		resolved.Children = expandMenuItems(resolved.Children, nativeWindowMenu)
		result = append(result, resolved)
	}
	return result
}

func applyMenuRole(item MenuItem, nativeWindowMenu bool) (MenuItem, bool) {
	switch item.Role {
	case MenuRoleFile:
		return applyFileRole(item), true
	case MenuRoleEdit:
		return applyEditMenuRole(item), true
	case MenuRoleView:
		return applyViewRole(item), true
	case MenuRoleWindow:
		return applyWindowMenuRole(item, nativeWindowMenu)
	case MenuRoleQuit:
		return applyQuitRole(item), true
	case MenuRoleUndo:
		applyEditRole(&item, "menu.undo", "Undo", "CmdOrCtrl+Z", view.KeyZ, false)
	case MenuRoleRedo:
		applyEditRole(&item, "menu.redo", "Redo", "CmdOrCtrl+Shift+Z", view.KeyZ, true)
	case MenuRoleCut:
		applyEditRole(&item, "menu.cut", "Cut", "CmdOrCtrl+X", view.KeyX, false)
	case MenuRoleCopy:
		applyEditRole(&item, "menu.copy", "Copy", "CmdOrCtrl+C", view.KeyC, false)
	case MenuRolePaste:
		applyEditRole(&item, "menu.paste", "Paste", "CmdOrCtrl+V", view.KeyV, false)
	case MenuRoleSelectAll:
		applyEditRole(&item, "menu.selectAll", "Select All", "CmdOrCtrl+A", view.KeyA, false)
	case MenuRoleMinimize:
		if item.Label == "" {
			item.Label = roleText("menu.minimize", "Minimize")
		}
		if item.Action == nil {
			item.Action = func(c *Context) {
				if c != nil {
					c.GetWindow().Minimize()
				}
			}
		}
	case MenuRoleMaximize:
		if item.Label == "" {
			item.Label = roleText("menu.maximize", "Maximize")
		}
		if item.Action == nil {
			item.Action = func(c *Context) {
				if c != nil {
					c.GetWindow().ToggleMaximize()
				}
			}
		}
	case MenuRoleClose:
		if item.Label == "" {
			item.Label = roleText("menu.close", "Close")
		}
		if item.Action == nil {
			item.Action = func(c *Context) {
				if c != nil {
					c.GetWindow().Close()
				}
			}
		}
	case MenuRoleFullscreen:
		if item.Label == "" {
			item.Label = roleText("menu.fullscreen", "Toggle Full Screen")
		}
		if item.Action == nil {
			item.Action = func(c *Context) {
				if c == nil {
					return
				}
				controller := c.GetWindow()
				controller.SetFullscreen(controller.State() != WindowFullscreen)
			}
		}
	}
	return item, true
}

func applyFileRole(item MenuItem) MenuItem {
	if item.Label == "" {
		item.Label = roleText("menu.file", "File")
	}
	if len(item.Children) == 0 {
		item.Children = []MenuItem{{Role: MenuRoleQuit}}
	}
	return item
}

func applyEditMenuRole(item MenuItem) MenuItem {
	if item.Label == "" {
		item.Label = roleText("menu.edit", "Edit")
	}
	if len(item.Children) == 0 {
		item.Children = []MenuItem{
			{Role: MenuRoleUndo},
			{Role: MenuRoleRedo},
			MenuSeparator(),
			{Role: MenuRoleCut},
			{Role: MenuRoleCopy},
			{Role: MenuRolePaste},
			MenuSeparator(),
			{Role: MenuRoleSelectAll},
		}
	}
	return item
}

func applyViewRole(item MenuItem) MenuItem {
	if item.Label == "" {
		item.Label = roleText("menu.view", "View")
	}
	if len(item.Children) == 0 {
		item.Children = []MenuItem{{Role: MenuRoleFullscreen}}
	}
	return item
}

func applyWindowMenuRole(item MenuItem, nativeWindowMenu bool) (MenuItem, bool) {
	if item.Label == "" {
		item.Label = roleText("menu.window", "Window")
	}
	if len(item.Children) == 0 {
		if nativeWindowMenu {
			return item, false // The backend already installs the Window menu.
		}
		item.Children = []MenuItem{
			{Role: MenuRoleMinimize},
			{Role: MenuRoleMaximize},
			MenuSeparator(),
			{Role: MenuRoleClose},
		}
	}
	return item, true
}

func applyQuitRole(item MenuItem) MenuItem {
	if item.Label == "" {
		item.Label = roleText("menu.quit", "Quit")
	}
	if item.Shortcut == "" {
		item.Shortcut = "CmdOrCtrl+Q"
	}
	if item.Action == nil {
		item.Action = func(c *Context) { Quit(c) }
	}
	return item
}

func applyEditRole(item *MenuItem, key, fallback, shortcut string, code view.KeyCode, shift bool) {
	if item.Label == "" {
		item.Label = roleText(key, fallback)
	}
	if item.Shortcut == "" {
		item.Shortcut = shortcut
	}
	if item.Action == nil {
		item.Action = func(c *Context) {
			if c == nil || c.core == nil || c.core.host == nil {
				return
			}
			c.core.host.KeyDown(code, 0, shift, true, false)
		}
	}
}

func (h *windowHost) configureMenu(menu *Menu) error {
	if h == nil || h.platform == nil {
		return nil
	}
	backend, ok := h.platform.(system.MenuBackend)
	if !ok {
		if menu != nil && len(menu.Items) > 0 {
			return errors.New("goview: current backend does not support native menus")
		}
		return nil
	}
	h.menuCommands = make(map[int]MenuAction)
	nextID := 1
	items, err := convertMenuItems(expandMenuItems(menuItems(menu), h.hasNativeWindowMenu()), h.menuCommands, &nextID, true)
	if err != nil {
		return err
	}
	h.menu = menu
	if menu != nil {
		menu.refresh = func() {
			_ = h.configureMenu(menu)
		}
	}
	backend.SetMenu(items, h.dispatchMenu)
	return nil
}

func (h *windowHost) configureTray(tray *Tray) error {
	if h == nil || h.platform == nil {
		return nil
	}
	backend, ok := h.platform.(system.TrayBackend)
	if !ok {
		if tray != nil {
			return errors.New("goview: current backend does not support system tray")
		}
		return nil
	}
	if tray == nil {
		h.trayCommands = nil
		backend.SetTray(nil, nil)
		return nil
	}
	h.trayCommands = make(map[int]MenuAction)
	nextID := 1
	items, err := convertMenuItems(expandMenuItems(tray.Items, h.hasNativeWindowMenu()), h.trayCommands, &nextID, false)
	if err != nil {
		return err
	}
	backend.SetTray(&system.Tray{
		Title:   tray.Title,
		Tooltip: tray.Tooltip,
		Items:   items,
	}, h.dispatchTray)
	return nil
}

func menuItems(menu *Menu) []MenuItem {
	if menu == nil {
		return nil
	}
	return menu.Items
}

func convertMenuItems(items []MenuItem, commands map[int]MenuAction, nextID *int, topLevel bool) ([]system.MenuItem, error) {
	result := make([]system.MenuItem, 0, len(items))
	for _, item := range items {
		if item.Separator {
			result = append(result, system.MenuItem{Separator: true})
			continue
		}
		if strings.TrimSpace(item.Label) == "" {
			return nil, errors.New("goview: menu item label is required")
		}
		shortcut, err := parseMenuShortcut(item.Shortcut)
		if err != nil {
			return nil, fmt.Errorf("goview: menu %q shortcut: %w", item.Label, err)
		}
		converted := system.MenuItem{
			Label:    item.Label,
			Shortcut: shortcut,
			Disabled: item.Disabled,
			Hidden:   item.Hidden,
			Type:     item.Type,
			Checked:  item.Checked,
		}
		switch item.Type {
		case system.MenuItemNormal, system.MenuItemCheckbox, system.MenuItemRadio:
		default:
			return nil, fmt.Errorf("goview: menu %q has invalid type", item.Label)
		}
		if len(item.Children) > 0 {
			children, childErr := convertMenuItems(item.Children, commands, nextID, false)
			if childErr != nil {
				return nil, childErr
			}
			converted.Children = children
		} else if item.Action != nil {
			converted.ID = *nextID
			*nextID++
			commands[converted.ID] = item.Action
		} else if topLevel {
			return nil, fmt.Errorf("goview: top-level menu %q has no children", item.Label)
		}
		result = append(result, converted)
	}
	return result, nil
}

// Show displays a native context menu at window-local DIP coordinates. The
// menu actions receive this Window's Context.
func (p *PopupMenu) Show(menu *Menu, x, y float32) bool {
	if p == nil || p.ctx == nil || p.ctx.core == nil || p.ctx.core.native == nil || menu == nil {
		return false
	}
	c := p.ctx
	backend, ok := c.core.native.(system.ContextMenuBackend)
	if !ok {
		return false
	}
	commands := make(map[int]MenuAction)
	nextID := 1
	items, err := convertMenuItems(expandMenuItems(menu.Items, c.core.appHost.hasNativeWindowMenu()), commands, &nextID, false)
	if err != nil {
		return false
	}
	return backend.PopupContextMenu(items, func(id int) {
		if action := commands[id]; action != nil {
			action(c)
		}
	}, x, y)
}

func parseMenuShortcut(value string) (system.Shortcut, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return system.Shortcut{}, nil
	}
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == '+' })
	if len(parts) == 0 {
		return system.Shortcut{}, errors.New("empty shortcut")
	}
	key, ok := canonicalMenuKey(parts[len(parts)-1])
	if !ok {
		return system.Shortcut{}, fmt.Errorf("unsupported shortcut key %q", strings.TrimSpace(parts[len(parts)-1]))
	}
	shortcut := system.Shortcut{Key: key}
	for _, modifier := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(modifier)) {
		case "ctrl", "control", "cmdorctrl", "commandorcontrol":
			shortcut.Ctrl = true
		case "shift":
			shortcut.Shift = true
		case "alt", "option":
			shortcut.Alt = true
		case "cmd", "command", "meta":
			shortcut.Command = true
		default:
			return system.Shortcut{}, fmt.Errorf("unknown modifier %q", modifier)
		}
	}
	return shortcut, nil
}

func (h *windowHost) hasNativeWindowMenu() bool {
	if h == nil || h.platform == nil {
		return false
	}
	provider, ok := h.platform.(system.NativeWindowMenuProvider)
	return ok && provider.HasNativeWindowMenu()
}

func (h *windowHost) dispatchMenu(id int) {
	if h == nil || h.closing {
		return
	}
	action := h.menuCommands[id]
	if action == nil {
		return
	}
	action(h.menuContext())
}

func (h *windowHost) dispatchTray(id int) {
	if h == nil || h.closing {
		return
	}
	action := h.trayCommands[id]
	if action != nil {
		action(h.menuContext())
	}
}

func (h *windowHost) menuContext() *Context {
	if h == nil {
		return nil
	}
	if h.active != nil && !h.active.destroyed && !h.active.finishing {
		return h.active.ctx
	}
	for _, root := range h.roots {
		if root != nil && !root.destroyed && !root.finishing {
			return root.ctx
		}
	}
	return nil
}

package view

import (
	"strings"

	"github.com/chuccp/go-view/i18n"
)

// ContextMenuItem is one entry in a reusable context menu.
type ContextMenuItem struct {
	Label     string
	Shortcut  string
	Disabled  bool
	Separator bool
	Action    func()
}

// ContextMenuResult reports one context-menu selection or dismissal.
type ContextMenuResult struct {
	Index     int
	Item      ContextMenuItem
	Dismissed bool
}

// ContextMenuSession is one modal in-Window context-menu surface.
type ContextMenuSession interface {
	Show(x, y float32, onResult func(*ContextMenuResult)) bool
	Close() bool
}

// ContextMenuPresenter creates context menus owned by a Window context.
type ContextMenuPresenter interface {
	NewContextMenu(items []ContextMenuItem) ContextMenuSession
}

func showTextContextMenu(
	ctx Context,
	ev *Event,
	selected bool,
	copySelection func() bool,
	copyAll func() bool,
	selectAll func(),
) bool {
	if ctx == nil || ev == nil {
		return false
	}
	presenter, ok := ctx.(ContextMenuPresenter)
	if !ok || presenter == nil {
		return false
	}
	items := []ContextMenuItem{
		{
			Label:    textMenuText("menu.copy", "Copy", "复制"),
			Shortcut: "Ctrl+C",
			Disabled: !selected,
			Action:   func() { copySelection() },
		},
		{
			Label:  textMenuText("menu.copyAll", "Copy All", "复制全部"),
			Action: func() { copyAll() },
		},
		{Separator: true},
		{
			Label:    textMenuText("menu.selectAll", "Select All", "全选"),
			Shortcut: "Ctrl+A",
			Action:   selectAll,
		},
	}
	menu := presenter.NewContextMenu(items)
	return menu != nil && menu.Show(ev.ClientX, ev.ClientY, nil)
}

// BuildContextMenuView builds the visual content used by a context-menu host.
func BuildContextMenuView(ctx Context, items []ContextMenuItem, onAction func()) ViewRef {
	return BuildContextMenuViewWithSelection(ctx, items, func(int) {
		if onAction != nil {
			onAction()
		}
	}, nil)
}

// BuildContextMenuViewWithSelection also reports the selected item index.
func BuildContextMenuViewWithSelection(
	ctx Context,
	items []ContextMenuItem,
	onItem func(int),
	onAction func(),
) ViewRef {
	theme := themeOf(ctx)
	panel := NewLinearLayout(ctx, Vertical)
	panel.SetTag("TextContextMenu")
	panel.SetPadding(6, 8, 6, 8)
	panel.SetGap(0)
	panel.SetBackgroundColor(theme.Surface)
	panel.SetRadius(8)
	for index, item := range items {
		if item.Separator {
			separator := NewView(ctx)
			separator.SetHeight(1)
			separator.SetBackgroundColor(theme.Border)
			panel.AddView(separator, LayoutParams{
				Width:  MatchParent,
				Height: 1,
				Margins: Insets{
					Top: 5, Bottom: 5,
				},
			})
			continue
		}
		row := NewLinearLayout(ctx, Horizontal)
		row.SetTag("TextContextMenuItem")
		row.SetPadding(12, 0, 12, 0)
		row.SetGap(12)
		row.SetMinimumHeight(38)
		row.SetGravity(GravityCenterVertical)
		row.SetClickable(!item.Disabled)
		row.SetEnabled(!item.Disabled)
		row.SetCursor(CursorPointer)
		row.SetBackgroundColor(Transparent)
		labelColor := theme.Text
		if item.Disabled {
			labelColor = theme.TextMuted.Alpha(0.55)
		}
		label := NewTextView(ctx, item.Label)
		label.SetTextSize(13)
		label.SetTextColor(labelColor)
		label.SetSelectable(false)
		label.SetPointerTransparent(true)
		row.AddView(label, LayoutParams{
			Width: 0, Height: WrapContent, Weight: 1,
		})
		if item.Shortcut != "" {
			shortcut := NewTextView(ctx, item.Shortcut)
			shortcut.SetTextSize(11)
			shortcut.SetTextColor(theme.TextMuted)
			shortcut.SetSelectable(false)
			shortcut.SetPointerTransparent(true)
			row.AddView(shortcut, LayoutParams{
				Width: WrapContent, Height: WrapContent,
			})
		}
		if !item.Disabled {
			row.OnMouseEnter(func(*Event) {
				row.SetBackgroundColor(theme.SurfaceHover)
			})
			row.OnMouseLeave(func(*Event) {
				row.SetBackgroundColor(Transparent)
			})
		}
		action := item.Action
		row.OnClick(func(*Event) {
			if onItem != nil {
				onItem(index)
			}
			if onAction != nil {
				onAction()
			}
			if action != nil {
				action()
			}
		})
		panel.AddView(row, LayoutParams{Width: MatchParent})
	}
	return panel
}

func textMenuText(key, english, chinese string) string {
	if catalog := i18n.DefaultCatalog(); catalog != nil {
		locale := i18n.Locale()
		if text := catalog.Format(locale, key, nil); text != key {
			return text
		}
		if strings.HasPrefix(strings.ToLower(locale), "zh") {
			return chinese
		}
	}
	if strings.HasPrefix(strings.ToLower(i18n.Locale()), "zh") {
		return chinese
	}
	return english
}

//go:build darwin

package cocoa

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/ebitengine/purego/objc"
)

var _ system.ContextMenuBackend = (*cocoaWindow)(nil)

// PopupContextMenu presents an NSMenu in the window view.
func (w *cocoaWindow) PopupContextMenu(
	items []system.MenuItem,
	handler func(id int),
	x, y float32,
) bool {
	if w == nil || w.view == 0 {
		return false
	}
	menu := objc.ID(objc.GetClass("NSMenu")).
		Send(selector("alloc")).
		Send(selector("initWithTitle:"), nsString(""))
	defer autorelease(menu)
	for _, item := range items {
		addPlatformMenuItem(menu, item, "contextMenuAction:")
	}
	contextMenuHandler = handler
	defer func() { contextMenuHandler = nil }()
	return objc.Send[bool](
		menu,
		selector("popUpMenuPositioningItem:atLocation:inView:"),
		objc.ID(0),
		nsPoint{X: float64(x), Y: float64(y)},
		w.view,
	)
}

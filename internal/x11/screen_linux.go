//go:build linux

package x11

import (
	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

var _ system.DisplayProvider = (*Platform)(nil)

// Displays reports the single X11 screen exposed by the current display.
func (p *Platform) Displays() []system.Display {
	if p == nil || p.display == 0 {
		return nil
	}
	width := float32(xDisplayWidth(p.display, p.screen))
	height := float32(xDisplayHeight(p.display, p.screen))
	bounds := view.Rect{Right: width, Bottom: height}
	return []system.Display{{
		ID:          "x11-0",
		Bounds:      bounds,
		WorkArea:    bounds,
		ScaleFactor: 1,
		Primary:     true,
	}}
}

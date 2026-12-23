package system

import (
	"github.com/chuccp/go-view/view"
)

// Display describes one connected display in DIPs. Coordinates use the
// primary display's top-left corner as origin.
type Display struct {
	ID          string
	Bounds      view.Rect
	WorkArea    view.Rect
	ScaleFactor float32
	Primary     bool
}

// DisplayProvider enumerates connected displays.
type DisplayProvider interface {
	Displays() []Display
}

package material

import (
	"time"

	"github.com/chuccp/go-view/view"
)

// Component recipes resolve theme tokens into shared view state styles. They
// are deliberately centralized so Go constructors, style helpers and XML
// attributes converge on the same visual behavior.
func motionDuration(theme *view.Theme) time.Duration {
	motion := motionOf(theme)
	if motion.Reduced {
		return 0
	}
	return motion.Short
}

func stateLayer(
	theme *view.Theme,
	normal view.SurfaceStyle,
	layer view.Color,
) *view.StateStyleSet {
	return &view.StateStyleSet{
		Normal:     normal,
		Hover:      normal,
		Focused:    normal,
		Pressed:    normal,
		Disabled:   normal,
		Layer:      layer,
		Opacity:    opacitiesOf(theme),
		Transition: motionDuration(theme),
	}
}

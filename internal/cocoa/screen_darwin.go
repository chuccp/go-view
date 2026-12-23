//go:build darwin

package cocoa

import (
	"fmt"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
	"github.com/ebitengine/purego/objc"
)

var _ system.DisplayProvider = (*Platform)(nil)

// Displays enumerates NSScreen displays in top-left, primary-relative DIPs.
func (p *Platform) Displays() []system.Display {
	if err := ensureAppKitRuntime(); err != nil {
		return nil
	}
	screens := objc.ID(objc.GetClass("NSScreen")).Send(selector("screens"))
	count := objc.Send[uint64](screens, selector("count"))
	if count == 0 {
		return nil
	}
	primaryFrame := objc.Send[nsRect](screens.Send(selector("firstObject")), selector("frame"))
	displays := make([]system.Display, 0, count)
	for index := uint64(0); index < count; index++ {
		screen := screens.Send(selector("objectAtIndex:"), index)
		frame := objc.Send[nsRect](screen, selector("frame"))
		work := objc.Send[nsRect](screen, selector("visibleFrame"))
		scale := float32(objc.Send[float64](screen, selector("backingScaleFactor")))
		if scale <= 0 {
			scale = 1
		}
		id := fmt.Sprintf("display-%d", index)
		description := screen.Send(selector("deviceDescription"))
		if description != 0 {
			number := description.Send(selector("objectForKey:"), nsString("NSScreenNumber"))
			if number != 0 {
				id = fmt.Sprintf("display-%d", objc.Send[uint64](number, selector("unsignedLongLongValue")))
			}
		}
		displays = append(displays, system.Display{
			ID: id,
			Bounds: topLeftRect(
				frame,
				primaryFrame,
			),
			WorkArea: topLeftRect(
				work,
				primaryFrame,
			),
			ScaleFactor: scale,
			Primary:     index == 0,
		})
	}
	return displays
}

func topLeftRect(value, primary nsRect) view.Rect {
	return view.Rect{
		Left:   float32(value.Origin.X),
		Top:    float32(primary.Size.Height - value.Origin.Y - value.Size.Height),
		Right:  float32(value.Origin.X + value.Size.Width),
		Bottom: float32(primary.Size.Height - value.Origin.Y),
	}
}

package system

import (
	"math"

	internalsystem "github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

// Display describes one connected display in DIPs.
type Display = internalsystem.Display

// ScreenAdapter is the display enumeration adapter.
type ScreenAdapter interface {
	Supported() bool
	Displays() []Display
	Primary() (Display, bool)
	Nearest(rect view.Rect) (Display, bool)
}

// DisplayProvider is the platform contract consumed by ScreenManager.
type DisplayProvider interface {
	Displays() []Display
}

var _ ScreenAdapter = (*ScreenManager)(nil)

// ScreenManager exposes display enumeration for one application.
type ScreenManager struct {
	provider DisplayProvider
}

// NewScreenManager creates a screen manager backed by provider. A nil provider
// yields an unsupported manager.
func NewScreenManager(provider DisplayProvider) *ScreenManager {
	return &ScreenManager{provider: provider}
}

// Supported reports whether the backend can enumerate displays.
func (s *ScreenManager) Supported() bool {
	return s != nil && s.provider != nil
}

// Displays returns a copy of the current display list.
func (s *ScreenManager) Displays() []Display {
	if s == nil || s.provider == nil {
		return nil
	}
	displays := s.provider.Displays()
	return append([]Display(nil), displays...)
}

// Primary returns the primary display, or the first available display.
func (s *ScreenManager) Primary() (Display, bool) {
	displays := s.Displays()
	if len(displays) == 0 {
		return Display{}, false
	}
	for _, display := range displays {
		if display.Primary {
			return display, true
		}
	}
	return displays[0], true
}

// Nearest returns the display whose work area has the largest intersection
// with the rectangle. If there is no intersection, it chooses the closest
// work-area center.
func (s *ScreenManager) Nearest(rect view.Rect) (Display, bool) {
	displays := s.Displays()
	if len(displays) == 0 {
		return Display{}, false
	}
	best := displays[0]
	bestArea := intersectionArea(rect, best.WorkArea)
	bestDistance := centerDistance(rect, best.WorkArea)
	for _, display := range displays[1:] {
		area := intersectionArea(rect, display.WorkArea)
		distance := centerDistance(rect, display.WorkArea)
		if area > bestArea || (area == bestArea && distance < bestDistance) {
			best, bestArea, bestDistance = display, area, distance
		}
	}
	return best, true
}

func intersectionArea(a, b view.Rect) float64 {
	width := math.Max(0, math.Min(float64(a.Right), float64(b.Right))-math.Max(float64(a.Left), float64(b.Left)))
	height := math.Max(0, math.Min(float64(a.Bottom), float64(b.Bottom))-math.Max(float64(a.Top), float64(b.Top)))
	return width * height
}

func centerDistance(a, b view.Rect) float64 {
	ax, ay := float64(a.Left+a.Right)/2, float64(a.Top+a.Bottom)/2
	bx, by := float64(b.Left+b.Right)/2, float64(b.Top+b.Bottom)/2
	return math.Hypot(ax-bx, ay-by)
}

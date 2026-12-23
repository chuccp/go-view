package window

import (
	"testing"

	"github.com/chuccp/go-view/internal/system"
	publicsystem "github.com/chuccp/go-view/system"
	"github.com/chuccp/go-view/view"
)

func TestScreenManagerDisplaysAndNearest(t *testing.T) {
	backend := &fakeBackend{displays: []system.Display{
		{
			ID:          "primary",
			Bounds:      view.Rect{Right: 1920, Bottom: 1080},
			WorkArea:    view.Rect{Right: 1920, Bottom: 1040},
			ScaleFactor: 1,
			Primary:     true,
		},
		{
			ID:          "secondary",
			Bounds:      view.Rect{Left: 1920, Top: -200, Right: 3840, Bottom: 900},
			WorkArea:    view.Rect{Left: 1920, Top: -200, Right: 3840, Bottom: 860},
			ScaleFactor: 2,
		},
	}}
	core, _, _ := newRootCoreWithBackend(t, func() Window {
		return newTestWindow("screens", nil)
	}, backend)
	screens := core.ctx.MustGetAdapter[publicsystem.ScreenAdapter]()
	if !screens.Supported() || len(screens.Displays()) != 2 {
		t.Fatalf("supported=%v displays=%v", screens.Supported(), screens.Displays())
	}
	primary, ok := screens.Primary()
	if !ok || primary.ID != "primary" {
		t.Fatalf("primary = %+v, %v", primary, ok)
	}
	nearest, ok := screens.Nearest(view.Rect{Left: 1800, Top: 100, Right: 2200, Bottom: 500})
	if !ok || nearest.ID != "secondary" {
		t.Fatalf("nearest = %+v, %v", nearest, ok)
	}
}

func TestWindowStateRejectsOffscreenPosition(t *testing.T) {
	store := &memoryWindowStateStore{states: map[string]WindowStateData{
		"main": {
			X: 5000, Y: 4000, Width: 500, Height: 400,
			State: WindowNormal, HasPosition: true,
		},
	}}
	backend := &fakeBackend{}
	host := newTestHost(backend)
	host.windowStateStore = store
	core, err := newWindowCore(host, func() Window {
		return newTestWindow("main", nil)
	}, system.Options{
		Title: "main", Width: 800, Height: 600, StateKey: "main",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	native := backend.windows[0]
	if native.x != 0 || native.y != 0 {
		t.Fatalf("offscreen position restored at %d,%d", native.x, native.y)
	}
	if core.restoredWindowState == nil || core.restoredWindowState.HasPosition {
		t.Fatalf("restored state = %+v", core.restoredWindowState)
	}
}

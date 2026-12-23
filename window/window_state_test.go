package window

import (
	"maps"
	"path/filepath"
	"testing"

	"github.com/chuccp/go-view/internal/system"
)

type memoryWindowStateStore struct {
	states map[string]WindowStateData
	saves  int
}

func (s *memoryWindowStateStore) LoadWindowStates() (map[string]WindowStateData, error) {
	return maps.Clone(s.states), nil
}

func (s *memoryWindowStateStore) SaveWindowStates(states map[string]WindowStateData) error {
	s.saves++
	s.states = maps.Clone(states)
	if s.states == nil {
		s.states = make(map[string]WindowStateData)
	}
	return nil
}

func TestWindowStateRestoreAndPersist(t *testing.T) {
	store := &memoryWindowStateStore{states: map[string]WindowStateData{
		"main": {X: 24, Y: 36, Width: 520, Height: 380, State: WindowMaximized, HasPosition: true},
	}}
	backend := &fakeBackend{}
	host := newTestHost(backend)
	host.windowStateStore = store
	core, err := newWindowCore(host, func() Window {
		return newTestWindow("main", nil)
	}, system.Options{
		Title:     "main",
		Width:     800,
		Height:    600,
		Resizable: true,
		StateKey:  "main",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !core.destroyed {
			core.finish()
			if !core.destroyed {
				core.closeNow()
			}
		}
	})
	if width, height := core.ctx.GetWindow().Size(); width != 520 || height != 380 {
		t.Fatalf("restored size = %dx%d", width, height)
	}
	native := backend.windows[0]
	if native.x != 24 || native.y != 36 {
		t.Fatalf("restored position = %d,%d", native.x, native.y)
	}

	core.create(nil)
	core.show()
	core.restoreWindowState()
	if core.ctx.GetWindow().State() != WindowMaximized {
		t.Fatalf("restored state = %v", core.ctx.GetWindow().State())
	}
	core.ctx.GetWindow().Unmaximize().SetSize(610, 440).SetPosition(40, 50)
	core.finish()

	state := store.states["main"]
	if state.Width != 610 || state.Height != 440 || state.X != 40 || state.Y != 50 || !state.HasPosition {
		t.Fatalf("saved state = %+v", state)
	}
	if store.saves == 0 {
		t.Fatal("window state store was not saved")
	}
}

func TestJSONWindowStateStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "window-state.json")
	store := &JSONWindowStateStore{Path: path}
	missing, err := store.LoadWindowStates()
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing load = %v, %v", missing, err)
	}
	want := map[string]WindowStateData{
		"editor": {X: 10, Y: 20, Width: 900, Height: 700, State: WindowFullscreen, HasPosition: true},
	}
	if err := store.SaveWindowStates(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if got["editor"] != want["editor"] {
		t.Fatalf("loaded state = %+v, want %+v", got, want)
	}
}

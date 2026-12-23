package window

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/chuccp/go-view/internal/system"
	"github.com/chuccp/go-view/view"
)

// WindowStateData is the persistent portion of one native window.
type WindowStateData struct {
	X, Y          int
	Width, Height int
	State         WindowState
	HasPosition   bool
}

// WindowStateStore loads and saves window states by StateKey.
type WindowStateStore interface {
	LoadWindowStates() (map[string]WindowStateData, error)
	SaveWindowStates(map[string]WindowStateData) error
}

// JSONWindowStateStore stores window states in one JSON file.
type JSONWindowStateStore struct {
	Path string
}

// LoadWindowStates implements WindowStateStore.
func (s *JSONWindowStateStore) LoadWindowStates() (map[string]WindowStateData, error) {
	if s == nil || s.Path == "" {
		return nil, errors.New("goview: empty window state path")
	}
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return make(map[string]WindowStateData), nil
	}
	if err != nil {
		return nil, err
	}
	states := make(map[string]WindowStateData)
	if len(data) == 0 {
		return states, nil
	}
	if err := json.Unmarshal(data, &states); err != nil {
		return nil, fmt.Errorf("goview: decode window states: %w", err)
	}
	return states, nil
}

// SaveWindowStates implements WindowStateStore.
func (s *JSONWindowStateStore) SaveWindowStates(states map[string]WindowStateData) error {
	if s == nil || s.Path == "" {
		return errors.New("goview: empty window state path")
	}
	data, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(s.Path), ".window-state-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if _, err := temp.Write(append(data, '\n')); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, s.Path)
}

func defaultWindowStateStore(title string) WindowStateStore {
	config, err := os.UserConfigDir()
	if err != nil || config == "" {
		return nil
	}
	name := safePathName(title)
	if name == "" {
		name = "go-view"
	}
	return &JSONWindowStateStore{
		Path: filepath.Join(config, name, "window-state.json"),
	}
}

func safePathName(value string) string {
	value = strings.TrimSpace(value)
	var builder strings.Builder
	for _, r := range value {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			builder.WriteRune(r)
		case r == '-', r == '_', r == '.':
			builder.WriteRune(r)
		default:
			builder.WriteByte('-')
		}
	}
	return strings.Trim(builder.String(), "-")
}

func (h *windowHost) loadWindowStates() {
	if h == nil || h.windowStatesLoaded {
		return
	}
	h.windowStatesLoaded = true
	if h.windowStateStore == nil {
		h.windowStateStore = defaultWindowStateStore(h.title)
	}
	if h.windowStateStore == nil {
		h.windowStates = make(map[string]WindowStateData)
		return
	}
	states, err := h.windowStateStore.LoadWindowStates()
	if err != nil {
		fmt.Fprintf(os.Stderr, "goview: load window states: %v\n", err)
		states = nil
	}
	if states == nil {
		states = make(map[string]WindowStateData)
	}
	h.windowStates = states
}

func (h *windowHost) windowState(key string) (WindowStateData, bool) {
	if h == nil || key == "" {
		return WindowStateData{}, false
	}
	h.loadWindowStates()
	state, ok := h.windowStates[key]
	return state, ok
}

func (h *windowHost) saveWindowState(key string, state WindowStateData) {
	if h == nil || key == "" {
		return
	}
	h.loadWindowStates()
	h.windowStates[key] = state
	if h.windowStateStore == nil {
		return
	}
	if err := h.windowStateStore.SaveWindowStates(h.windowStates); err != nil {
		fmt.Fprintf(os.Stderr, "goview: save window states: %v\n", err)
	}
}

func (c *windowCore) restoreWindowState() {
	if c == nil || c.restoredWindowState == nil || c.native == nil {
		return
	}
	controller := c.ctx.GetWindow()
	switch c.restoredWindowState.State {
	case WindowMaximized:
		controller.Maximize()
	case WindowFullscreen:
		controller.SetFullscreen(true)
	}
	c.restoredWindowState = nil
}

func (c *windowCore) persistWindowState() {
	if c == nil || c.destroyed || c.stateKey == "" || c.native == nil || c.appHost == nil {
		return
	}
	state := WindowNormal
	if backend, ok := c.native.(system.WindowControllerBackend); ok {
		state = backend.WindowState()
	}
	if state == WindowMinimized {
		if _, exists := c.appHost.windowState(c.stateKey); exists {
			return
		}
		state = WindowNormal
	}
	x, y, width, height := 0, 0, int(c.width+0.5), int(c.height+0.5)
	if bounds, ok := c.native.(system.WindowBoundsProvider); ok {
		x, y, width, height = bounds.WindowBounds()
	}
	if width <= 0 || height <= 0 {
		width, height = int(c.width+0.5), int(c.height+0.5)
	}
	c.appHost.saveWindowState(c.stateKey, WindowStateData{
		X:           x,
		Y:           y,
		Width:       width,
		Height:      height,
		State:       state,
		HasPosition: true,
	})
}

func (h *windowHost) validWindowPosition(state WindowStateData) bool {
	if h == nil || h.platform == nil || !state.HasPosition {
		return false
	}
	provider, ok := h.platform.(system.DisplayProvider)
	if !ok {
		return true
	}
	displays := provider.Displays()
	if len(displays) == 0 {
		return true
	}
	rect := view.Rect{
		Left:   float32(state.X),
		Top:    float32(state.Y),
		Right:  float32(state.X + max(state.Width, 1)),
		Bottom: float32(state.Y + max(state.Height, 1)),
	}
	for _, display := range displays {
		work := display.WorkArea
		width := min(rect.Right, work.Right) - max(rect.Left, work.Left)
		height := min(rect.Bottom, work.Bottom) - max(rect.Top, work.Top)
		if width >= 32 && height >= 32 {
			return true
		}
	}
	return false
}

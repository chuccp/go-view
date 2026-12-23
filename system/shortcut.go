package system

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	internalsystem "github.com/chuccp/go-view/internal/system"
)

// GlobalShortcut describes a system-wide keyboard shortcut.
type GlobalShortcut struct {
	Key     string
	Ctrl    bool
	Shift   bool
	Alt     bool
	Command bool
}

// ShortcutHandle releases one global shortcut registration.
type ShortcutHandle interface {
	Close() error
}

// GlobalShortcutAdapter is the system-wide shortcut adapter.
type GlobalShortcutAdapter interface {
	Supported() bool
	Register(shortcut GlobalShortcut, handler func()) (ShortcutHandle, error)
}

// GlobalShortcutBackend is the platform contract consumed by
// GlobalShortcutManager.
type GlobalShortcutBackend interface {
	Supported() bool
	IsUIThread() bool
	RegisterGlobalShortcut(shortcut GlobalShortcut, handler func()) (ShortcutHandle, error)
}

// GlobalShortcutManager registers system-wide keyboard shortcuts.
type GlobalShortcutManager struct {
	backend GlobalShortcutBackend
}

// NewGlobalShortcutManager creates a shortcut manager backed by backend. A nil
// backend yields an unsupported manager.
func NewGlobalShortcutManager(backend GlobalShortcutBackend) *GlobalShortcutManager {
	return &GlobalShortcutManager{backend: backend}
}

// Supported reports whether the backend implements global shortcuts.
func (m *GlobalShortcutManager) Supported() bool {
	return m != nil && m.backend != nil && m.backend.Supported()
}

// Register installs one global shortcut. The handler runs on the UI thread.
func (m *GlobalShortcutManager) Register(
	shortcut GlobalShortcut,
	handler func(),
) (ShortcutHandle, error) {
	if m == nil || m.backend == nil {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	if !m.backend.IsUIThread() {
		return nil, internalsystem.ErrAdapterUIThread
	}
	if handler == nil {
		return nil, errors.New("goview: global shortcut handler is nil")
	}
	normalized, err := normalizeGlobalShortcut(shortcut)
	if err != nil {
		return nil, err
	}
	if !m.backend.Supported() {
		return nil, internalsystem.ErrAdapterUnsupported
	}
	raw, err := m.backend.RegisterGlobalShortcut(normalized, handler)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("goview: global shortcut backend returned nil handle")
	}
	var once sync.Once
	var closeErr error
	return shortcutHandleFunc(func() error {
		once.Do(func() {
			closeErr = raw.Close()
		})
		return closeErr
	}), nil
}

type shortcutHandleFunc func() error

func (f shortcutHandleFunc) Close() error {
	if f == nil {
		return nil
	}
	return f()
}

func normalizeGlobalShortcut(shortcut GlobalShortcut) (GlobalShortcut, error) {
	key := strings.TrimSpace(shortcut.Key)
	if key == "" {
		return GlobalShortcut{}, errors.New("goview: global shortcut key is required")
	}
	upper := strings.ToUpper(key)
	normalized := strings.ToLower(key)
	if len([]rune(key)) != 1 {
		switch normalized {
		case "space", "tab", "enter", "escape", "delete":
		default:
			validFunction := len(upper) >= 2 && len(upper) <= 3 &&
				upper[0] == 'F' && upper[1] >= '1' && upper[1] <= '9'
			if !validFunction {
				return GlobalShortcut{}, fmt.Errorf("goview: unsupported global shortcut key %q", shortcut.Key)
			}
			normalized = upper
		}
	}
	return GlobalShortcut{
		Key:     normalized,
		Ctrl:    shortcut.Ctrl,
		Shift:   shortcut.Shift,
		Alt:     shortcut.Alt,
		Command: shortcut.Command,
	}, nil
}

var _ GlobalShortcutAdapter = (*GlobalShortcutManager)(nil)

package system

// GlobalShortcutHandle releases one registered system-wide shortcut.
type GlobalShortcutHandle interface {
	Close() error
}

// GlobalShortcutBackend registers system-wide keyboard shortcuts.
type GlobalShortcutBackend interface {
	RegisterGlobalShortcut(shortcut Shortcut, handler func()) (GlobalShortcutHandle, error)
}

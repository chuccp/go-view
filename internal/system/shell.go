package system

// ShellBackend integrates with the desktop file manager and default apps.
type ShellBackend interface {
	OpenExternal(url string) error
	OpenPath(path string) error
	ShowInFolder(path string) error
	Trash(path string) error
	Beep() error
}

package system

// FileFilter describes one selectable file type in a native file dialog.
type FileFilter struct {
	Name       string
	Extensions []string
}

// FileDialogOptions configures a native open or save panel.
type FileDialogOptions struct {
	Title            string
	Message          string
	InitialDirectory string
	InitialFile      string
	Filters          []FileFilter
	AllowMultiple    bool
	AllowDirectories bool
}

// ConfirmDialogOptions configures a native confirmation dialog.
type ConfirmDialogOptions struct {
	Title       string
	Message     string
	ConfirmText string
	CancelText  string
	DefaultNo   bool
	Destructive bool
}

// NativeDialogBackend is implemented by Window backends that can show native
// file and confirmation dialogs. Calls must be made on the UI thread.
type NativeDialogBackend interface {
	OpenFileDialog(options FileDialogOptions) ([]string, error)
	SaveFileDialog(options FileDialogOptions) (string, error)
	ConfirmDialog(options ConfirmDialogOptions) (bool, error)
}

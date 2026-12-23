package window

import (
	"errors"
	"strings"

	"github.com/chuccp/go-view/internal/system"
)

var (
	// ErrDialogUnsupported is returned when the current backend has no native
	// file or confirmation dialog implementation.
	ErrDialogUnsupported = errors.New("goview: native dialogs are not supported by this backend")
	// ErrDialogUIThread is returned when a modal dialog is invoked off the UI
	// thread.
	ErrDialogUIThread = errors.New("goview: native dialogs must be shown on the UI thread")
)

// FileFilter describes one selectable file type in a native dialog. Extensions
// may be written with or without a leading dot.
type FileFilter struct {
	Name       string
	Extensions []string
}

// OpenFileDialog is a reusable native open-file panel initialized with a
// Window Context. It is not a View and does not bind to one.
type OpenFileDialog struct {
	ctx    *Context
	config dialogConfig
}

// SaveFileDialog is a reusable native save-file panel initialized with a
// Window Context. It is not a View and does not bind to one.
type SaveFileDialog struct {
	ctx    *Context
	config dialogConfig
}

// ConfirmDialog is a reusable native confirmation prompt initialized with a
// Window Context. It is not a View and does not bind to one.
type ConfirmDialog struct {
	ctx    *Context
	config dialogConfig
	active bool
}

// NewOpenFileDialog creates an open-file panel for ctx.
func NewOpenFileDialog(ctx *Context, options ...Option) *OpenFileDialog {
	return &OpenFileDialog{ctx: ctx, config: configureDialog(options...)}
}

// Open shows the platform file picker. It returns nil, nil when the user
// cancels.
func (d *OpenFileDialog) Open() ([]string, error) {
	if d == nil || d.ctx == nil {
		return nil, ErrDialogUnsupported
	}
	backend, err := d.ctx.dialogBackend()
	if err != nil {
		return nil, err
	}
	return backend.OpenFileDialog(toPlatformFileDialog(d.config))
}

// NewSaveFileDialog creates a save-file panel for ctx.
func NewSaveFileDialog(ctx *Context, options ...Option) *SaveFileDialog {
	return &SaveFileDialog{ctx: ctx, config: configureDialog(options...)}
}

// Save shows the platform save panel. It returns an empty string when the
// user cancels.
func (d *SaveFileDialog) Save() (string, error) {
	if d == nil || d.ctx == nil {
		return "", ErrDialogUnsupported
	}
	backend, err := d.ctx.dialogBackend()
	if err != nil {
		return "", err
	}
	return backend.SaveFileDialog(toPlatformFileDialog(d.config))
}

// NewConfirmDialog creates a confirmation prompt for ctx.
func NewConfirmDialog(ctx *Context, options ...Option) *ConfirmDialog {
	config := configureDialog(options...)
	if config.title == "" {
		config.title = "Confirm"
	}
	if config.confirmText == "" {
		config.confirmText = "OK"
	}
	if config.cancelText == "" {
		config.cancelText = "Cancel"
	}
	return &ConfirmDialog{ctx: ctx, config: config}
}

// Show presents the confirmation. The callback receives whether the primary
// action was chosen and any backend error.
func (d *ConfirmDialog) Show(onResult func(bool, error)) bool {
	if d == nil || d.ctx == nil || d.active {
		return false
	}
	d.active = true
	finish := func(confirmed bool, err error) {
		d.active = false
		if onResult != nil {
			onResult(confirmed, err)
		}
	}
	if d.config.overlay {
		config := confirmOverlayConfig(d.config)
		ok := showSystemDialog(d.ctx, config, func(result *Result) {
			finish(result != nil && result.Code == ResultOK, nil)
		})
		if !ok {
			finish(false, ErrDialogUnsupported)
		}
		return ok
	}
	backend, err := d.ctx.dialogBackend()
	if err != nil {
		finish(false, err)
		return false
	}
	confirmed, err := backend.ConfirmDialog(system.ConfirmDialogOptions{
		Title:       d.config.title,
		Message:     d.config.message,
		ConfirmText: d.config.confirmText,
		CancelText:  d.config.cancelText,
		DefaultNo:   d.config.defaultNo,
		Destructive: d.config.destructive,
	})
	finish(confirmed, err)
	return true
}

// IsOpen reports whether an asynchronous Overlay confirmation is active.
func (d *ConfirmDialog) IsOpen() bool { return d != nil && d.active }

func confirmOverlayConfig(config dialogConfig) dialogConfig {
	config.width = defaultIfNonPositive(config.width, 420)
	config.height = defaultIfNonPositive(config.height, 220)
	config.buttons = []SystemDialogButton{
		{Label: config.confirmText, Result: ResultOK, Primary: true, Destructive: config.destructive},
		{Label: config.cancelText, Result: ResultCanceled, Cancel: true},
	}
	config.defaultIdx = 0
	if config.defaultNo {
		config.defaultIdx = 1
	}
	config.cancelIdx = 1
	return config
}

func (c *Context) dialogBackend() (system.NativeDialogBackend, error) {
	if c == nil || c.core == nil || c.core.native == nil {
		return nil, ErrDialogUnsupported
	}
	backend, ok := c.core.native.(system.NativeDialogBackend)
	if !ok {
		return nil, ErrDialogUnsupported
	}
	if !c.core.isUIThread() {
		return nil, ErrDialogUIThread
	}
	return backend, nil
}

func toPlatformFileDialog(options dialogConfig) system.FileDialogOptions {
	filters := make([]system.FileFilter, 0, len(options.filters))
	for _, filter := range options.filters {
		extensions := make([]string, 0, len(filter.Extensions))
		for _, extension := range filter.Extensions {
			extension = strings.TrimSpace(extension)
			extension = strings.TrimPrefix(extension, ".")
			if extension != "" {
				extensions = append(extensions, extension)
			}
		}
		if filter.Name != "" || len(extensions) > 0 {
			filters = append(filters, system.FileFilter{
				Name:       filter.Name,
				Extensions: extensions,
			})
		}
	}
	return system.FileDialogOptions{
		Title:            options.title,
		Message:          options.message,
		InitialDirectory: options.initialDirectory,
		InitialFile:      options.initialFile,
		Filters:          filters,
		AllowMultiple:    options.allowMultiple,
		AllowDirectories: options.allowDirectories,
	}
}

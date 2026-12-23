package window

import (
	"reflect"
	"testing"

	"github.com/chuccp/go-view/internal/system"
)

func (w *fakeNativeWindow) OpenFileDialog(options system.FileDialogOptions) ([]string, error) {
	w.lastFileOptions = options
	return append([]string(nil), w.openFiles...), nil
}

func (w *fakeNativeWindow) SaveFileDialog(options system.FileDialogOptions) (string, error) {
	w.lastFileOptions = options
	return w.savePath, nil
}

func (w *fakeNativeWindow) ConfirmDialog(options system.ConfirmDialogOptions) (bool, error) {
	w.lastConfirmChoice = options
	return w.confirm, nil
}

func TestContextNativeDialogs(t *testing.T) {
	core, _, backend := newRootCore(t, newTestWindow("dialogs", nil))
	native := backend.windows[0]
	native.openFiles = []string{"/tmp/report.txt"}
	native.savePath = "/tmp/export.txt"
	native.confirm = true

	paths, err := NewOpenFileDialog(core.ctx,
		WithTitle("Open report"),
		WithAllowMultiple(true),
		WithFilters(FileFilter{Name: "Documents", Extensions: []string{".txt", "md"}}),
	).Open()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(paths, native.openFiles) {
		t.Fatalf("paths = %v, want %v", paths, native.openFiles)
	}
	if !native.lastFileOptions.AllowMultiple ||
		len(native.lastFileOptions.Filters) != 1 ||
		!reflect.DeepEqual(native.lastFileOptions.Filters[0].Extensions, []string{"txt", "md"}) {
		t.Fatalf("open options = %+v", native.lastFileOptions)
	}

	savePath, err := NewSaveFileDialog(core.ctx,
		WithInitialFile("export.txt"),
		WithFilters(FileFilter{Name: "Text", Extensions: []string{"txt"}}),
	).Save()
	if err != nil {
		t.Fatal(err)
	}
	if savePath != native.savePath || native.lastFileOptions.InitialFile != "export.txt" {
		t.Fatalf("save = %q options=%+v", savePath, native.lastFileOptions)
	}

	var confirmed bool
	var confirmErr error
	if !NewConfirmDialog(core.ctx,
		WithTitle("Delete?"),
		WithMessage("This cannot be undone."),
		WithConfirmText("Delete"),
		WithCancelText("Keep"),
		WithDestructive(true),
		WithDefaultNo(true),
	).Show(func(value bool, err error) {
		confirmed, confirmErr = value, err
	}) {
		t.Fatal("confirm dialog did not start")
	}
	if confirmErr != nil {
		t.Fatal(confirmErr)
	}
	if !confirmed {
		t.Fatal("confirmed = false, want fake result")
	}
	if native.lastConfirmChoice.Title != "Delete?" ||
		!native.lastConfirmChoice.Destructive ||
		!native.lastConfirmChoice.DefaultNo {
		t.Fatalf("confirm options = %+v", native.lastConfirmChoice)
	}
}

func TestConfirmDialogOverlayDefaultsToCancel(t *testing.T) {
	config := confirmOverlayConfig(configureDialog(
		WithOverlay(true),
		WithConfirmText("Delete"),
		WithCancelText("Keep"),
		WithDefaultNo(true),
	))
	if config.defaultIdx != 1 {
		t.Fatalf("default button index = %d, want cancel", config.defaultIdx)
	}
	if config.cancelIdx != 1 {
		t.Fatalf("cancel button index = %d, want 1", config.cancelIdx)
	}
	if len(config.buttons) != 2 ||
		config.buttons[0].Label != "Delete" ||
		config.buttons[1].Label != "Keep" {
		t.Fatalf("confirm buttons = %+v", config.buttons)
	}
}

package window

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestSystemDialogOverlayPresentation(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	var result *Result
	dialog := NewSystemDialog(root.ctx,
		WithOverlay(true),
		WithTitle("Overlay dialog"),
		WithMessage("In-window modal."),
		WithButton(SystemDialogButton{
			Label: "OK", Result: ResultOK, Primary: true,
		}),
		WithCancelButton(-1),
	)
	if !dialog.Show(func(value *Result) { result = value }) {
		t.Fatal("overlay SystemDialog.Show returned false")
	}
	if len(backend.windows) != 1 {
		t.Fatalf("native window count = %d, want only the owner", len(backend.windows))
	}
	if !view.HasOverlay(root.ctx) {
		t.Fatal("overlay system dialog is not showing")
	}
	root.keyDown(view.KeyEscape, 0, false, false, false)
	if view.HasOverlay(root.ctx) {
		t.Fatal("overlay system dialog did not dismiss")
	}
	if result == nil || result.Code != ResultCanceled {
		t.Fatalf("overlay cancel result = %+v", result)
	}
}

func TestSystemFormDialogOverlayCanClose(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("main", nil))
	var result *Result
	dialog := SystemFormDialog(root.ctx,
		WithTitle("Overlay form"),
		WithOverlay(true),
	)
	if !dialog.Show(func(value *Result) { result = value }) {
		t.Fatal("overlay SystemFormDialog.Show returned false")
	}
	if len(backend.windows) != 1 || !dialog.IsOpen() {
		t.Fatal("overlay form did not open in the owner window")
	}
	if !dialog.Close() || dialog.IsOpen() {
		t.Fatal("overlay form did not close")
	}
	if result == nil || result.Code != ResultCanceled {
		t.Fatalf("overlay form close result = %+v", result)
	}
}

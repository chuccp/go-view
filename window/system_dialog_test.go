package window

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

func TestSystemDialogUsesNativeModalWindow(t *testing.T) {
	parent := newTestWindow("parent", nil)
	root, _, backend := newRootCore(t, parent)
	parent.ctx.GetWindow().SetSize(900, 700)

	var result *Result
	ok := showSystemDialog(root.ctx, normalizeSystemDialogConfig(configureDialog(
		WithTitle("Rename table"),
		WithMessage("Enter a new table name."),
		WithSize(460, 240),
		WithContent(func(ctx *Context) view.ViewRef {
			return view.NewEditText(ctx).SetText("customers")
		}),
		WithButtons(
			SystemDialogButton{
				Label: "Rename", Result: ResultOK, Primary: true,
				OnClick: func(_ *Context, data *Bundle) bool {
					data.PutString("name", "customers_v2")
					return true
				},
			},
			SystemDialogButton{Label: "Cancel", Result: ResultCanceled, Cancel: true},
		),
		WithDefaultButton(0),
		WithCancelButton(1),
	)), func(value *Result) {
		result = value
	})
	if !ok {
		t.Fatal("system dialog did not open")
	}
	if got := len(backend.windows); got != 2 {
		t.Fatalf("native window count = %d, want 2", got)
	}
	opts := backend.opts
	if opts.Title != "Rename table" || opts.Width != 460 || opts.Height != 240 {
		t.Fatalf("dialog options = %+v", opts)
	}
	if !opts.Modal || !opts.CenterParent || !opts.NoMenu || !opts.NoIcon ||
		opts.Cascade || opts.Resizable ||
		opts.HideTitleBar || opts.Frameless {
		t.Fatalf("dialog native options = %+v", opts)
	}
	childNative := backend.windows[1]
	if !childNative.modal || childNative.modalParent != root.native {
		t.Fatalf("native modal state = %+v", childNative)
	}
	if root.life.State() != StateShown {
		t.Fatalf("parent state = %v, want shown and input-blocked", root.life.State())
	}
	if root.canInput() {
		t.Fatal("parent accepted input while the modal dialog was open")
	}

	child := root.children[0]
	dialog, ok := child.outer.(*systemDialogWindow)
	if !ok {
		t.Fatalf("dialog window type = %T", child.outer)
	}
	if !dialog.performAction(0) {
		t.Fatal("dialog primary action did not close")
	}
	if result == nil || result.Code != ResultOK {
		t.Fatalf("dialog result = %+v, want OK", result)
	}
	if name, ok := result.Data.GetString("name"); !ok || name != "customers_v2" {
		t.Fatalf("dialog form data = %q, %v", name, ok)
	}
}

func TestShowSystemFormValidationCanKeepDialogOpen(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("parent", nil))
	attempts := 0
	dialog := SystemFormDialog(root.ctx,
		WithTitle("Create database"),
		WithSubmitText("Create"),
		WithCancelText("Cancel"),
		WithCollect(func(_ *Context, _ *Bundle) bool {
			attempts++
			return false
		}),
	)
	if !dialog.Open(nil) {
		t.Fatal("SystemFormDialog.Open returned false")
	}
	window := root.children[0].outer.(*systemDialogWindow)
	if window.performAction(0) {
		t.Fatal("invalid form action unexpectedly closed the dialog")
	}
	if attempts != 1 {
		t.Fatalf("validation attempts = %d, want 1", attempts)
	}
	if root.children[0].destroyed || root.children[0].finishing {
		t.Fatal("dialog closed after failed validation")
	}
}

func TestShowMessageBoxUsesDefaultOKButton(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("parent", nil))
	if !MessageBox(root.ctx,
		WithTitle("Information"),
		WithMessage("Operation completed."),
	).Show(nil) {
		t.Fatal("MessageBox.Show returned false")
	}
	dialog := root.children[0].outer.(*systemDialogWindow)
	if len(dialog.config.buttons) != 1 {
		t.Fatalf("message buttons = %+v, want one OK", dialog.config.buttons)
	}
	button := dialog.config.buttons[0]
	if button.Label != "OK" || button.Result != ResultOK || !button.Primary {
		t.Fatalf("message button = %+v", button)
	}
	if dialog.config.cancelIdx != -1 {
		t.Fatalf("message cancel index = %d, want close-box cancellation", dialog.config.cancelIdx)
	}
}

func TestSystemFormDialogCanBeClosedProgrammatically(t *testing.T) {
	root, _, _ := newRootCore(t, newTestWindow("parent", nil))
	var result *Result
	dialog := SystemFormDialog(root.ctx, WithTitle("Close test"))
	if !dialog.Show(func(value *Result) {
		result = value
	}) {
		t.Fatal("SystemFormDialog.Show returned false")
	}
	if !dialog.IsOpen() {
		t.Fatal("form dialog did not record its open window")
	}
	if !dialog.Close() {
		t.Fatal("SystemFormDialog.Close returned false")
	}
	if dialog.IsOpen() {
		t.Fatal("form dialog remained open after Close")
	}
	if result == nil || result.Code != ResultCanceled {
		t.Fatalf("closed form result = %+v, want canceled", result)
	}
}

func TestSystemDialogIconIsOptional(t *testing.T) {
	root, _, backend := newRootCore(t, newTestWindow("parent", nil))
	icon := view.NewImage(16, 16)
	if !showSystemDialog(root.ctx, normalizeSystemDialogConfig(configureDialog(
		WithTitle("With icon"),
		WithMessage("Optional icon."),
		WithIcon(icon),
	)), nil) {
		t.Fatal("system dialog did not open")
	}
	if backend.opts.NoIcon {
		t.Fatal("window with a configured icon was marked iconless")
	}
	if native := backend.windows[1]; native.icon != icon {
		t.Fatalf("native dialog icon = %p, want %p", native.icon, icon)
	}
}

package view

import (
	"errors"
	"testing"
	"time"
)

func TestFormValidationAndSubmit(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 320, 240)
	form := NewForm(ctx)
	edit := NewEditText(ctx)
	name := form.AddField(
		WithFieldID("name"),
		WithLabel("Name"),
		WithRequired(true),
		WithValidators(
			func(value any) error {
				if len(value.(string)) < 3 {
					return errors.New("too short")
				}
				return nil
			},
		),
		WithControl(edit),
	)
	root.SetContent(form)
	root.Process()

	submits := 0
	form.OnSubmit(func(*Form) bool {
		submits++
		return true
	})
	if form.Submit() {
		t.Fatal("empty required field submitted")
	}
	if name.Error() == "" || !edit.HasFocus() {
		t.Fatalf("error=%q focused=%v", name.Error(), edit.HasFocus())
	}
	edit.SetText("ab")
	if form.Submit() || name.Error() != "too short" {
		t.Fatalf("validator error = %q", name.Error())
	}
	edit.SetText("alice")
	if !form.Submit() || submits != 1 || name.Error() != "" {
		t.Fatalf("submit=%v submits=%d error=%q", form.Submit(), submits, name.Error())
	}
}

func TestProgressBarValueAndDrawing(t *testing.T) {
	ctx := &testContext{}
	progress := NewProgressBar(ctx).SetMax(200).SetValue(250)
	if progress.Value() != 200 {
		t.Fatalf("clamped value = %v", progress.Value())
	}
	progress.SetValue(50)
	canvas := &fakeCanvas{}
	progress.DrawContent(progress.View, canvas, Rect{Right: 100, Bottom: 8})
	if len(canvas.calls) < 2 {
		t.Fatalf("progress draw calls = %+v", canvas.calls)
	}
}

func TestAlertDialogButtons(t *testing.T) {
	ctx := &overlayTestContext{testContext: &testContext{}}
	root, _ := newTestRoot(ctx, 360, 240)
	host := &ViewHost{root: root}
	ctx.host = host
	root.SetContent(NewTextView(ctx, "content"))
	root.Process()

	alert := NewAlertDialog(ctx,
		WithTitle("Delete"),
		WithMessage("Delete item?"),
		WithAlertButtons(
			AlertButton{ID: "cancel", Text: "Cancel", Role: AlertCancel},
			AlertButton{ID: "delete", Text: "Delete", Role: AlertDestructive},
		),
		WithDefaultButtonID("cancel"),
		WithCancelButtonID("cancel"),
	)
	var result string
	if !alert.Show(func(id string) { result = id }) {
		t.Fatal("alert did not show")
	}
	host.Paint(&fakeCanvas{})
	alert.buttons[1].PerformClick()
	if result != "delete" || root.overlay != nil {
		t.Fatalf("result=%q overlay=%v", result, root.overlay)
	}
}

type toastTestContext struct {
	*testContext
	host *ViewHost
}

func (c *toastTestContext) ToastHost() ToastHost {
	return c.host
}

func TestToastShowsAboveContentWithoutFocus(t *testing.T) {
	base := &testContext{}
	ctx := &toastTestContext{testContext: base}
	root, canvas := newTestRoot(ctx, 320, 200)
	host := &ViewHost{root: root}
	ctx.host = host
	content := NewButton(ctx, "content")
	root.SetContent(content)
	host.Paint(canvas)
	content.RequestFocus()

	if !ShowToast(ctx, WithText("Saved"), WithDuration(time.Hour)) {
		t.Fatal("ShowToast returned false")
	}
	host.Paint(canvas)
	if root.toast == nil {
		t.Fatal("toast was not attached")
	}
	if !content.HasFocus() {
		t.Fatal("toast stole focus")
	}
	bounds := root.toast.absoluteBounds()
	if bounds.Bottom > 200 || bounds.Top < 100 {
		t.Fatalf("toast bounds = %+v", bounds)
	}
	host.DismissToast(root.toast)
	if root.toast != nil {
		t.Fatal("toast was not dismissed")
	}
}

type dragDropTestTarget struct {
	entered bool
	dropped bool
	files   []string
}

func (d *dragDropTestTarget) OnDragEnter(_ *View, e *DragEvent) bool {
	d.entered = true
	e.Accepted = true
	return true
}

func (d *dragDropTestTarget) OnDragOver(_ *View, e *DragEvent) bool {
	e.Accepted = true
	return true
}

func (d *dragDropTestTarget) OnDragLeave(*View, *DragEvent) {}

func (d *dragDropTestTarget) OnDrop(_ *View, e *DragEvent) {
	d.dropped = true
	d.files = append([]string(nil), e.Data.Files...)
	e.Accepted = true
}

func TestDragDropRoutesToHandler(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	host := &ViewHost{root: root}
	target := &dragDropTestTarget{}
	view := NewCustomView(ctx, target)
	view.SetSize(200, 80)
	root.SetContent(view)
	host.Paint(canvas)

	data := TransferData{
		Items: []TransferItem{{MIME: "text/plain", Data: []byte("hello")}},
		Files: []string{"/tmp/a.txt"},
	}
	if !host.DragEnter(data, 20, 20) {
		t.Fatal("DragEnter was not accepted")
	}
	if !host.DragOver(data, 30, 30) {
		t.Fatal("DragOver was not accepted")
	}
	if !host.Drop(data, 30, 30) {
		t.Fatal("Drop was not accepted")
	}
	if !target.entered || !target.dropped || len(target.files) != 1 {
		t.Fatalf("drop target = %+v", target)
	}
}

package view

import "testing"

type overlayTestContext struct {
	*testContext
	host *ViewHost
}

func newOverlayTestContext(width, height float32) (*overlayTestContext, *ViewHost) {
	ctx := &overlayTestContext{testContext: &testContext{}}
	host := NewViewHost(ctx, width, height, nil)
	ctx.host = host
	return ctx, host
}

func (c *overlayTestContext) OverlayHost() OverlayHost {
	return c.host
}

func TestOverlayDismissRestoresFocus(t *testing.T) {
	ctx, host := newOverlayTestContext(300, 200)
	contentButton := NewButton(ctx, "content")
	host.SetContentView(contentButton)
	if !contentButton.RequestFocus() {
		t.Fatal("content button did not take focus")
	}

	overlayRoot := NewFrameLayout(ctx)
	overlayButton := NewButton(ctx, "overlay")
	overlayRoot.AddView(overlayButton)
	overlay := NewOverlay(ctx, WithContent(overlayRoot))
	if !overlay.Show() || !overlay.IsShowing() {
		t.Fatal("Overlay did not show")
	}
	if !overlayButton.HasFocus() {
		t.Fatal("overlay did not take focus")
	}
	if contentButton.RequestFocus() {
		t.Fatal("content took focus while the overlay was showing")
	}
	host.KeyDown(KeyEscape, 0, false, false, false)
	if host.HasOverlay() || overlay.IsShowing() {
		t.Fatal("Escape did not dismiss Overlay")
	}
	if !contentButton.HasFocus() {
		t.Fatal("focus was not restored to content")
	}
}

func TestDialogShowDismissAndCancelable(t *testing.T) {
	ctx, host := newOverlayTestContext(320, 240)
	contentButton := NewButton(ctx, "content")
	host.SetContentView(contentButton)
	contentButton.RequestFocus()

	content := NewLinearLayout(ctx, Vertical)
	ok := NewButton(ctx, "OK")
	content.AddView(ok)
	var dismissed int
	dialog := NewDialog(ctx,
		WithContent(content),
		WithDismiss(func() { dismissed++ }),
	)
	ok.OnClick(func(*Event) { dialog.Dismiss() })
	if !dialog.Show() || !dialog.IsShowing() || !host.HasOverlay() {
		t.Fatal("dialog did not show")
	}
	if !ok.HasFocus() {
		t.Fatal("dialog did not focus its first button")
	}
	if !ok.PerformClick() {
		t.Fatal("dialog button click failed")
	}
	if dialog.IsShowing() || host.HasOverlay() || dismissed != 1 {
		t.Fatalf("dialog state shown=%v overlay=%v dismissed=%d", dialog.IsShowing(), host.HasOverlay(), dismissed)
	}
	if !contentButton.HasFocus() {
		t.Fatal("dialog dismiss did not restore content focus")
	}

	dialog = NewDialog(ctx,
		WithContent(content),
		WithCancelable(false),
	)
	if !dialog.Show() {
		t.Fatal("dialog did not show a second time")
	}
	host.KeyDown(KeyEscape, 0, false, false, false)
	if !dialog.IsShowing() {
		t.Fatal("non-cancelable dialog dismissed on Escape")
	}
	dialog.Dismiss()
	dialog = NewDialog(ctx, WithContent(content), WithCancelable(true))
	if !dialog.Show() {
		t.Fatal("cancelable dialog did not show")
	}
	host.KeyDown(KeyEscape, 0, false, false, false)
	if dialog.IsShowing() || host.HasOverlay() {
		t.Fatal("cancelable dialog did not dismiss on Escape")
	}
}

func TestSpinnerDropdownSelection(t *testing.T) {
	ctx, host := newOverlayTestContext(300, 220)
	spinner := NewSpinner(ctx, "A", "B", "C")
	spinner.SetID(1)
	var selectedIndex int = -1
	var selectedText string
	var changes int
	spinner.OnSelected(func(index int, text string) {
		selectedIndex, selectedText = index, text
	})
	spinner.OnChange(func(*Event) { changes++ })
	host.SetContentView(spinner)
	paintHost(host, 300, 220)
	if !spinner.RequestFocus() {
		t.Fatal("spinner did not take focus")
	}
	if !spinner.PerformClick() {
		t.Fatal("spinner click was not handled")
	}
	if !host.HasOverlay() || !spinner.open {
		t.Fatal("spinner dropdown did not open")
	}

	var option *View
	walkTree(host.root.overlay, func(v *View) {
		if item, ok := v.content.(*spinnerItem); ok && item.label == "C" {
			option = v
		}
	})
	if option == nil {
		t.Fatal("spinner option was not found")
	}
	if !option.PerformClick() {
		t.Fatal("spinner option click failed")
	}
	if host.HasOverlay() || spinner.open {
		t.Fatal("spinner dropdown did not dismiss")
	}
	if spinner.SelectedIndex() != 2 || spinner.SelectedText() != "C" {
		t.Fatalf("selection = %d/%q, want 2/C", spinner.SelectedIndex(), spinner.SelectedText())
	}
	if selectedIndex != 2 || selectedText != "C" || changes != 1 {
		t.Fatalf("callback = %d/%q changes=%d", selectedIndex, selectedText, changes)
	}
	if !spinner.HasFocus() {
		t.Fatal("spinner focus was not restored")
	}
}

func TestNestedOverlaysDismissTopOnly(t *testing.T) {
	ctx, host := newOverlayTestContext(320, 240)
	contentButton := NewButton(ctx, "content")
	host.SetContentView(contentButton)
	contentButton.RequestFocus()

	dialogButton := NewButton(ctx, "dialog")
	dialog := NewDialog(ctx, WithContent(dialogButton))
	if !dialog.Show() {
		t.Fatal("dialog did not show")
	}
	popButton := NewButton(ctx, "popover")
	pop := NewPopover(ctx, popButton, WithAnchor(dialogButton.BaseView()))
	if !pop.Show() {
		t.Fatal("popover did not show")
	}
	if host.OverlayCount() != 2 {
		t.Fatalf("overlay count = %d, want 2", host.OverlayCount())
	}
	host.KeyDown(KeyEscape, 0, false, false, false)
	if host.OverlayCount() != 1 || !dialog.IsShowing() || pop.IsShowing() {
		t.Fatalf("Escape closed the wrong layer: count=%d dialog=%v pop=%v",
			host.OverlayCount(), dialog.IsShowing(), pop.IsShowing())
	}
	if !dialogButton.HasFocus() {
		t.Fatal("focus did not return to the dialog")
	}
	host.KeyDown(KeyEscape, 0, false, false, false)
	if host.HasOverlay() || dialog.IsShowing() {
		t.Fatal("second Escape did not close the dialog")
	}
	if !contentButton.HasFocus() {
		t.Fatal("focus did not return to the content")
	}
}

func TestComboBoxOpensInsideDialog(t *testing.T) {
	ctx, host := newOverlayTestContext(320, 240)
	host.SetContentView(NewTextView(ctx, "content"))
	combo := NewComboBox(ctx, "A", "B")
	dialog := NewDialog(ctx, WithContent(combo))
	if !dialog.Show() {
		t.Fatal("dialog did not show")
	}
	combo.Open()
	if !combo.IsOpen() {
		t.Fatal("combo did not open inside the dialog")
	}
	if host.OverlayCount() != 2 || !dialog.IsShowing() {
		t.Fatalf("combo replaced the dialog: count=%d dialog=%v", host.OverlayCount(), dialog.IsShowing())
	}
	combo.Close()
	if combo.IsOpen() || host.OverlayCount() != 1 || !dialog.IsShowing() {
		t.Fatalf("closing the combo closed the dialog: count=%d dialog=%v",
			host.OverlayCount(), dialog.IsShowing())
	}
	dialog.Dismiss()
	if host.HasOverlay() || dialog.IsShowing() {
		t.Fatal("dialog did not dismiss")
	}
}

func TestPopoverAnchorsAndDismisses(t *testing.T) {
	ctx, host := newOverlayTestContext(300, 200)
	host.SetContentView(NewTextView(ctx, "content"))
	panel := NewFrameLayout(ctx)
	panel.AddView(NewTextView(ctx, "tip"))
	var dismissed int
	pop := NewPopover(ctx, panel,
		WithAnchorRect(Rect{Left: 40, Top: 30, Right: 90, Bottom: 50}),
		WithWidth(120),
		WithOffset(0, 4),
		WithDismiss(func() { dismissed++ }),
	)
	if !pop.Show() || !pop.IsShowing() || host.OverlayCount() != 1 {
		t.Fatal("popover did not show")
	}
	host.Paint(&fakeCanvas{})
	bounds := panel.BoundsInWindow()
	if !near(bounds.Left, 40) || !near(bounds.Top, 54) {
		t.Fatalf("popover bounds = %+v, want left 40 top 54", bounds)
	}
	host.KeyDown(KeyEscape, 0, false, false, false)
	if pop.IsShowing() || host.HasOverlay() || dismissed != 1 {
		t.Fatalf("popover did not dismiss: shown=%v overlay=%v dismissed=%d",
			pop.IsShowing(), host.HasOverlay(), dismissed)
	}
}

func TestOverlayDismissedByWindowContentChange(t *testing.T) {
	ctx, host := newOverlayTestContext(200, 120)
	host.SetContentView(NewTextView(ctx, "content"))
	dialog := NewDialog(ctx, WithContent(NewTextView(ctx, "dialog")))
	if !dialog.Show() {
		t.Fatal("dialog did not show")
	}
	host.SetContentView(NewTextView(ctx, "replacement"))
	if host.HasOverlay() || dialog.IsShowing() {
		t.Fatal("content replacement did not dismiss overlay")
	}
}

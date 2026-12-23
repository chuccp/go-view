package view

import "testing"

func TestOverlayDismissesOnWindowDeactivateByDefault(t *testing.T) {
	ctx, host := newOverlayTestContext(320, 200)
	host.SetContentView(NewTextView(ctx, "content"))

	var dismissed int
	overlay := NewOverlay(ctx,
		WithContent(NewTextView(ctx, "popup")),
		WithDismiss(func() { dismissed++ }),
	)
	if !overlay.Show() {
		t.Fatal("overlay did not show")
	}
	paintHost(host, 320, 200)

	host.SetActive(false)
	if overlay.IsShowing() || host.HasOverlay() || dismissed != 1 {
		t.Fatalf("default overlay survived deactivation: showing=%v overlay=%v dismissed=%d",
			overlay.IsShowing(), host.HasOverlay(), dismissed)
	}
}

func TestOverlayCanRemainOpenAcrossWindowDeactivation(t *testing.T) {
	ctx, host := newOverlayTestContext(400, 240)

	var underlyingClicks int
	underlying := NewButton(ctx, "重新生成图片")
	underlying.OnClick(func(*Event) { underlyingClicks++ })
	host.SetContentView(underlying)
	paintHost(host, 400, 240)

	var insideClicks, dismissed int
	inside := NewButton(ctx, "生成图片")
	inside.OnClick(func(*Event) { insideClicks++ })
	panel := NewFrameLayout(ctx)
	panel.AddView(inside, LayoutParams{Width: 120, Height: 40, Gravity: GravityCenter})
	panel.OnClick(func(ev *Event) { ev.StopPropagation() })
	root := NewFrameLayout(ctx)
	root.AddView(panel, LayoutParams{Width: 220, Height: 140, Gravity: GravityCenter})
	root.OnClick(func(ev *Event) { ev.StopPropagation() })
	overlay := NewOverlay(ctx,
		WithContent(root),
		WithCancelable(false),
		WithDismissOnDeactivate(false),
		WithDismiss(func() { dismissed++ }),
	)
	if !overlay.Show() {
		t.Fatal("overlay did not show")
	}
	paintHost(host, 400, 240)

	host.SetActive(false)
	if !overlay.IsShowing() || !host.HasOverlay() || dismissed != 0 {
		t.Fatalf("persistent overlay closed on deactivation: showing=%v overlay=%v dismissed=%d",
			overlay.IsShowing(), host.HasOverlay(), dismissed)
	}

	host.SetActive(true)
	clickHost := func(x, y float32) {
		host.MouseMove(x, y)
		host.MouseDown(x, y, MouseLeft)
		host.MouseUp(x, y, MouseLeft)
	}
	// A click outside the persistent panel must be consumed by its overlay
	// backdrop instead of reaching the storyboard controls underneath.
	clickHost(10, 10)
	if underlyingClicks != 0 || dismissed != 0 || !overlay.IsShowing() {
		t.Fatalf("outside click leaked or dismissed overlay: underlying=%d dismissed=%d showing=%v",
			underlyingClicks, dismissed, overlay.IsShowing())
	}

	bounds := inside.BoundsInWindow()
	clickHost((bounds.Left+bounds.Right)/2, (bounds.Top+bounds.Bottom)/2)
	if insideClicks != 1 || dismissed != 0 || !overlay.IsShowing() {
		t.Fatalf("inside click was not handled: inside=%d dismissed=%d showing=%v",
			insideClicks, dismissed, overlay.IsShowing())
	}

	host.KeyDown(KeyEscape, 0, false, false, false)
	if !overlay.IsShowing() {
		t.Fatal("Escape dismissed a non-cancelable persistent overlay")
	}
	overlay.Dismiss()
	if overlay.IsShowing() || host.HasOverlay() || dismissed != 1 {
		t.Fatalf("explicit dismiss failed: showing=%v overlay=%v dismissed=%d",
			overlay.IsShowing(), host.HasOverlay(), dismissed)
	}
}

func TestWindowDeactivateDismissesTransientLayersAbovePersistentOverlay(t *testing.T) {
	ctx, host := newOverlayTestContext(320, 220)
	host.SetContentView(NewTextView(ctx, "content"))

	var persistentDismissed, transientDismissed int
	persistent := NewOverlay(ctx,
		WithContent(NewTextView(ctx, "persistent")),
		WithDismissOnDeactivate(false),
		WithDismiss(func() { persistentDismissed++ }),
	)
	if !persistent.Show() {
		t.Fatal("persistent overlay did not show")
	}
	transient := NewOverlay(ctx,
		WithContent(NewTextView(ctx, "transient")),
		WithDismiss(func() { transientDismissed++ }),
	)
	if !transient.Show() {
		t.Fatal("transient overlay did not show")
	}
	if host.OverlayCount() != 2 {
		t.Fatalf("overlay count = %d, want 2", host.OverlayCount())
	}
	paintHost(host, 320, 220)

	host.SetActive(false)
	if transient.IsShowing() || transientDismissed != 1 || host.OverlayCount() != 1 {
		t.Fatalf("transient layer was not dismissed: showing=%v dismissed=%d count=%d",
			transient.IsShowing(), transientDismissed, host.OverlayCount())
	}
	if !persistent.IsShowing() || persistentDismissed != 0 {
		t.Fatalf("persistent layer was dismissed: showing=%v dismissed=%d",
			persistent.IsShowing(), persistentDismissed)
	}

	host.SetActive(true)
	host.KeyDown(KeyEscape, 0, false, false, false)
	if persistent.IsShowing() || host.HasOverlay() || persistentDismissed != 1 {
		t.Fatalf("explicit dismissal failed after reactivation: showing=%v overlay=%v dismissed=%d",
			persistent.IsShowing(), host.HasOverlay(), persistentDismissed)
	}
}

func TestDialogCanRemainOpenAcrossWindowDeactivation(t *testing.T) {
	ctx, host := newOverlayTestContext(320, 220)
	host.SetContentView(NewTextView(ctx, "content"))

	dialog := NewDialog(ctx,
		WithContent(NewTextView(ctx, "dialog")),
		WithDismissOnDeactivate(false),
	)
	if !dialog.Show() {
		t.Fatal("dialog did not show")
	}
	paintHost(host, 320, 220)
	host.SetActive(false)
	if !dialog.IsShowing() || !host.HasOverlay() {
		t.Fatal("dialog configured to persist closed on deactivation")
	}
	host.SetActive(true)
	dialog.Dismiss()
	if dialog.IsShowing() || host.HasOverlay() {
		t.Fatal("persistent dialog did not dismiss explicitly")
	}
}

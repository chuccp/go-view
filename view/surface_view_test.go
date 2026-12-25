package view

import (
	"image"
	"testing"

	mediaSurface "github.com/chuccp/go-view/media/surface"
)

type surfaceTestDriver struct {
	attaches int
	updates  int
	detaches int
	rect     mediaSurface.Rect
	visible  bool
	overlays []mediaSurface.Rect
}

func (d *surfaceTestDriver) SurfaceAttached(mediaSurface.Surface) { d.attaches++ }

func (d *surfaceTestDriver) SurfaceUpdated(_ mediaSurface.Surface, rect mediaSurface.Rect, visible bool) {
	d.updates++
	d.rect, d.visible = rect, visible
}

func (d *surfaceTestDriver) SurfaceDetached(mediaSurface.Surface) { d.detaches++ }

func (d *surfaceTestDriver) SetSurfaceOverlays(_ mediaSurface.Surface, rects []mediaSurface.Rect) {
	d.overlays = append(d.overlays[:0], rects...)
}

func (d *surfaceTestDriver) CaptureSurface() (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, 2, 2)), nil
}

func TestSurfaceViewAutomaticallyOverlaysLaterControls(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)
	driver := &surfaceTestDriver{}
	frame := NewFrameLayout(ctx)
	surface := NewSurfaceView(ctx)
	surface.SetSurfaceHandler(driver)
	frame.AddView(surface, LayoutParams{Width: 160, Height: 90, Margins: Insets{Left: 10, Top: 20}})
	button := NewButton(ctx, "播放")
	frame.AddView(button, LayoutParams{Width: 60, Height: 30, Margins: Insets{Left: 30, Top: 60}})
	root.SetContent(frame)
	root.Process()
	if len(driver.overlays) != 1 {
		t.Fatalf("automatic overlays = %+v, want the later button only", driver.overlays)
	}
	overlay := driver.overlays[0]
	want := button.BoundsInWindow()
	if !near(overlay.Left, want.Left) || !near(overlay.Top, want.Top) || !near(overlay.Right, want.Right) || !near(overlay.Bottom, want.Bottom) {
		t.Fatalf("automatic overlay rect = %+v, want later button bounds %+v", overlay, want)
	}
	button.SetVisibility(Gone)
	root.Process()
	if len(driver.overlays) != 0 {
		t.Fatalf("hidden button remained an overlay = %+v", driver.overlays)
	}
}

func TestSurfaceViewRectFollowsScrollOffsetAndViewportClip(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 120)
	scroll := NewScrollView(ctx).SetScrollAxes(ScrollAxisVertical)
	content := NewLinearLayout(ctx, Vertical)
	surface := NewSurfaceView(ctx)
	driver := &surfaceTestDriver{}
	surface.SetSurfaceHandler(driver)
	content.AddView(surface, LayoutParams{Width: 100, Height: 80})
	content.AddView(NewTextView(ctx, "spacer"), LayoutParams{Width: 100, Height: 300})
	scroll.AddView(content, LayoutParams{Width: MatchParent})
	root.SetContent(scroll)
	root.Process()
	if !driver.visible || !near(driver.rect.Top, 0) || !near(driver.rect.Height(), 80) {
		t.Fatalf("initial native surface rect = %+v visible=%v", driver.rect, driver.visible)
	}

	scroll.ScrollTo(30)
	root.Process()
	if !driver.visible || !near(driver.rect.Top, 0) || !near(driver.rect.Height(), 50) {
		t.Fatalf("partially scrolled native surface rect = %+v visible=%v updates=%d scrollY=%v contentTop=%v surfaceTop=%v absTop=%v want clipped to 50 high", driver.rect, driver.visible, driver.updates, scroll.ScrollY(), content.bounds.Top, surface.bounds.Top, surface.absoluteBounds().Top)
	}

	scroll.ScrollTo(100)
	root.Process()
	if driver.visible {
		t.Fatalf("native surface scrolled completely outside viewport stayed visible: %+v", driver.rect)
	}

	scroll.ScrollTo(30)
	root.Process()
	if !driver.visible || !near(driver.rect.Height(), 50) {
		t.Fatalf("native surface did not return after scrolling back: %+v visible=%v", driver.rect, driver.visible)
	}
}

func TestSurfaceViewDriverLifetime(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)
	frame := NewFrameLayout(ctx)
	surface := NewSurfaceView(ctx)
	surface.SetSize(160, 90)
	driver := &surfaceTestDriver{}
	surface.SetSurfaceHandler(driver)
	frame.AddView(surface, LayoutParams{
		Width:   160,
		Height:  90,
		Margins: Insets{Left: 10, Top: 20},
	})
	root.SetContent(frame)
	root.Process()

	if driver.attaches != 1 || driver.updates == 0 || !driver.visible {
		t.Fatalf("driver attach=%d updates=%d visible=%v", driver.attaches, driver.updates, driver.visible)
	}
	if !near(driver.rect.Left, 10) || !near(driver.rect.Top, 20) ||
		!near(driver.rect.Width(), 160) || !near(driver.rect.Height(), 90) {
		t.Fatalf("surface rect = %+v", driver.rect)
	}
	if _, err := surface.CaptureSurface(); err != nil {
		t.Fatal(err)
	}

	root.SetContent(nil)
	if driver.detaches != 1 {
		t.Fatalf("driver detach count = %d", driver.detaches)
	}
}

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
}

func (d *surfaceTestDriver) SurfaceAttached(mediaSurface.Surface) { d.attaches++ }

func (d *surfaceTestDriver) SurfaceUpdated(_ mediaSurface.Surface, rect mediaSurface.Rect, visible bool) {
	d.updates++
	d.rect, d.visible = rect, visible
}

func (d *surfaceTestDriver) SurfaceDetached(mediaSurface.Surface) { d.detaches++ }

func (d *surfaceTestDriver) CaptureSurface() (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, 2, 2)), nil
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

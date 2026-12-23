package view

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"
)

func TestImagePixels(t *testing.T) {
	img := NewImage(2, 1)
	img.Set(0, 0, RGB(255, 0, 0))
	img.Set(1, 0, RGBA(0, 0, 255, 0.5))
	if got := img.At(0, 0); got != RGB(255, 0, 0) {
		t.Fatalf("pixel 0 = %+v", got)
	}
	if got := img.At(1, 0); got.A != 128 || got.B != 255 {
		t.Fatalf("pixel 1 = %+v", got)
	}
	if got := img.At(5, 5); got != Transparent {
		t.Fatalf("out-of-range pixel = %+v", got)
	}

	pix := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9}
	copied := NewImageFromRGBA(1, 1, pix)
	pix[0] = 99
	if got := copied.At(0, 0); got != (Color{R: 1, G: 2, B: 3, A: 4}) {
		t.Fatalf("copied pixel = %+v", got)
	}
	if NewImageFromRGBA(2, 2, []byte{1, 2, 3}) != nil {
		t.Fatal("short pixel buffer was accepted")
	}
	if NewImageFromRGBA(0, 5, nil) != nil {
		t.Fatal("zero width was accepted")
	}
}

func TestImageRevisionTracksPixelChanges(t *testing.T) {
	img := NewImage(2, 2)
	initial := img.Revision()
	img.Set(0, 0, img.At(0, 0))
	if img.Revision() != initial {
		t.Fatal("unchanged pixel advanced revision")
	}
	img.Set(0, 0, RGB(255, 0, 0))
	if img.Revision() == initial {
		t.Fatal("changed pixel did not advance revision")
	}
}

func TestImageViewScaleFit(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 100, 100, nil)
	img := NewImage(10, 5)
	view := NewImageView(ctx, img)
	view.SetSize(100, 100)
	host.SetContentView(view)

	c := &fakeCanvas{}
	host.Paint(c)
	var imageCall *drawCall
	for i := range c.calls {
		if c.calls[i].op == "image" {
			imageCall = &c.calls[i]
			break
		}
	}
	if imageCall == nil {
		t.Fatal("ImageView did not draw the image")
	}
	if !near(imageCall.rect.Left, 0) || !near(imageCall.rect.Top, 25) ||
		!near(imageCall.rect.Right, 100) || !near(imageCall.rect.Bottom, 75) {
		t.Fatalf("fit rect = %+v", imageCall.rect)
	}

	view.SetScaleType(ImageScaleStretch)
	c = &fakeCanvas{}
	host.Paint(c)
	imageCall = nil
	for i := range c.calls {
		if c.calls[i].op == "image" {
			imageCall = &c.calls[i]
			break
		}
	}
	if imageCall == nil || imageCall.rect != (Rect{Right: 100, Bottom: 100}) {
		t.Fatalf("stretch rect = %+v", imageCall)
	}
}

func TestDrawableResourcesAndXML(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	res, err := LoadResources(fstest.MapFS{
		"drawable/logo.png": &fstest.MapFile{Data: buf.Bytes()},
		"layout/image.xml": &fstest.MapFile{Data: []byte(
			`<LinearLayout><ImageView id="@+id/logo" src="@drawable/logo" scaleType="stretch" layout_width="20" layout_height="10" /></LinearLayout>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, ok := res.Image("logo")
	if !ok || loaded.Width != 2 || loaded.Height != 1 {
		t.Fatalf("drawable = %+v, %v", loaded, ok)
	}
	if got := loaded.At(0, 0); got.R != 255 || got.G != 0 || got.B != 0 || got.A != 255 {
		t.Fatalf("red pixel = %+v", got)
	}
	if got := loaded.At(1, 0); got.B != 255 || got.R != 0 {
		t.Fatalf("blue pixel = %+v", got)
	}
	if names := res.ImageNames(); len(names) != 1 || names[0] != "logo" {
		t.Fatalf("image names = %v", names)
	}

	ctx := &testContext{res: res}
	root, err := res.Inflate(ctx, "image")
	if err != nil {
		t.Fatal(err)
	}
	view, ok := FindWidget[ImageView](root, ID("logo"))
	if !ok || view.Image() != loaded || view.ScaleType() != ImageScaleStretch {
		t.Fatalf("ImageView = %+v, %v", view, ok)
	}
	if view.SetImageResource("missing") {
		t.Fatal("missing drawable was reported as loaded")
	}
	if !view.SetImageResource("logo") {
		t.Fatal("drawable was not loaded by name")
	}
}

func TestImageViewXMLRejectsBadSource(t *testing.T) {
	res, err := LoadResources(fstest.MapFS{
		"layout/bad.xml": &fstest.MapFile{Data: []byte(`<ImageView src="logo" />`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := res.Inflate(&testContext{res: res}, "bad"); err == nil {
		t.Fatal("expected an invalid src error")
	}
}

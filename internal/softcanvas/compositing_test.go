package softcanvas

import (
	"context"
	"testing"

	"github.com/chuccp/go-view/view"
)

func canvasPixel(c *Canvas, x, y int) view.Color {
	snap := c.Snapshot()
	off := snap.PixOffset(x, y)
	return view.Color{
		R: snap.Pix[off], G: snap.Pix[off+1],
		B: snap.Pix[off+2], A: snap.Pix[off+3],
	}
}

func TestLayerBlendModeUsesMultiplyFormula(t *testing.T) {
	ctx := goldenContext{Context: context.Background()}
	host := view.NewViewHost(ctx, 60, 40, nil)
	root := view.NewFrameLayout(ctx)
	root.SetBackgroundColor(view.RGB(200, 200, 200))
	root.SetSize(60, 40)
	child := view.NewView(ctx)
	child.SetBackgroundColor(view.RGB(255, 0, 0))
	child.SetSize(40, 20)
	child.SetBlendMode(view.BlendMultiply)
	root.AddView(child)
	host.SetContentView(root)
	canvas := New(60, 40)
	host.Paint(canvas)
	got := canvasPixel(canvas, 20, 10)
	if got.R != 200 || got.G != 0 || got.B != 0 || got.A != 255 {
		t.Fatalf("multiply blend pixel = %+v, want {200 0 0 255}", got)
	}
	scene := host.LastFrameScene()
	if scene == nil || !scene.RequiredCapabilities().BlendModes {
		t.Fatalf("blend capability not required: %+v", scene)
	}
	if !scene.UnsupportedCapabilities().Empty() {
		t.Fatalf("softcanvas reported unsupported blend: %+v", scene.UnsupportedCapabilities())
	}
}

func TestPathAndLuminanceMasksControlLayerPixels(t *testing.T) {
	ctx := goldenContext{Context: context.Background()}
	host := view.NewViewHost(ctx, 40, 40, nil)
	root := view.NewFrameLayout(ctx)
	root.SetBackgroundColor(view.RGB(255, 255, 255))
	root.SetSize(40, 40)
	child := view.NewView(ctx)
	child.SetBackgroundColor(view.RGB(0, 255, 0))
	child.SetSize(40, 40)
	triangle := view.NewPath().MoveTo(0, 0).LineTo(40, 0).LineTo(0, 40).Close()
	child.SetMask(&view.ViewMask{Path: triangle})
	root.AddView(child)
	host.SetContentView(root)
	canvas := New(40, 40)
	host.Paint(canvas)
	inside := canvasPixel(canvas, 5, 5)
	if inside.G != 255 || inside.R != 0 {
		t.Fatalf("inside path mask = %+v, want green", inside)
	}
	outside := canvasPixel(canvas, 35, 35)
	if outside.R != 255 || outside.G != 255 || outside.B != 255 {
		t.Fatalf("outside path mask = %+v, want white background", outside)
	}
	scene := host.LastFrameScene()
	if !scene.RequiredCapabilities().PathMasks || !scene.UnsupportedCapabilities().Empty() {
		t.Fatalf("path mask capability mismatch: required=%+v unsupported=%+v",
			scene.RequiredCapabilities(), scene.UnsupportedCapabilities())
	}

	// Luminance mask: left white reveals, right black hides.
	host2 := view.NewViewHost(ctx, 40, 20, nil)
	root2 := view.NewFrameLayout(ctx)
	root2.SetBackgroundColor(view.RGB(10, 20, 30))
	root2.SetSize(40, 20)
	child2 := view.NewView(ctx)
	child2.SetBackgroundColor(view.RGB(255, 0, 0))
	child2.SetSize(40, 20)
	lum := view.NewImage(2, 1)
	lum.Pix[0], lum.Pix[1], lum.Pix[2], lum.Pix[3] = 255, 255, 255, 255
	lum.Pix[4], lum.Pix[5], lum.Pix[6], lum.Pix[7] = 0, 0, 0, 255
	child2.SetMask(&view.ViewMask{Luminance: lum})
	root2.AddView(child2)
	host2.SetContentView(root2)
	canvas2 := New(40, 20)
	host2.Paint(canvas2)
	if got := canvasPixel(canvas2, 5, 10); got.R != 255 || got.G != 0 {
		t.Fatalf("luminance bright region = %+v, want red", got)
	}
	if got := canvasPixel(canvas2, 35, 10); got.R != 10 || got.B != 30 {
		t.Fatalf("luminance dark region = %+v, want background", got)
	}
	scene2 := host2.LastFrameScene()
	if !scene2.RequiredCapabilities().LuminanceMasks || !scene2.UnsupportedCapabilities().Empty() {
		t.Fatalf("luminance mask capability mismatch: required=%+v unsupported=%+v",
			scene2.RequiredCapabilities(), scene2.UnsupportedCapabilities())
	}
}

func TestCustomShaderControlledProgramAndTint(t *testing.T) {
	ctx := goldenContext{Context: context.Background()}
	host := view.NewViewHost(ctx, 30, 30, nil)
	root := view.NewFrameLayout(ctx)
	root.SetBackgroundColor(view.RGB(0, 0, 0))
	root.SetSize(30, 30)
	child := view.NewView(ctx)
	child.SetBackgroundColor(view.RGB(0, 0, 255))
	child.SetSize(20, 20)
	child.SetShader(&view.CustomShader{Operations: []view.ShaderOperation{
		{Kind: view.ShaderTint, Strength: 1, Color: view.RGB(255, 0, 0)},
	}})
	root.AddView(child)
	host.SetContentView(root)
	canvas := New(30, 30)
	host.Paint(canvas)
	got := canvasPixel(canvas, 10, 10)
	if got.R != 255 || got.B != 0 || got.A != 255 {
		t.Fatalf("tinted shader pixel = %+v, want red", got)
	}
	scene := host.LastFrameScene()
	if !scene.RequiredCapabilities().CustomShaders || !scene.UnsupportedCapabilities().Empty() {
		t.Fatalf("shader capability mismatch: required=%+v unsupported=%+v",
			scene.RequiredCapabilities(), scene.UnsupportedCapabilities())
	}
}

func TestMultipleBackdropLayersStayIsolated(t *testing.T) {
	ctx := goldenContext{Context: context.Background()}
	host := view.NewViewHost(ctx, 80, 80, nil)
	root := view.NewFrameLayout(ctx)
	root.SetBackgroundColor(view.RGB(255, 255, 255))
	root.SetSize(80, 80)
	for i := 0; i < 4; i++ {
		stripe := view.NewView(ctx)
		stripe.SetBackgroundColor(view.RGB(0, 0, 0))
		stripe.SetSize(float32(40), float32(10))
		stripe.SetTranslation(0, float32(i*20))
		root.AddView(stripe)
	}
	panel := view.NewView(ctx)
	panel.SetSize(40, 40)
	panel.SetRadius(10)
	panel.SetBackdropFilters(view.Filter{Blur: 2})
	root.AddView(panel)
	host.SetContentView(root)
	canvas := New(80, 80)
	host.Paint(canvas)
	outside := canvasPixel(canvas, 75, 75)
	if outside.R != 255 || outside.G != 255 || outside.B != 255 {
		t.Fatalf("backdrop filter leaked outside panel: %+v", outside)
	}
	single := canvas.Snapshot()

	panel2 := view.NewView(ctx)
	panel2.SetSize(24, 24)
	panel2.SetTranslation(28, 28)
	panel2.SetBackdropFilters(view.Filter{Blur: 5})
	root.AddView(panel2)
	host.Invalidate()
	host.Paint(canvas)
	combined := canvas.Snapshot()

	// Pixel in panel1 but outside panel2 must be unaffected by adding panel2.
	off1 := single.PixOffset(4, 20)
	off2 := combined.PixOffset(4, 20)
	if single.Pix[off1] != combined.Pix[off2] || single.Pix[off1+1] != combined.Pix[off2+1] ||
		single.Pix[off1+2] != combined.Pix[off2+2] || single.Pix[off1+3] != combined.Pix[off2+3] {
		t.Fatalf("second backdrop layer changed pixel outside its bounds: %v -> %v",
			single.Pix[off1:off1+4], combined.Pix[off2:off2+4])
	}
}

func TestProjectiveTransformRendersPerspectiveDifference(t *testing.T) {
	ctx := goldenContext{Context: context.Background()}
	render := func(perspective bool) *Canvas {
		host := view.NewViewHost(ctx, 80, 60, nil)
		root := view.NewFrameLayout(ctx)
		root.SetBackgroundColor(view.RGB(255, 255, 255))
		root.SetSize(80, 60)
		child := view.NewView(ctx)
		child.SetBackgroundColor(view.RGB(255, 0, 0))
		child.SetSize(40, 40)
		child.SetRotateY(35)
		if perspective {
			child.SetPerspective(80)
		}
		root.AddView(child)
		host.SetContentView(root)
		canvas := New(80, 60)
		host.Paint(canvas)
		if perspective {
			scene := host.LastFrameScene()
			if !scene.RequiredCapabilities().ProjectiveTransforms {
				t.Fatalf("perspective frame did not require projective transforms: %+v", scene.RequiredCapabilities())
			}
			if !scene.UnsupportedCapabilities().Empty() {
				t.Fatalf("softcanvas reported unsupported perspective: %+v", scene.UnsupportedCapabilities())
			}
		}
		return canvas
	}
	affine := render(false).Snapshot()
	projected := render(true).Snapshot()
	diff := 0
	for i := range affine.Pix {
		if affine.Pix[i] != projected.Pix[i] {
			diff++
		}
	}
	if diff == 0 {
		t.Fatal("perspective projection produced identical pixels to affine rotateY")
	}
}

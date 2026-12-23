package main

import (
	"math"

	goview "github.com/chuccp/go-view"
	"github.com/chuccp/go-view/examples/internal/drawutil"
	"github.com/chuccp/go-view/view"
)

// petWindow draws one bitmap on a fully transparent surface. Only pixels in
// the bitmap receive pointer input; the rest of the window lets clicks reach
// the desktop below.
type petWindow struct{}

func (w *petWindow) OnCreate(ctx *goview.Context, _ *goview.Bundle) {
	ctx.GetWindow().SetAlwaysOnTop(true)
	root := view.NewFrameLayout(ctx)
	pet := view.NewImageView(ctx, petImage())
	pet.SetScaleType(view.ImageScaleCenter)
	pet.SetWindowDrag(true) // press the body to drag the window
	root.AddView(pet, view.LayoutParams{
		Width:   220,
		Height:  220,
		Gravity: view.GravityCenter,
	})
	ctx.SetContentView(root)
}

// petImage builds a small RGBA sprite so the example needs no asset files.
func petImage() *view.Image {
	const size = 220
	img := view.NewImage(size, size)
	cx, cy := 110.0, 118.0
	const radius = 92.0
	for y := range size {
		for x := range size {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			coverage := radius + 0.5 - math.Hypot(dx, dy)
			if coverage <= 0 {
				continue
			}
			if coverage > 1 {
				coverage = 1
			}
			// Soft vertical gradient from warm orange to coral.
			t := (dy + radius) / (2 * radius)
			r := uint8(255 - 40*t)
			g := uint8(180 - 60*t)
			b := uint8(90 - 40*t)
			img.Set(x, y, view.RGBA(r, g, b, float32(coverage)))
		}
	}
	drawutil.BlendCircle(img, cx-32, cy-22, 14, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx+32, cy-22, 14, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx-30+4, cy-20, 7, view.RGB(40, 40, 50))
	drawutil.BlendCircle(img, cx+30+4, cy-20, 7, view.RGB(40, 40, 50))
	drawutil.BlendCircle(img, cx-30-1, cy-24, 2.5, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx+30-1, cy-24, 2.5, view.RGB(255, 255, 255))
	drawutil.BlendCircle(img, cx-46, cy+22, 10, view.RGBA(255, 120, 120, 0.55))
	drawutil.BlendCircle(img, cx+46, cy+22, 10, view.RGBA(255, 120, 120, 0.55))
	return img
}

// blendCircle composites an antialiased circle over the existing pixels. It
// keeps the body silhouette opaque while rounding the inner details.
func main() {
	err := goview.New(
		goview.WithTitle("go-view transparent window"),
		goview.WithSize(260, 260),
		goview.WithResizable(false),
		goview.WithTitleBar(goview.TitleBarFrameless),
		goview.WithTransparent(true),
		goview.WithRootWindow(func() goview.Window { return &petWindow{} }),
	).Run()
	if err != nil {
		panic(err)
	}
}

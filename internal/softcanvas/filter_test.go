package softcanvas

import (
	"context"
	"image/color"
	"testing"
	"time"

	"github.com/chuccp/go-view/view"
)

type filterViewContext struct {
	context.Context
}

func (filterViewContext) Theme() *view.Theme         { return view.LightTheme() }
func (filterViewContext) Density() float32           { return 1 }
func (filterViewContext) Resources() *view.Resources { return nil }
func (filterViewContext) IsUIThread() bool           { return true }
func (filterViewContext) Deadline() (time.Time, bool) {
	return time.Time{}, false
}

func TestContentFilterOnlyCompositesWithinFilterBounds(t *testing.T) {
	canvas := New(40, 20)
	canvas.DrawRect(
		view.Rect{Right: 40, Bottom: 20},
		view.Paint{Color: view.RGB(255, 255, 255)},
	)
	bounds := view.Rect{Left: 10, Top: 4, Right: 30, Bottom: 16}
	canvas.BeginFilter(bounds, []view.Filter{{Grayscale: 1}})
	canvas.DrawRect(
		view.Rect{Right: 40, Bottom: 20},
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	canvas.EndFilter()

	inside := canvas.Snapshot().RGBAAt(20, 10)
	if inside.R != inside.G || inside.G != inside.B || inside.R < 50 || inside.R > 60 {
		t.Fatalf("filtered interior = %+v, want neutral gray", inside)
	}
	outside := canvas.Snapshot().RGBAAt(5, 10)
	if outside.R != 255 || outside.G != 255 || outside.B != 255 {
		t.Fatalf("pixels outside the isolated result changed: %+v", outside)
	}
}

func TestBackdropFilterRespectsRoundedClip(t *testing.T) {
	canvas := New(30, 30)
	canvas.DrawRect(
		view.Rect{Right: 30, Bottom: 30},
		view.Paint{Color: view.RGB(220, 30, 20)},
	)
	bounds := view.Rect{Right: 30, Bottom: 30}
	canvas.ClipRoundRect(bounds, 15)
	canvas.BackdropFilter(bounds, []view.Filter{{Grayscale: 1}})

	center := canvas.Snapshot().RGBAAt(15, 15)
	if center.R != center.G || center.G != center.B {
		t.Fatalf("rounded interior was not filtered: %+v", center)
	}
	corner := canvas.Snapshot().RGBAAt(1, 1)
	if corner.R != 220 || corner.G != 30 || corner.B != 20 {
		t.Fatalf("pixels outside the rounded clip changed: %+v", corner)
	}
}

func TestBackdropBlurDoesNotWriteOutsideBounds(t *testing.T) {
	canvas := New(48, 24)
	canvas.DrawRect(
		view.Rect{Left: 0, Right: 24, Bottom: 24},
		view.Paint{Color: view.RGB(240, 20, 20)},
	)
	canvas.DrawRect(
		view.Rect{Left: 24, Right: 48, Bottom: 24},
		view.Paint{Color: view.RGB(20, 20, 240)},
	)
	bounds := view.Rect{Left: 16, Top: 4, Right: 32, Bottom: 20}
	canvas.BackdropFilter(bounds, []view.Filter{{Blur: 3}})

	snapshot := canvas.Snapshot()
	if got := snapshot.RGBAAt(15, 12); got.R != 240 || got.G != 20 || got.B != 20 {
		t.Fatalf("pixel immediately outside blur bounds changed: %+v", got)
	}
	if got := snapshot.RGBAAt(32, 12); got.R != 20 || got.G != 20 || got.B != 240 {
		t.Fatalf("right pixel immediately outside blur bounds changed: %+v", got)
	}
	left := snapshot.RGBAAt(17, 12)
	right := snapshot.RGBAAt(30, 12)
	if left.B <= 20 || right.R <= 20 || left.B >= 240 || right.R >= 240 {
		t.Fatalf("blur did not mix colors inside bounds: left=%+v right=%+v", left, right)
	}
}

func TestFilterColorOperationsRunInDeclarationOrder(t *testing.T) {
	canvas := New(8, 8)
	canvas.DrawRect(
		view.Rect{Right: 8, Bottom: 8},
		view.Paint{Color: view.RGB(200, 100, 50)},
	)
	canvas.BackdropFilter(
		view.Rect{Right: 8, Bottom: 8},
		[]view.Filter{
			{Grayscale: 1},
			{Brightness: 0.1},
		},
	)
	got := canvas.Snapshot().RGBAAt(4, 4)
	// Luma of (200, 100, 50) rounds to 118, then +0.1 gives 144.
	if got.R != 144 || got.G != 144 || got.B != 144 || got.A != 255 {
		t.Fatalf("ordered color filters produced %+v, want gray 144", got)
	}
}

func TestNestedContentFiltersComposeWithoutSharingBackground(t *testing.T) {
	canvas := New(24, 24)
	canvas.DrawRect(
		view.Rect{Right: 24, Bottom: 24},
		view.Paint{Color: view.RGB(30, 180, 60)},
	)
	outer := view.Rect{Left: 4, Top: 4, Right: 20, Bottom: 20}
	inner := view.Rect{Left: 8, Top: 8, Right: 16, Bottom: 16}
	canvas.BeginFilter(outer, []view.Filter{{Brightness: 0.1}})
	canvas.BeginFilter(inner, []view.Filter{{Grayscale: 1}})
	canvas.DrawRect(inner, view.Paint{Color: view.RGB(255, 0, 0)})
	canvas.EndFilter()
	canvas.EndFilter()

	got := canvas.Snapshot().RGBAAt(12, 12)
	if got.R != 80 || got.G != 80 || got.B != 80 {
		t.Fatalf("nested filtered pixel = %+v, want neutral gray 80", got)
	}
	background := canvas.Snapshot().RGBAAt(1, 1)
	if background != (color.RGBA{R: 30, G: 180, B: 60, A: 255}) {
		t.Fatalf("background was modified by nested content filters: %+v", background)
	}
}

func TestViewSceneBackdropFilterUsesRoundedTargetShape(t *testing.T) {
	ctx := filterViewContext{Context: context.Background()}
	host := view.NewViewHost(ctx, 80, 60, nil)
	root := view.NewFrameLayout(ctx)
	root.SetSize(80, 60)
	root.SetBackgroundColor(view.RGB(220, 30, 20))
	root.SetPositionArea(true)
	card := view.NewView(ctx)
	card.SetSize(30, 30)
	card.SetRadius(10)
	card.SetPositionMode(view.PositionIndependent)
	card.SetPositionOffsets(view.DIP(10), view.DIP(10), view.Length{}, view.Length{})
	card.SetBackdropFilters(view.Filter{Grayscale: 1})
	root.AddView(card)
	host.SetContentView(root)

	canvas := New(80, 60)
	host.Paint(canvas)
	snapshot := canvas.Snapshot()
	center := snapshot.RGBAAt(25, 25)
	if center.R != center.G || center.G != center.B {
		t.Fatalf("card center backdrop = %+v, want grayscale", center)
	}
	corner := snapshot.RGBAAt(11, 11)
	if corner.R != 220 || corner.G != 30 || corner.B != 20 {
		t.Fatalf("rounded corner leaked backdrop filter: %+v", corner)
	}
}

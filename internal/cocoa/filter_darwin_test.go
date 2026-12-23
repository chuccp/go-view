//go:build darwin

package cocoa

import (
	"testing"

	"github.com/chuccp/go-view/view"
)

var (
	_ view.FilterCanvas         = (*OffscreenFrame)(nil)
	_ view.BackdropFilterCanvas = (*OffscreenFrame)(nil)
)

func TestOffscreenContentFilterIsolatesAndComposites(t *testing.T) {
	frame, err := NewOffscreenFrame(40, 20)
	if err != nil {
		t.Fatal(err)
	}
	defer frame.Close()
	frame.DrawRect(
		view.Rect{Right: 40, Bottom: 20},
		view.Paint{Color: view.RGB(255, 255, 255)},
	)
	bounds := view.Rect{Left: 10, Top: 4, Right: 30, Bottom: 16}
	frame.BeginFilter(bounds, []view.Filter{{Grayscale: 1}})
	frame.DrawRect(
		view.Rect{Right: 40, Bottom: 20},
		view.Paint{Color: view.RGB(255, 0, 0)},
	)
	frame.EndFilter()

	snapshot := frame.Snapshot()
	inside := snapshotPixel(snapshot, 20, 10)
	if inside.R != inside.G || inside.G != inside.B || inside.R < 50 || inside.R > 60 {
		t.Fatalf("filtered interior = %+v, want neutral gray", inside)
	}
	outside := snapshotPixel(snapshot, 5, 10)
	if outside.R != 255 || outside.G != 255 || outside.B != 255 {
		t.Fatalf("pixels outside filter bounds changed: %+v", outside)
	}
}

func TestOffscreenBackdropFilterRespectsRoundedClip(t *testing.T) {
	frame, err := NewOffscreenFrame(30, 30)
	if err != nil {
		t.Fatal(err)
	}
	defer frame.Close()
	frame.DrawRect(
		view.Rect{Right: 30, Bottom: 30},
		view.Paint{Color: view.RGB(220, 30, 20)},
	)
	bounds := view.Rect{Right: 30, Bottom: 30}
	frame.ClipRoundRect(bounds, 15)
	frame.BackdropFilter(bounds, []view.Filter{{Grayscale: 1}})

	snapshot := frame.Snapshot()
	center := snapshotPixel(snapshot, 15, 15)
	if center.R != center.G || center.G != center.B {
		t.Fatalf("rounded interior was not filtered: %+v", center)
	}
	corner := snapshotPixel(snapshot, 1, 1)
	if corner.R != 220 || corner.G != 30 || corner.B != 20 {
		t.Fatalf("rounded corner changed: %+v", corner)
	}
}

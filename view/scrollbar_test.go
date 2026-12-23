package view

import "testing"

func TestScrollbarThumbTracksPointerOneToOne(t *testing.T) {
	scrollbar := NewScrollbar(ScrollbarOptions{
		Visible:     true,
		Interactive: true,
		Width:       8,
	})
	scrollbar.axis = AxisVertical
	bounds := Rect{Right: 20, Bottom: 100}
	track := scrollbar.trackRect(bounds, AxisVertical)
	thumbExtent := scrollbar.thumbExtent(track.Height(), 200, 1000)
	available := track.Height() - thumbExtent
	start := track.Top + 5

	offset, handled := scrollbar.HandlePointer(&Event{
		Type:    EventMouseDown,
		OffsetX: track.Left + 3,
		OffsetY: start,
	}, bounds, 0, 200, 1000)
	if !handled || !near(offset, 0) {
		t.Fatalf("press offset=%f handled=%v", offset, handled)
	}

	const pointerMove = 20
	offset, handled = scrollbar.HandlePointer(&Event{
		Type:    EventMouseMove,
		OffsetX: track.Left + 3,
		OffsetY: start + pointerMove,
	}, bounds, offset, 200, 1000)
	want := pointerMove / available * 800
	if !handled || !near(offset, want) {
		t.Fatalf("drag offset=%f want=%f available=%f", offset, want, available)
	}
}

package view

import "testing"

func TestViewInvalidateTracksDirtyRegion(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 300, 200)
	column := NewLinearLayout(ctx, Vertical)
	first := NewTextView(ctx, "first")
	first.SetSize(100, 20)
	second := NewTextView(ctx, "second")
	second.SetSize(80, 24)
	column.AddView(first)
	column.AddView(second)
	root.SetContent(column)
	root.Process()

	second.Invalidate()
	root.processDirtyViews()
	dirty, ok := root.dirtyBounds()
	if !ok {
		t.Fatal("Invalidate did not record a dirty region")
	}
	want := second.absoluteBounds().Inflate(2)
	want.Left = clampFloat(want.Left, 0, 300)
	want.Right = clampFloat(want.Right, 0, 300)
	want.Top = clampFloat(want.Top, 0, 200)
	want.Bottom = clampFloat(want.Bottom, 0, 200)
	if !near(dirty.Left, want.Left) || !near(dirty.Top, want.Top) ||
		!near(dirty.Right, want.Right) || !near(dirty.Bottom, want.Bottom) {
		t.Fatalf("dirty = %+v, want %+v", dirty, want)
	}

	canvas.calls = nil
	canvas.partial = true
	root.Process()
	if len(canvas.calls) == 0 || canvas.calls[0].op != "clip" {
		t.Fatalf("first paint call = %+v, want dirty clip", canvas.calls)
	}
	if got := canvas.calls[0].rect; !near(got.Left, dirty.Left) || !near(got.Top, dirty.Top) ||
		!near(got.Right, dirty.Right) || !near(got.Bottom, dirty.Bottom) {
		t.Fatalf("clip = %+v, want %+v", got, dirty)
	}
}

func TestLayoutInvalidationUsesPartialDamage(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	column := NewLinearLayout(ctx, Vertical)
	view := NewTextView(ctx, "layout")
	view.SetWidth(80)
	column.AddView(view)
	root.SetContent(column)
	root.Process()

	view.SetWidth(120)
	canvas.calls = nil
	canvas.partial = true
	root.Process()
	if len(canvas.calls) == 0 || canvas.calls[0].op != "clip" {
		t.Fatalf("partial paint missing clip: %+v", canvas.calls)
	}
	if telemetry := root.frameTelemetry; telemetry.FullRedraw || telemetry.DamageRatio >= 1 {
		t.Fatalf("layout telemetry = %+v", telemetry)
	}
}

func TestVisibilityNoLayoutOnlyRequestsRepaint(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	page := NewTextView(ctx, "tab")
	page.Fill()
	root.SetContent(page)
	root.Process()

	page.SetVisibilityNoLayout(Invisible)
	kind := root.queue.Take()
	if kind&RefreshLayout != 0 {
		t.Fatal("no-layout visibility change requested layout")
	}
	if kind&RefreshDraw == 0 {
		t.Fatal("no-layout visibility change did not request repaint")
	}
}

func TestTextNoLayoutOnlyRequestsRepaint(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 30)
	text := NewTextView(ctx, "first")
	text.Fill()
	root.SetContent(text)
	root.Process()

	text.SetTextNoLayout("streaming update")
	kind := root.queue.Take()
	if kind&RefreshLayout != 0 {
		t.Fatal("no-layout text update requested layout")
	}
	if kind&RefreshDraw == 0 {
		t.Fatal("no-layout text update did not request repaint")
	}
}

type dirtyCaptureCanvas struct {
	*fakeCanvas
	seen    int
	rect    Rect
	partial bool
}

type dirtyRegionCaptureCanvas struct {
	*fakeCanvas
	seen    int
	rects   []Rect
	partial bool
}

func (c *dirtyRegionCaptureCanvas) SetDirtyRegions(rects []Rect, partial bool) {
	c.seen++
	c.rects = append(c.rects[:0], rects...)
	c.partial = partial
}

func (c *dirtyCaptureCanvas) SetDirtyRect(rect Rect, partial bool) {
	c.seen++
	c.rect = rect
	c.partial = partial
}

func TestDirtyRectCanvasReceivesPaintBounds(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	view := NewTextView(ctx, "dirty")
	view.SetSize(80, 24)
	root.SetContent(view)
	root.Process()

	view.Invalidate()
	root.processDirtyViews()
	dirty, ok := root.dirtyBounds()
	if !ok {
		t.Fatal("Invalidate did not record a dirty region")
	}
	capture := &dirtyCaptureCanvas{fakeCanvas: &fakeCanvas{partial: true}}
	root.canvas = capture
	root.Process()
	if capture.seen != 1 || !capture.partial {
		t.Fatalf("dirty callback = %d partial=%v", capture.seen, capture.partial)
	}
	if capture.rect != dirty {
		t.Fatalf("dirty rect = %+v, want %+v", capture.rect, dirty)
	}
}

func TestDirtyRegionCanvasReceivesSeparateRegions(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 300, 200)
	column := NewLinearLayout(ctx, Vertical)
	first := NewTextView(ctx, "first")
	first.SetSize(80, 20)
	second := NewTextView(ctx, "second")
	second.SetSize(100, 20)
	spacer := NewView(ctx)
	spacer.SetSize(1, 100)
	column.AddView(first)
	column.AddView(spacer)
	column.AddView(second)
	root.SetContent(column)
	root.Process()

	first.Invalidate()
	second.Invalidate()
	root.processDirtyViews()
	regions, partial := root.takeDirtyRects()
	if !partial || len(regions) != 2 {
		t.Fatalf("dirty regions = %+v partial=%v", regions, partial)
	}

	first.Invalidate()
	second.Invalidate()
	root.processDirtyViews()
	capture := &dirtyRegionCaptureCanvas{fakeCanvas: &fakeCanvas{partial: true}}
	root.canvas = capture
	root.Process()
	if capture.seen != 1 || !capture.partial || len(capture.rects) != 2 {
		t.Fatalf("region callback=%d partial=%v rects=%+v", capture.seen, capture.partial, capture.rects)
	}
}

func TestAppendDirtyRegionKeepsDistantRectsAndCapsCount(t *testing.T) {
	rects := appendDirtyRegion(nil, Rect{Right: 10, Bottom: 10}, 2)
	rects = appendDirtyRegion(rects, Rect{Left: 100, Right: 110, Bottom: 10}, 2)
	rects = appendDirtyRegion(rects, Rect{Left: 200, Right: 210, Bottom: 10}, 2)
	if len(rects) != 2 {
		t.Fatalf("dirty region cap = %d, want 2 (%+v)", len(rects), rects)
	}
	rects = appendDirtyRegion(rects, Rect{Left: 5, Top: 5, Right: 20, Bottom: 20}, 2)
	if len(rects) == 0 || rects[0].Left != 0 || rects[0].Bottom < 20 {
		t.Fatalf("overlapping dirty regions were not merged: %+v", rects)
	}
}

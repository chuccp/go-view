package view

import "testing"

func TestRefreshQueueCoalesces(t *testing.T) {
	wakes := 0
	q := NewRefreshQueue(func() { wakes++ })
	q.RequestLayout()
	q.Invalidate()
	q.RequestLayout()

	if got := q.Pending(); got != RefreshLayout|RefreshDraw {
		t.Fatalf("pending = %v, want layout|draw", got)
	}
	if wakes != 1 {
		t.Fatalf("wakes = %d, want 1", wakes)
	}
	if got := q.Take(); got != RefreshLayout|RefreshDraw {
		t.Fatalf("take = %v", got)
	}
	if q.Pending() != 0 {
		t.Fatalf("pending after take = %v", q.Pending())
	}
	q.Invalidate()
	if wakes != 2 {
		t.Fatalf("wakes = %d, want 2", wakes)
	}
}

func TestRootProcessDrainsQueue(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	label := NewTextView(ctx, "a")
	root.SetContent(label)
	if root.queue.Pending()&RefreshLayout == 0 {
		t.Fatal("SetContent did not enqueue layout")
	}
	root.Process()
	if root.queue.Pending() != 0 {
		t.Fatalf("pending = %v", root.queue.Pending())
	}
	oldWidth, oldHeight := label.measuredW, label.measuredH

	label.SetText("b")
	if got := root.queue.Pending(); got != RefreshLayout|RefreshDraw {
		t.Fatalf("SetText pending = %v", got)
	}
	if label.GetText() != "b" {
		t.Fatalf("SetText did not update View state = %q", label.GetText())
	}
	if label.measuredW != oldWidth || label.measuredH != oldHeight {
		t.Fatal("SetText changed measured UI before frame")
	}
	root.Process()
	if label.GetText() != "b" {
		t.Fatalf("frame text state = %q", label.GetText())
	}
	if root.queue.Pending() != 0 {
		t.Fatalf("pending after process = %v", root.queue.Pending())
	}
}

type deferredRedrawContent struct {
	draws     int
	redirty   bool
	redirtied bool
}

func (d *deferredRedrawContent) MeasureContent(*View, Canvas, float32, MeasureSpec) Size {
	return Size{Width: 20, Height: 20}
}

func (d *deferredRedrawContent) DrawContent(v *View, c Canvas, bounds Rect) {
	d.draws++
	c.DrawRect(bounds, Paint{Color: RGB(20, 40, 60)})
	if d.redirty && !d.redirtied {
		d.redirtied = true
		v.Invalidate()
	}
}

func TestRootProcessDefersDirtyGeneratedDuringPaint(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 100, 100)
	content := &deferredRedrawContent{redirty: true}
	v := NewCustomView(ctx, content)
	root.SetContent(v)

	root.Process()
	if content.draws != 1 {
		t.Fatalf("first process draws = %d, want 1", content.draws)
	}
	if root.queue.Pending()&RefreshDraw == 0 {
		t.Fatal("paint-generated invalidation was not deferred")
	}

	root.Process()
	if content.draws != 2 {
		t.Fatalf("second process draws = %d, want 2", content.draws)
	}
	if root.queue.Pending() != 0 {
		t.Fatalf("pending after second process = %v", root.queue.Pending())
	}
}

func TestRootResizeUsesLatestPendingSizeOnNextFrame(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 100, 80)
	content := NewFrameLayout(ctx)
	root.SetContent(content)
	root.Process()

	root.Resize(180, 120)
	root.Resize(320, 200)
	if root.width != 100 || root.height != 80 {
		t.Fatalf("resize changed committed size before frame: %.0fx%.0f", root.width, root.height)
	}
	if !root.resizePending || root.pendingWidth != 320 || root.pendingHeight != 200 {
		t.Fatalf("pending resize = %.0fx%.0f pending=%v",
			root.pendingWidth, root.pendingHeight, root.resizePending)
	}

	root.Process()
	if root.width != 320 || root.height != 200 || root.resizePending {
		t.Fatalf("committed resize = %.0fx%.0f pending=%v",
			root.width, root.height, root.resizePending)
	}
}

type attachProbe struct {
	attached int
	detached int
}

func (p *attachProbe) OnAttachedToWindow(v *View)   { p.attached++ }
func (p *attachProbe) OnDetachedFromWindow(v *View) { p.detached++ }

func TestAttachDetach(t *testing.T) {
	ctx := &testContext{}
	root, _ := newTestRoot(ctx, 200, 100)
	probe := &attachProbe{}
	view := NewCustomView(ctx, probe)
	frame := NewFrameLayout(ctx)
	root.SetContent(frame)
	frame.AddView(view)
	if probe.attached != 1 {
		t.Fatalf("attached = %d, want 1", probe.attached)
	}
	frame.RemoveView(view)
	if probe.detached != 1 {
		t.Fatalf("detached = %d, want 1", probe.detached)
	}
}

type testBar struct {
	drawn bool
}

func (b *testBar) MeasureContent(v *View, c Canvas, width, height MeasureSpec) Size {
	return Size{Width: 100, Height: 10}
}

func (b *testBar) DrawContent(v *View, c Canvas, bounds Rect) {
	b.drawn = true
	c.DrawRect(bounds, Paint{Color: RGB(10, 20, 30)})
}

func TestCustomView(t *testing.T) {
	ctx := &testContext{}
	root, canvas := newTestRoot(ctx, 200, 100)
	bar := &testBar{}
	view := NewCustomView(ctx, bar)
	frame := NewFrameLayout(ctx)
	frame.AddView(view)
	root.SetContent(frame)
	root.Process()

	if !near(view.GetWidth(), 100) || !near(view.GetHeight(), 10) {
		t.Fatalf("size = %v x %v", view.GetWidth(), view.GetHeight())
	}
	if !bar.drawn {
		t.Fatal("custom DrawContent was not called")
	}
	found := false
	for _, call := range canvas.calls {
		if call.op == "rect" && near(call.rect.Width(), 100) {
			found = true
		}
	}
	if !found {
		t.Fatal("custom draw command missing")
	}
}

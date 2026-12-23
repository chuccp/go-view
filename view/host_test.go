package view

import (
	"testing"
	"time"
)

// slowTestCanvas makes paint phases long enough to be visible to coarse OS
// clocks, so timing assertions do not depend on the host timer resolution.
type slowTestCanvas struct {
	*fakeCanvas
}

func (c slowTestCanvas) MeasureText(s string, p Paint) Size {
	time.Sleep(2 * time.Millisecond)
	return c.fakeCanvas.MeasureText(s, p)
}

func (c slowTestCanvas) DrawText(s string, x, y float32, p Paint) {
	time.Sleep(2 * time.Millisecond)
	c.fakeCanvas.DrawText(s, x, y, p)
}

func TestViewHostNeedsPaintTracksRefreshGeneration(t *testing.T) {
	ctx := &testContext{}
	host := NewViewHost(ctx, 200, 100, nil)
	if !host.NeedsPaint() {
		t.Fatal("new host should need its first paint")
	}
	host.Paint(&fakeCanvas{})
	if host.NeedsPaint() {
		t.Fatal("host still needs paint after a successful paint")
	}
	host.Invalidate()
	if !host.NeedsPaint() {
		t.Fatal("invalidate did not mark the host dirty")
	}
	host.Paint(&fakeCanvas{})
	if host.NeedsPaint() {
		t.Fatal("host still needs paint after draining invalidation")
	}
	host.SetContentView(NewTextView(ctx, "timing"))
	host.Paint(slowTestCanvas{&fakeCanvas{}})
	timing := host.LastPaintTiming()
	if timing.Total <= 0 || timing.Draw <= 0 || timing.Layout < 0 {
		t.Fatalf("paint timing = %+v", timing)
	}
	host.ClearTextMeasureCache()
	host.Content().RequestLayout()
	host.Paint(slowTestCanvas{&fakeCanvas{}})
	timing = host.LastPaintTiming()
	if timing.Layout <= 0 || timing.Total < timing.Layout+timing.Draw {
		t.Fatalf("layout timing = %+v", timing)
	}
}

func TestViewHostAdvancesStateDrivenDisplayFrames(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{}}
	host := NewViewHost(ctx, 100, 40, nil)
	progress := NewProgressBar(ctx).SetIndeterminate(true)
	host.SetContentView(progress)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	if !host.NeedsFrame() {
		t.Fatal("indeterminate progress did not request frames")
	}
	host.RunFrame()
	clock.Advance(16 * time.Millisecond)
	if !host.RunFrame() {
		t.Fatal("display frame did not advance animation state")
	}
	if progress.phase <= 0 {
		t.Fatal("indeterminate progress phase did not advance")
	}
	progress.SetIndeterminate(false)
	if host.NeedsFrame() {
		t.Fatal("stopped animation still requests frames")
	}
}

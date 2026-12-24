package view

import (
	"testing"
	"time"
)

func TestIndeterminateProgressResumesWhenAncestorBecomesVisible(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{}}
	host := NewViewHost(ctx, 100, 40, nil)
	overlay := NewFrameLayout(ctx)
	progress := NewProgressBar(ctx).SetIndeterminate(true)
	overlay.AddView(progress, LayoutParams{Width: 100, Height: 4})
	overlay.SetVisibility(Gone)
	host.SetContentView(overlay)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	host.Paint(&fakeCanvas{})

	if host.NeedsFrame() {
		t.Fatal("hidden progress parent should not request animation frames")
	}
	overlay.SetVisibility(Visible)
	host.Paint(&fakeCanvas{})
	if !host.NeedsFrame() {
		t.Fatal("showing an ancestor did not resume the indeterminate progress animation")
	}
	host.RunFrame() // Establishes the animation clock timestamp.
	clock.Advance(16 * time.Millisecond)
	if !host.RunFrame() {
		t.Fatal("visible nested progress did not run an animation frame")
	}
	if progress.phase <= 0 {
		t.Fatal("nested progress phase did not advance after its ancestor became visible")
	}

	phase := progress.phase
	overlay.SetVisibility(Gone)
	host.Paint(&fakeCanvas{})
	if host.NeedsFrame() {
		t.Fatal("hiding the ancestor left the nested progress animation running")
	}
	clock.Advance(16 * time.Millisecond)
	host.RunFrame()
	if progress.phase != phase {
		t.Fatal("nested progress advanced while its ancestor was hidden")
	}

	overlay.SetVisibility(Visible)
	host.Paint(&fakeCanvas{})
	if !host.NeedsFrame() {
		t.Fatal("showing the ancestor again did not resume the nested progress animation")
	}
	host.RunFrame()
	clock.Advance(16 * time.Millisecond)
	if !host.RunFrame() || progress.phase == phase {
		t.Fatal("nested progress did not resume advancing after being shown again")
	}
}

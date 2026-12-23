package view

import (
	"testing"
	"time"
)

func TestAnimateFramesAdvancesWithHost(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 100, 40, nil)
	target := NewView(ctx)
	host.SetContentView(target)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)

	var values []float32
	done := false
	AnimateFrames(target, 100*time.Millisecond, func(value float32) {
		values = append(values, value)
	}, func() {
		done = true
	})
	if ctx.requests != 1 || !host.NeedsFrame() {
		t.Fatalf("frames=%d needsFrame=%v", ctx.requests, host.NeedsFrame())
	}
	host.RunFrame()
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()
	if len(values) == 0 || values[len(values)-1] <= 0 || values[len(values)-1] >= 1 {
		t.Fatalf("mid values = %v", values)
	}
	clock.Advance(100 * time.Millisecond)
	host.RunFrame()
	if !done || len(values) == 0 || values[len(values)-1] != 1 {
		t.Fatalf("done=%v values=%v", done, values)
	}
	if host.NeedsFrame() {
		t.Fatal("completed animation still requests frames")
	}
}

func TestAnimateFramesFinishesWithoutFrameRequester(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 100, 40, nil)
	target := NewView(ctx)
	var progress float32
	AnimateFrames(target, time.Second, func(value float32) {
		progress = value
	})
	host.SetContentView(target)
	if progress != 1 {
		t.Fatalf("fallback progress = %v, want final state", progress)
	}
}

package view

import (
	"testing"
	"time"
)

type animationProbe struct {
	frames []FrameTime
	keep   func(*View, FrameTime) bool
	finish func(AnimationFinishReason)
}

func (p *animationProbe) AdvanceFrame(v *View, frame FrameTime) bool {
	p.frames = append(p.frames, frame)
	if p.keep != nil {
		return p.keep(v, frame)
	}
	return len(p.frames) < 3
}

func (p *animationProbe) FinishFrameAnimation(_ *View, reason AnimationFinishReason) {
	if p.finish != nil {
		p.finish(reason)
	}
}

func runFrame(t *testing.T, host *ViewHost) {
	t.Helper()
	if !host.NeedsFrame() {
		t.Fatal("no display frame requested")
	}
	host.RunFrame()
}

func TestFrameAnimatorsShareOneWindowCallback(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	clock := NewManualAnimationClock()
	host := NewViewHost(ctx, 200, 100, nil)
	host.SetAnimationClock(clock)
	root := NewFrameLayout(ctx)
	firstProbe := &animationProbe{}
	secondProbe := &animationProbe{}
	first := NewCustomView(ctx, firstProbe)
	second := NewCustomView(ctx, secondProbe)
	root.AddView(first)
	root.AddView(second)
	host.SetContentView(root)

	if !first.StartAnimation() || !second.StartAnimation() {
		t.Fatal("animations did not start")
	}
	if !host.NeedsFrame() {
		t.Fatal("animations did not request a display frame")
	}
	runFrame(t, host)
	clock.Advance(50 * time.Millisecond)
	runFrame(t, host)
	clock.Advance(50 * time.Millisecond)
	runFrame(t, host)

	for name, frames := range map[string][]FrameTime{
		"first":  firstProbe.frames,
		"second": secondProbe.frames,
	} {
		if len(frames) != 3 {
			t.Fatalf("%s frames = %d, want 3", name, len(frames))
		}
		wantDelta := []time.Duration{0, 50 * time.Millisecond, 50 * time.Millisecond}
		wantElapsed := []time.Duration{0, 50 * time.Millisecond, 100 * time.Millisecond}
		for i := range frames {
			if frames[i].Delta != wantDelta[i] || frames[i].Elapsed != wantElapsed[i] {
				t.Fatalf("%s frame %d = %+v, want delta=%v elapsed=%v",
					name, i, frames[i], wantDelta[i], wantElapsed[i])
			}
		}
	}
	if host.NeedsFrame() || first.IsAnimating() || second.IsAnimating() {
		t.Fatal("completed animations still requested frames")
	}
}

func TestAnimationPausesWhenWindowHiddenAndResumesWithZeroDelta(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	clock := NewManualAnimationClock()
	host := NewViewHost(ctx, 100, 100, nil)
	host.SetAnimationClock(clock)
	root := NewFrameLayout(ctx)
	probe := &animationProbe{keep: func(*View, FrameTime) bool { return true }}
	v := NewCustomView(ctx, probe)
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	if !v.StartAnimation() {
		t.Fatal("animation did not start")
	}
	runFrame(t, host)
	if len(probe.frames) != 1 || !host.NeedsFrame() {
		t.Fatal("first frame did not schedule the next")
	}

	host.NotifyWindowVisibility(false)
	clock.Advance(time.Second)
	host.RunFrame()
	if len(probe.frames) != 1 {
		t.Fatalf("paused animation advanced to %d frames", len(probe.frames))
	}
	if host.NeedsFrame() {
		t.Fatal("paused animation requested another frame")
	}

	host.NotifyWindowVisibility(true)
	if !host.NeedsFrame() {
		t.Fatal("resumed animation did not request a frame")
	}
	clock.Advance(25 * time.Millisecond)
	runFrame(t, host)
	if len(probe.frames) != 2 {
		t.Fatalf("resumed animation frames = %d", len(probe.frames))
	}
	if got := probe.frames[1]; got.Delta != 0 || got.Elapsed != 0 {
		t.Fatalf("first resumed frame = %+v, want zero delta/elapsed", got)
	}
}

func TestAnimationRestartInsideAdvanceUsesNewToken(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 100, 100, nil)
	root := NewFrameLayout(ctx)
	restarted := false
	probe := &animationProbe{keep: func(v *View, _ FrameTime) bool {
		if !restarted {
			restarted = true
			v.StopAnimation()
			if !v.StartAnimation() {
				t.Fatal("restart failed")
			}
		}
		return true
	}}
	v := NewCustomView(ctx, probe)
	root.AddView(v)
	host.SetContentView(root)
	if !v.StartAnimation() {
		t.Fatal("initial start failed")
	}
	runFrame(t, host)
	if !restarted || !v.IsAnimating() || !host.NeedsFrame() {
		t.Fatalf("restart state animating=%v needsFrame=%v", v.IsAnimating(), host.NeedsFrame())
	}
}

func TestDisabledAndUnsupportedFramesUseFinisher(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 100, 100, nil)
	root := NewFrameLayout(ctx)
	var reason AnimationFinishReason
	probe := &animationProbe{
		keep: func(*View, FrameTime) bool { return true },
		finish: func(got AnimationFinishReason) {
			reason = got
		},
	}
	v := NewCustomView(ctx, probe)
	root.AddView(v)
	host.SetContentView(root)
	if !v.StartAnimation() {
		t.Fatal("animation did not start")
	}
	v.SetEnabled(false)
	host.Paint(&fakeCanvas{})
	if reason != AnimationFinishDisabled || v.IsAnimating() {
		t.Fatalf("disabled finish reason=%v animating=%v", reason, v.IsAnimating())
	}

	plain := &testContext{theme: LightTheme()}
	plainHost := NewViewHost(plain, 100, 100, nil)
	plainRoot := NewFrameLayout(plain)
	var unsupported AnimationFinishReason
	plainProbe := &animationProbe{
		finish: func(got AnimationFinishReason) {
			unsupported = got
		},
	}
	plainView := NewCustomView(plain, plainProbe)
	plainRoot.AddView(plainView)
	plainHost.SetContentView(plainRoot)
	if !plainView.StartAnimation() {
		t.Fatal("unsupported animation did not accept start")
	}
	if unsupported != AnimationFinishUnsupportedFrames || plainView.IsAnimating() {
		t.Fatalf("unsupported reason=%v animating=%v", unsupported, plainView.IsAnimating())
	}
}

func TestStartAnimationBeforeAttachBecomesPending(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 100, 100, nil)
	probe := &animationProbe{}
	v := NewCustomView(ctx, probe)
	if !v.StartAnimation() || !v.IsAnimating() {
		t.Fatal("detached StartAnimation did not enter pending")
	}
	root := NewFrameLayout(ctx)
	root.AddView(v)
	host.SetContentView(root)
	if !host.NeedsFrame() || !v.IsAnimating() {
		t.Fatalf("pending animation did not start on attach: needsFrame=%v animating=%v",
			host.NeedsFrame(), v.IsAnimating())
	}
}

func TestDisablingDetachedViewCancelsPendingAnimation(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 100, 100, nil)
	var reason AnimationFinishReason
	probe := &animationProbe{finish: func(got AnimationFinishReason) { reason = got }}
	v := NewCustomView(ctx, probe)
	if !v.StartAnimation() {
		t.Fatal("detached animation did not start")
	}
	v.SetEnabled(false)
	if !v.IsAnimating() {
		t.Fatal("detached state write changed animation before frame commit")
	}
	root := NewFrameLayout(ctx)
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	if reason != AnimationFinishDisabled || v.IsAnimating() || host.NeedsFrame() {
		t.Fatalf("attached disable: reason=%v animating=%v needsFrame=%v",
			reason, v.IsAnimating(), host.NeedsFrame())
	}
}

func TestInvisibleViewPausesAnimationAndResumes(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	clock := NewManualAnimationClock()
	host := NewViewHost(ctx, 100, 100, nil)
	host.SetAnimationClock(clock)
	root := NewFrameLayout(ctx)
	probe := &animationProbe{keep: func(*View, FrameTime) bool { return true }}
	v := NewCustomView(ctx, probe)
	root.AddView(v)
	host.SetContentView(root)
	if !v.StartAnimation() {
		t.Fatal("animation did not start")
	}
	runFrame(t, host)

	v.SetVisibility(Invisible)
	host.Paint(&fakeCanvas{})
	clock.Advance(time.Second)
	host.RunFrame()
	if len(probe.frames) != 1 || host.NeedsFrame() {
		t.Fatalf("invisible animation advanced: frames=%d needsFrame=%v",
			len(probe.frames), host.NeedsFrame())
	}
	v.SetVisibility(Visible)
	host.Paint(&fakeCanvas{})
	if !host.NeedsFrame() {
		t.Fatal("visible view did not resume animation")
	}
	clock.Advance(20 * time.Millisecond)
	runFrame(t, host)
	if len(probe.frames) != 2 || probe.frames[1].Delta != 0 {
		t.Fatalf("resumed frame = %+v", probe.frames)
	}
}

func TestReducedMotionAtAttachFinishesPendingAnimation(t *testing.T) {
	theme := LightTheme()
	ctx := &displayFrameContext{testContext: &testContext{theme: theme}}
	host := NewViewHost(ctx, 100, 100, nil)
	var reason AnimationFinishReason
	probe := &animationProbe{finish: func(got AnimationFinishReason) { reason = got }}
	v := NewCustomView(ctx, probe)
	if !v.StartAnimation() {
		t.Fatal("pending animation did not start")
	}
	theme.Motion.Reduced = true
	root := NewFrameLayout(ctx)
	root.AddView(v)
	host.SetContentView(root)
	if reason != AnimationFinishReducedMotion || v.IsAnimating() || host.NeedsFrame() {
		t.Fatalf("reduced pending: reason=%v animating=%v needsFrame=%v",
			reason, v.IsAnimating(), host.NeedsFrame())
	}
}

func TestReducedMotionThemeChangeFinishesActiveAnimation(t *testing.T) {
	theme := LightTheme()
	ctx := &displayFrameContext{testContext: &testContext{theme: theme}}
	host := NewViewHost(ctx, 100, 100, nil)
	root := NewFrameLayout(ctx)
	var reason AnimationFinishReason
	probe := &animationProbe{
		keep:   func(*View, FrameTime) bool { return true },
		finish: func(got AnimationFinishReason) { reason = got },
	}
	v := NewCustomView(ctx, probe)
	root.AddView(v)
	host.SetContentView(root)
	if !v.StartAnimation() {
		t.Fatal("animation did not start")
	}
	runFrame(t, host)
	theme.Motion.Reduced = true
	host.NotifyThemeChanged()
	if reason != AnimationFinishReducedMotion || v.IsAnimating() {
		t.Fatalf("runtime reduced motion: reason=%v animating=%v", reason, v.IsAnimating())
	}
	if host.NeedsFrame() {
		t.Fatal("reduced-motion callback requested another frame")
	}
}

func TestNewAnimationCycleResetsElapsed(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	clock := NewManualAnimationClock()
	host := NewViewHost(ctx, 100, 100, nil)
	host.SetAnimationClock(clock)
	root := NewFrameLayout(ctx)
	probe := &animationProbe{}
	v := NewCustomView(ctx, probe)
	root.AddView(v)
	host.SetContentView(root)
	if !v.StartAnimation() {
		t.Fatal("first cycle did not start")
	}
	runFrame(t, host)
	clock.Advance(50 * time.Millisecond)
	runFrame(t, host)
	clock.Advance(50 * time.Millisecond)
	runFrame(t, host)
	if v.IsAnimating() {
		t.Fatal("first cycle did not finish")
	}
	if !v.StartAnimation() {
		t.Fatal("second cycle did not start")
	}
	clock.Advance(time.Second)
	runFrame(t, host)
	last := probe.frames[len(probe.frames)-1]
	if last.Delta != 0 || last.Elapsed != 0 {
		t.Fatalf("second cycle first frame = %+v", last)
	}
}

func TestVisualAndComponentAnimationShareOneState(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 120, 80, nil)
	root := NewFrameLayout(ctx)
	probe := &animationProbe{keep: func(*View, FrameTime) bool { return true }}
	v := NewCustomView(ctx, probe)
	v.SetSize(100, 40)
	set := styleSetForTest()
	set.Transition = 100 * time.Millisecond
	v.SetStateStyle(set)
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	if !v.StartAnimation() {
		t.Fatal("component animation did not start")
	}
	v.hovered = true
	v.refreshVisualState(true)
	if !host.NeedsFrame() {
		t.Fatal("combined animation did not request a display frame")
	}
	if got, _ := v.CurrentSurfaceStyle(); got.Fill != RGB(10, 10, 10) {
		t.Fatalf("visual transition did not start from normal fill: %v", got.Fill)
	}
	v.StopAnimation()
	if v.IsAnimating() || len(probe.frames) != 0 {
		t.Fatalf("StopAnimation left animation active: frames=%d", len(probe.frames))
	}
}

func TestContentViewReplacementDropsOldAnimation(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 100, 100, nil)

	oldProbe := &animationProbe{keep: func(*View, FrameTime) bool { return true }}
	oldView := NewCustomView(ctx, oldProbe)
	oldRoot := NewFrameLayout(ctx)
	oldRoot.AddView(oldView)
	host.SetContentView(oldRoot)
	if !oldView.StartAnimation() {
		t.Fatal("old animation did not start")
	}

	host.SetContentView(nil)
	if host.NeedsFrame() {
		t.Fatal("old animation survived content removal")
	}
	newProbe := &animationProbe{keep: func(*View, FrameTime) bool { return true }}
	newView := NewCustomView(ctx, newProbe)
	newRoot := NewFrameLayout(ctx)
	newRoot.AddView(newView)
	host.SetContentView(newRoot)
	if !newView.StartAnimation() || !host.NeedsFrame() {
		t.Fatal("new animation did not request a frame")
	}

	host.RunFrame()
	if len(oldProbe.frames) != 0 {
		t.Fatalf("old animation advanced %d frames", len(oldProbe.frames))
	}
	if len(newProbe.frames) != 1 {
		t.Fatalf("new animation frames = %d, want 1", len(newProbe.frames))
	}
}

func TestLargeDeltaIsDeliveredWithoutDrift(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	clock := NewManualAnimationClock()
	host := NewViewHost(ctx, 100, 100, nil)
	host.SetAnimationClock(clock)
	root := NewFrameLayout(ctx)
	probe := &animationProbe{}
	probe.keep = func(*View, FrameTime) bool { return len(probe.frames) < 2 }
	v := NewCustomView(ctx, probe)
	root.AddView(v)
	host.SetContentView(root)
	if !v.StartAnimation() {
		t.Fatal("animation did not start")
	}
	runFrame(t, host)
	clock.Advance(5 * time.Second)
	runFrame(t, host)
	if len(probe.frames) != 2 || probe.frames[1].Delta != 5*time.Second {
		t.Fatalf("large delta frame = %+v", probe.frames)
	}
}

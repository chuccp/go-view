package view

import (
	"testing"
	"time"
)

type displayFrameContext struct {
	*testContext
	requests int
}

func (c *displayFrameContext) RequestFrame() bool {
	if c == nil {
		return false
	}
	c.requests++
	return true
}

func styleSetForTest() *StateStyleSet {
	return &StateStyleSet{
		Normal: SurfaceStyle{
			Fill:        RGB(10, 10, 10),
			Text:        RGB(255, 255, 255),
			BorderWidth: 1,
			Border:      RGB(50, 50, 50),
			Radius:      8,
		},
		Hover: SurfaceStyle{
			Fill:        RGB(30, 30, 30),
			Text:        RGB(255, 255, 255),
			BorderWidth: 1,
			Border:      RGB(80, 80, 80),
			Radius:      8,
		},
		Focused:  SurfaceStyle{Fill: RGB(40, 40, 40), Text: RGB(255, 255, 255), Radius: 8},
		Pressed:  SurfaceStyle{Fill: RGB(50, 50, 50), Text: RGB(255, 255, 255), Radius: 8},
		Disabled: SurfaceStyle{Fill: RGB(20, 20, 20), Text: RGB(150, 150, 150), Radius: 8},
		Layer:    RGB(255, 255, 255),
		Opacity:  StateOpacities{Hover: 0.08, Focus: 0.1, Pressed: 0.12},
	}
}

func TestStateStylePriorityAndExplicitOverride(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 120, 80, nil)
	root := NewLinearLayout(ctx, Vertical)
	v := NewView(ctx)
	v.SetSize(100, 40)
	v.SetStateStyle(styleSetForTest())
	root.AddView(v)
	host.SetContentView(root)

	if state := v.CurrentVisualState(); state != VisualStateNormal {
		t.Fatalf("state = %v, want normal", state)
	}
	v.hovered = true
	v.refreshVisualState(false)
	if got, _ := v.CurrentSurfaceStyle(); got.Fill != RGB(30, 30, 30) {
		t.Fatalf("hover fill = %v", got.Fill)
	}
	v.pressed = true
	v.refreshVisualState(false)
	if got, _ := v.CurrentSurfaceStyle(); got.Fill != RGB(50, 50, 50) {
		t.Fatalf("pressed fill = %v", got.Fill)
	}
	v.SetEnabled(false)
	host.Paint(&fakeCanvas{})
	if got, _ := v.CurrentSurfaceStyle(); got.Fill != RGB(20, 20, 20) {
		t.Fatalf("disabled fill = %v", got.Fill)
	}

	v.SetEnabled(true)
	override := RGB(1, 2, 3)
	v.SetBackgroundColor(override)
	host.Paint(&fakeCanvas{})
	if got := v.resolvedFill(); got != override {
		t.Fatalf("explicit fill = %v, want %v", got, override)
	}
	v.SetBorder(3, RGB(4, 5, 6))
	host.Paint(&fakeCanvas{})
	if width, color := v.resolvedBorder(); width != 3 || color != RGB(4, 5, 6) {
		t.Fatalf("explicit border = %v/%v", width, color)
	}
}

func TestResolvedDrawStyleCacheTracksStateAndOverrides(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 120, 80, nil)
	root := NewFrameLayout(ctx)
	v := NewView(ctx)
	v.SetStateStyle(styleSetForTest())
	root.AddView(v, LayoutParams{Width: 100, Height: 40})
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	cached, ok := v.cachedDrawStyle()
	if !ok || cached.fill != RGB(10, 10, 10) || cached.radius != 8 {
		t.Fatalf("initial cached style = %+v, ok=%v", cached, ok)
	}
	v.hovered = true
	v.refreshVisualState(false)
	cached, _ = v.cachedDrawStyle()
	if cached.fill != RGB(30, 30, 30) || cached.border != RGB(80, 80, 80) {
		t.Fatalf("hover cached style = %+v", cached)
	}
	v.SetBackgroundColor(RGB(1, 2, 3))
	v.SetBorder(3, RGB(4, 5, 6))
	v.SetRadius(100)
	host.Paint(&fakeCanvas{})
	cached, _ = v.cachedDrawStyle()
	if cached.fill != RGB(1, 2, 3) || cached.border != RGB(4, 5, 6) ||
		cached.borderWidth != 3 || cached.radius != 20 {
		t.Fatalf("override cached style = %+v", cached)
	}
}

func TestStateStyleUsesDisplayFramesWithoutTimers(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 120, 80, nil)
	root := NewLinearLayout(ctx, Vertical)
	v := NewView(ctx)
	v.SetSize(100, 40)
	set := styleSetForTest()
	set.Transition = 100 * time.Millisecond
	v.SetStateStyle(set)
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	v.hovered = true
	v.refreshVisualState(true)
	if ctx.requests != 1 {
		t.Fatalf("frame requests = %d, want 1", ctx.requests)
	}
	if got, _ := v.CurrentSurfaceStyle(); got.Fill != RGB(10, 10, 10) {
		t.Fatalf("transition started at wrong fill: %v", got.Fill)
	}

	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	host.RunFrame()
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()
	if !host.NeedsFrame() {
		t.Fatal("active transition stopped requesting frames")
	}
	if got, _ := v.CurrentSurfaceStyle(); got.Fill == RGB(10, 10, 10) ||
		got.Fill == RGB(30, 30, 30) {
		t.Fatalf("mid-transition fill = %v, want interpolated", got.Fill)
	}
	cached, _ := v.cachedDrawStyle()
	current, _ := v.CurrentSurfaceStyle()
	if cached.fill != current.Fill || cached.border != current.Border {
		t.Fatalf("cached mid-transition style = %+v, current = %+v", cached, current)
	}

	clock.Advance(time.Second)
	host.RunFrame()
	if host.NeedsFrame() {
		t.Fatal("completed transition still requests frames")
	}
	if got, _ := v.CurrentSurfaceStyle(); got.Fill != RGB(30, 30, 30) {
		t.Fatalf("final fill = %v", got.Fill)
	}
	if got := v.CurrentStateLayerOpacity(); got != 0.08 {
		t.Fatalf("final layer = %v, want 0.08", got)
	}
}

func TestStateStyleFallsBackToFinalStateWithoutDisplayFrames(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	host := NewViewHost(ctx, 120, 80, nil)
	root := NewLinearLayout(ctx, Vertical)
	v := NewView(ctx)
	v.SetStateStyle(styleSetForTest())
	root.AddView(v)
	host.SetContentView(root)

	v.hovered = true
	v.refreshVisualState(true)
	if got, _ := v.CurrentSurfaceStyle(); got.Fill != RGB(30, 30, 30) {
		t.Fatalf("fallback hover fill = %v", got.Fill)
	}
}

func TestRippleUsesSharedDisplayFrames(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 160, 80, nil)
	root := NewLinearLayout(ctx, Vertical)
	v := NewView(ctx)
	v.SetSize(120, 40)
	set := styleSetForTest()
	set.Ripple = true
	v.SetStateStyle(set)
	root.AddView(v)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)

	v.startRippleAt(20, 20)
	if _, _, _, _, ok := v.currentRipple(); !ok {
		t.Fatal("ripple did not start")
	}
	if ctx.requests != 1 {
		t.Fatalf("ripple requested %d frames, want 1", ctx.requests)
	}
	host.RunFrame()
	clock.Advance(100 * time.Millisecond)
	host.RunFrame()
	if _, _, radius, opacity, ok := v.currentRipple(); !ok || radius <= 0 || opacity <= 0 {
		t.Fatalf("advanced ripple = ok=%v radius=%v opacity=%v", ok, radius, opacity)
	}

	v.releaseRipple()
	clock.Advance(time.Second)
	host.RunFrame()
	if _, _, _, _, ok := v.currentRipple(); ok {
		t.Fatal("released ripple did not finish")
	}
	if host.NeedsFrame() {
		t.Fatal("finished ripple still requests frames")
	}
}

func TestRippleOriginMatchesPointerWithPaddingAndTranslation(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 240, 160, nil)
	root := NewLinearLayout(ctx, Vertical)
	root.Padding(20)
	v := NewView(ctx)
	v.SetPadding(11, 7, 13, 9)
	v.SetTranslation(5, 4)
	v.SetClickable(true)
	set := styleSetForTest()
	set.Ripple = true
	v.SetStateStyle(set)
	root.AddView(v, LayoutParams{
		Width: 120, Height: 48,
		Margins: Insets{Left: 10, Top: 12},
	})
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})

	bounds := v.BoundsInWindow()
	pointerX, pointerY := bounds.Left+32.5, bounds.Top+17.25
	host.MouseDown(pointerX, pointerY, MouseLeft)
	originX, originY, _, _, ok := v.currentRipple()
	if !ok {
		t.Fatalf("ripple did not start: bounds=%+v pointer=%.2f,%.2f press=%p v=%p hover=%p",
			bounds, pointerX, pointerY, host.root.press, v, host.root.hover)
	}
	if absf(originX-32.5) > 0.001 || absf(originY-17.25) > 0.001 {
		t.Fatalf("ripple origin = %.2f,%.2f, want pointer-local 32.5,17.25",
			originX, originY)
	}
}

func TestIndeterminateProgressUsesDisplayFramesOnly(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 160, 80, nil)
	root := NewLinearLayout(ctx, Vertical)
	progress := NewProgressBar(ctx).SetIndeterminate(true)
	root.AddView(progress)
	host.SetContentView(root)
	if ctx.requests != 1 {
		t.Fatalf("progress requested %d frames, want 1", ctx.requests)
	}
	progress.SetIndeterminate(false)
	if host.NeedsFrame() {
		t.Fatal("stopped progress still requests frames")
	}
}

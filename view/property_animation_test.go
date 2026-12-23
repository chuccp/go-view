package view

import (
	"testing"
	"testing/fstest"
	"time"
)

func TestViewTransformDoesNotChangeLayoutAndAffectsHitTesting(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	root := NewFrameLayout(ctx)
	child := NewView(ctx).SetBackgroundColor(RGB(20, 40, 60))
	child.SetSize(100, 80)
	root.AddView(child)

	layout := child.LayoutParams()
	child.SetTransformOrigin(0, 0)
	child.SetScale(0.5, 0.5)
	if child.BoundsInWindow() != (Rect{}) && child.bounds != (Rect{Right: 100, Bottom: 80}) {
		t.Fatalf("layout bounds changed: %+v", child.bounds)
	}
	if child.LayoutParams() != layout {
		t.Fatal("visual transform changed LayoutParams")
	}
	root.measure(&fakeCanvas{}, MakeMeasureSpec(200, MeasureExactly), MakeMeasureSpec(120, MeasureExactly))
	root.layout(Rect{Right: 200, Bottom: 120})
	if got := child.absoluteBounds(); got != (Rect{Right: 50, Bottom: 40}) {
		t.Fatalf("absolute bounds = %+v", got)
	}
	if hit := root.hitTest(30, 30); hit != child {
		t.Fatalf("hit inside transform = %v", hit)
	}
	if hit := root.hitTest(70, 70); hit != root.View {
		t.Fatalf("hit outside transform = %v", hit)
	}
}

func TestObjectAnimatorUsesDisplayFramesAndCurrentValueOnCancel(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 120, 80, nil)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	target := NewView(ctx)
	target.SetSize(100, 40)
	host.SetContentView(target)

	animator := NewObjectAnimator(target, PropertyScaleX, 1, 0.5)
	animator.SetDuration(100 * time.Millisecond)
	animator.SetInterpolator(LinearInterpolator)
	if !animator.Start() || !host.NeedsFrame() {
		t.Fatal("animator did not request frames")
	}
	host.RunFrame()
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()
	if got := target.Transform().ScaleX; got < 0.74 || got > 0.76 {
		t.Fatalf("mid scale = %v", got)
	}
	animator.Cancel()
	cancelled := target.Transform().ScaleX
	if cancelled < 0.74 || cancelled > 0.76 {
		t.Fatalf("cancel changed value to %v", cancelled)
	}
	if target.IsAnimating() || host.NeedsFrame() {
		t.Fatal("cancelled animator still runs")
	}
}

func TestAutoTransitionCoalescesExplicitTransformChanges(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 120, 80, nil)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	target := NewView(ctx)
	target.SetSize(100, 40)
	target.SetAutoTransition(AutoTransition{
		Enabled:      true,
		Surface:      true,
		Duration:     100 * time.Millisecond,
		Interpolator: LinearInterpolator,
	})
	host.SetContentView(target)

	target.SetAlpha(0.2)
	target.SetTranslation(40, 20)
	target.SetBackgroundColor(RGB(100, 50, 20))
	if target.Transform() != DefaultViewTransform() {
		t.Fatalf("auto transition committed before the first frame: %+v", target.Transform())
	}
	host.RunFrame()
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()
	transform := target.Transform()
	if transform.Alpha < 0.59 || transform.Alpha > 0.61 ||
		transform.TranslationX < 19 || transform.TranslationX > 21 ||
		transform.TranslationY < 9 || transform.TranslationY > 11 ||
		target.bg.R < 49 || target.bg.R > 51 {
		t.Fatalf("coalesced midpoint = %+v bg=%+v", transform, target.bg)
	}

	// Retarget while the first transition is running. Unspecified properties
	// retain their pending values instead of freezing at the midpoint.
	target.SetAlpha(1)
	host.RunFrame()
	clock.Advance(60 * time.Millisecond)
	host.RunFrame()
	transform = target.Transform()
	if transform.Alpha < 0.83 || transform.Alpha > 0.85 ||
		transform.TranslationX < 31.5 || transform.TranslationX > 32.5 ||
		transform.TranslationY < 15.5 || transform.TranslationY > 16.5 {
		t.Fatalf("retargeted midpoint = %+v", transform)
	}
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()
	transform = target.Transform()
	if transform.Alpha != 1 || transform.TranslationX != 40 ||
		transform.TranslationY != 20 || target.bg != RGB(100, 50, 20) ||
		target.IsAnimating() {
		t.Fatalf("retargeted final transform = %+v bg=%+v animating=%v",
			transform, target.bg, target.IsAnimating())
	}
}

func TestAutoTransitionHonorsReducedMotion(t *testing.T) {
	theme := LightTheme()
	theme.Motion.Reduced = true
	ctx := &testContext{theme: theme}
	target := NewView(ctx)
	target.SetAutoTransition(AutoTransition{
		Enabled:  true,
		Duration: time.Second,
	})
	target.SetScale(0.5, 0.5)
	if target.Transform().ScaleX != 0.5 ||
		target.Transform().ScaleY != 0.5 ||
		target.IsAnimating() {
		t.Fatalf("reduced auto transition = %+v animating=%v",
			target.Transform(), target.IsAnimating())
	}
}

func TestAutoTransitionCoversSolidSurfaceAndTextProperties(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 120, 80, nil)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	target := NewView(ctx)
	target.SetSize(100, 40)
	target.SetAutoTransition(AutoTransition{
		Enabled:      true,
		Surface:      true,
		Duration:     100 * time.Millisecond,
		Interpolator: LinearInterpolator,
	})
	host.SetContentView(target)

	target.SetBackgroundColor(RGB(200, 100, 40))
	target.SetBorder(8, RGB(80, 120, 160))
	target.SetRadius(12)
	target.SetTextColor(RGB(40, 80, 120))
	host.RunFrame()
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()

	if target.bg.R < 99 || target.bg.R > 101 ||
		target.bg.G < 49 || target.bg.G > 51 ||
		target.bg.B < 19 || target.bg.B > 21 ||
		target.borderWidth < 3.9 || target.borderWidth > 4.1 ||
		target.borderColor.R < 39 || target.borderColor.R > 41 ||
		target.radius < 5.9 || target.radius > 6.1 ||
		target.textColor.G < 39 || target.textColor.G > 41 {
		t.Fatalf("surface midpoint bg=%+v border=%v/%+v radius=%v text=%+v",
			target.bg, target.borderWidth, target.borderColor,
			target.radius, target.textColor)
	}

	clock.Advance(60 * time.Millisecond)
	host.RunFrame()
	if target.bg != RGB(200, 100, 40) ||
		target.borderWidth != 8 ||
		target.borderColor != RGB(80, 120, 160) ||
		target.radius != 12 ||
		target.textColor != RGB(40, 80, 120) ||
		target.IsAnimating() {
		t.Fatalf("surface final bg=%+v border=%v/%+v radius=%v text=%+v animating=%v",
			target.bg, target.borderWidth, target.borderColor,
			target.radius, target.textColor, target.IsAnimating())
	}
}

func TestAutoSurfaceTransitionRequiresExplicitSurfaceOptIn(t *testing.T) {
	ctx := &testContext{}
	target := NewView(ctx)
	target.SetAutoTransition(AutoTransition{
		Enabled:  true,
		Duration: time.Second,
	})
	target.SetBackgroundColor(RGB(10, 20, 30))
	if target.bg != RGB(10, 20, 30) || target.IsAnimating() {
		t.Fatalf("surface changed without opt-in: bg=%+v animating=%v",
			target.bg, target.IsAnimating())
	}
}

func TestAutoTransitionInterpolatesFiltersAndShadowParameters(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 120, 80, nil)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	target := NewView(ctx)
	target.SetSize(100, 40)
	target.SetFilters(Filter{Blur: 2, Brightness: 0.2})
	target.SetBackdropFilters(Filter{Saturation: 0.1})
	target.SetShadows(Shadow{
		OffsetX: 1, OffsetY: 2, Blur: 4, Spread: 1,
		Color: RGB(20, 40, 60),
	})
	target.SetAutoTransition(AutoTransition{
		Enabled:      true,
		Surface:      true,
		Duration:     100 * time.Millisecond,
		Interpolator: LinearInterpolator,
	})
	host.SetContentView(target)

	target.SetFilters(Filter{Blur: 10, Brightness: 0.6})
	if target.contentFilters[0].Blur == 10 {
		t.Fatal("same-length content filter change committed without a transition")
	}
	target.SetBackdropFilters(Filter{Saturation: 0.5})
	target.SetShadows(Shadow{
		OffsetX: 5, OffsetY: 10, Blur: 8, Spread: -1,
		Color: RGB(100, 140, 180),
	})
	host.RunFrame()
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()

	if filter := target.contentFilters[0]; filter.Blur < 5.9 || filter.Blur > 6.1 ||
		filter.Brightness < 0.39 || filter.Brightness > 0.41 {
		t.Fatalf("content filter midpoint = %+v", filter)
	}
	if filter := target.backdropFilters[0]; filter.Saturation < 0.29 ||
		filter.Saturation > 0.31 {
		t.Fatalf("backdrop filter midpoint = %+v", filter)
	}
	if shadow := target.shadows[0]; shadow.OffsetX < 2.9 || shadow.OffsetX > 3.1 ||
		shadow.Blur < 5.9 || shadow.Blur > 6.1 ||
		shadow.Color.R < 59 || shadow.Color.R > 61 {
		t.Fatalf("shadow midpoint = %+v", shadow)
	}

	clock.Advance(60 * time.Millisecond)
	host.RunFrame()
	if target.contentFilters[0] != (Filter{Blur: 10, Brightness: 0.6}) ||
		target.backdropFilters[0] != (Filter{Saturation: 0.5}) ||
		target.shadows[0] != (Shadow{
			OffsetX: 5, OffsetY: 10, Blur: 8, Spread: -1,
			Color: RGB(100, 140, 180),
		}) || target.IsAnimating() {
		t.Fatalf("filter/shadow final filters=%+v backdrop=%+v shadows=%+v animating=%v",
			target.contentFilters, target.backdropFilters,
			target.shadows, target.IsAnimating())
	}
}

func TestAutoTransitionLayoutOptInRelayoutsAndReportsTelemetry(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 200, 160, nil)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	root := NewFrameLayout(ctx)
	target := NewView(ctx)
	target.SetSize(40, 20)
	root.AddView(target)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	target.SetAutoTransition(AutoTransition{
		Enabled:      true,
		Layout:       true,
		Duration:     100 * time.Millisecond,
		Interpolator: LinearInterpolator,
	})

	target.SetSize(100, 60)
	target.SetMargins(10, 20, 30, 40)
	target.SetPadding(8, 4, 12, 16)
	if target.GetWidth() != 40 || target.GetHeight() != 20 ||
		target.LayoutParams().Width != 40 {
		t.Fatalf("layout committed before first frame: bounds=%vx%v lp=%+v",
			target.GetWidth(), target.GetHeight(), target.LayoutParams())
	}
	host.RunFrame()
	host.Paint(&fakeCanvas{})
	clock.Advance(50 * time.Millisecond)
	host.RunFrame()
	host.Paint(&fakeCanvas{})

	telemetry := host.LastFrameTelemetry()
	if telemetry.LayoutCount != 1 || telemetry.LayoutAnimationFrames != 1 {
		t.Fatalf("animated layout telemetry = %+v", telemetry)
	}
	if target.GetWidth() < 69 || target.GetWidth() > 71 ||
		target.GetHeight() < 39 || target.GetHeight() > 41 ||
		target.lp.Margins.Left < 4.9 || target.lp.Margins.Left > 5.1 ||
		target.padding.Top < 1.9 || target.padding.Top > 2.1 {
		t.Fatalf("layout midpoint size=%vx%v margins=%+v padding=%+v",
			target.GetWidth(), target.GetHeight(),
			target.lp.Margins, target.padding)
	}

	clock.Advance(60 * time.Millisecond)
	host.RunFrame()
	host.Paint(&fakeCanvas{})
	if target.GetWidth() != 100 || target.GetHeight() != 60 ||
		target.lp.Margins != (Insets{10, 20, 30, 40}) ||
		target.padding != (Insets{8, 4, 12, 16}) ||
		target.IsAnimating() {
		t.Fatalf("layout final size=%vx%v margins=%+v padding=%+v animating=%v",
			target.GetWidth(), target.GetHeight(), target.lp.Margins,
			target.padding, target.IsAnimating())
	}
}

func TestAutoTransitionDoesNotAnimateLayoutWithoutOptIn(t *testing.T) {
	ctx := &testContext{}
	target := NewView(ctx).SetSize(40, 20)
	target.SetAutoTransition(AutoTransition{
		Enabled:  true,
		Surface:  true,
		Duration: time.Second,
	})
	target.SetSize(100, 60)
	if target.LayoutParams().Width != 100 ||
		target.LayoutParams().Height != 60 ||
		target.IsAnimating() {
		t.Fatalf("layout changed with implicit animation: lp=%+v animating=%v",
			target.LayoutParams(), target.IsAnimating())
	}
}

func TestAnimatorReducedMotionCommitsFinalValueImmediately(t *testing.T) {
	theme := LightTheme()
	theme.Motion.Reduced = true
	ctx := &testContext{theme: theme}
	target := NewView(ctx)
	target.SetSize(20, 20)
	done := false
	NewObjectAnimator(target, PropertyAlpha, 1, 0).
		SetDuration(time.Second).
		OnEnd(func() { done = true }).
		Start()
	if !done || target.Transform().Alpha != 0 {
		t.Fatalf("reduced motion done=%v alpha=%v", done, target.Transform().Alpha)
	}
}

func TestStateListAnimatorMatchesPressedState(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"values/attrs.xml": {Data: []byte(`<resources>
			<attr name="stateListAnimator" format="reference" />
			<attr name="scaleX" format="float" />
			<attr name="scaleY" format="float" />
		</resources>`)},
		"animator/button_press.xml": {Data: []byte(`<selector>
			<item state_pressed="true">
				<set>
					<objectAnimator propertyName="scaleX" valueTo="0.98" duration="100" />
					<objectAnimator propertyName="scaleY" valueTo="0.98" duration="100" />
				</set>
			</item>
			<item>
				<set>
					<objectAnimator propertyName="scaleX" valueTo="1" duration="100" />
					<objectAnimator propertyName="scaleY" valueTo="1" duration="100" />
				</set>
			</item>
		</selector>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := &testContext{res: resources, theme: LightTheme()}
	target := NewButton(ctx, "Save")
	host := NewViewHost(ctx, 120, 40, nil)
	host.SetContentView(target)
	if err := target.ApplyConfig(ViewConfig{Attributes: Attributes{
		"stateListAnimator": "@animator/button_press",
	}}); err != nil {
		t.Fatal(err)
	}
	target.SetStateListAnimator(target.stateListAnimator)
	target.pressed = true
	target.refreshVisualState(true)
	if host.NeedsFrame() {
		host.Paint(&fakeCanvas{}) // no FrameRequester: commit final state
	}
	if got := target.Transform().ScaleX; got < 0.97 || got > 1 {
		t.Fatalf("pressed scale = %v", got)
	}
}

func TestWindowAnimationResourceTracksDisplayFrames(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"anim/dialog_enter.xml": {Data: []byte(`<set>
			<alpha fromAlpha="0" toAlpha="1" duration="100" />
			<translate fromYDelta="8dp" toYDelta="0dp" duration="100" />
		</set>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	animation, err := resources.WindowAnimation("@anim/dialog_enter")
	if err != nil {
		t.Fatal(err)
	}
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme(), res: resources}}
	host := NewViewHost(ctx, 120, 80, nil)
	clock := NewManualAnimationClock()
	host.SetAnimationClock(clock)
	content := NewView(ctx)
	content.SetSize(40, 20)
	host.SetContentView(content)
	finished := false
	if !host.AnimateContent(animation, false, func() { finished = true }) {
		t.Fatal("window animation did not start")
	}
	if content.Transform().Alpha != 0 || content.Transform().TranslationY != 8 {
		t.Fatalf("start transform = %+v", content.Transform())
	}
	host.RunFrame()
	clock.Advance(100 * time.Millisecond)
	host.RunFrame()
	if !finished || content.Transform().Alpha != 1 || content.Transform().TranslationY != 0 {
		t.Fatalf("finished=%v transform=%+v", finished, content.Transform())
	}
}

func TestLayoutTransitionUsesFinalBoundsWithoutRelayout(t *testing.T) {
	ctx := &displayFrameContext{testContext: &testContext{theme: LightTheme()}}
	host := NewViewHost(ctx, 160, 80, nil)
	root := NewFrameLayout(ctx)
	root.SetAnimateLayoutChanges(true)
	child := NewView(ctx)
	child.SetSize(40, 20)
	root.AddView(child)
	host.SetContentView(root)
	host.Paint(&fakeCanvas{})
	child.clearRipple()
	host.root.finishAnimations(AnimationFinishDisabled)

	child.bounds = Rect{Left: 20, Top: 10, Right: 60, Bottom: 30}
	previous := layoutGeometry{bounds: Rect{Left: 10, Top: 10, Right: 50, Bottom: 30}}
	current := layoutGeometry{bounds: child.bounds}
	host.root.startLayoutTransition(child, previous, current, true)
	if got := child.LayoutParams(); got.Width != 40 || got.Height != 20 {
		t.Fatalf("layout transition changed layout: %+v", got)
	}
	if got := child.Transform().TranslationX; got != -10 {
		t.Fatalf("transition start translation = %v", got)
	}
}

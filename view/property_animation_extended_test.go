package view

import (
	"testing"
	"testing/fstest"
	"time"
)

func TestObjectAnimatorSamplesOrderedKeyframes(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	target := NewView(ctx)
	target.SetSize(20, 20)
	ended := false
	animator := NewObjectAnimator(target, PropertyTranslationX, 0, 100).
		SetDuration(100*time.Millisecond).
		SetInterpolator(LinearInterpolator).
		SetKeyframes(
			Keyframe{Fraction: 0, Value: 0},
			Keyframe{Fraction: 0.25, Value: 100},
			Keyframe{Fraction: 0.75, Value: 20},
			Keyframe{Fraction: 1, Value: 80},
		).
		OnEnd(func() { ended = true })
	if !animator.Start() {
		t.Fatal("keyframe animator did not start")
	}
	animator.state.AdvanceFrame(nil, FrameTime{Elapsed: 25 * time.Millisecond})
	if got := target.Transform().TranslationX; got != 100 {
		t.Fatalf("translation at 25%% = %v, want 100", got)
	}
	animator.state.AdvanceFrame(nil, FrameTime{Elapsed: 50 * time.Millisecond})
	if got := target.Transform().TranslationX; got != 60 {
		t.Fatalf("translation at 50%% = %v, want 60", got)
	}
	if animator.state.AdvanceFrame(nil, FrameTime{Elapsed: 100 * time.Millisecond}) {
		t.Fatal("keyframe animator stayed active after its final time")
	}
	if !ended || target.Transform().TranslationX != 80 {
		t.Fatalf("keyframe finish ended=%v value=%v", ended, target.Transform().TranslationX)
	}
}

func TestAnimationRepeatReverseAndFillModes(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	forward := NewView(ctx)
	forward.SetSize(20, 20)
	animator := NewObjectAnimator(forward, PropertyTranslationX, 0, 100).
		SetDuration(100 * time.Millisecond).
		SetInterpolator(LinearInterpolator).
		SetRepeatCount(1).
		SetRepeatMode(AnimationRepeatReverse)
	animator.Start()
	animator.state.AdvanceFrame(nil, FrameTime{Elapsed: 100 * time.Millisecond})
	if got := forward.Transform().TranslationX; got != 100 {
		t.Fatalf("reverse cycle boundary = %v, want 100", got)
	}
	animator.state.AdvanceFrame(nil, FrameTime{Elapsed: 150 * time.Millisecond})
	if got := forward.Transform().TranslationX; got != 50 {
		t.Fatalf("reverse cycle midpoint = %v, want 50", got)
	}
	animator.state.AdvanceFrame(nil, FrameTime{Elapsed: 200 * time.Millisecond})
	if got := forward.Transform().TranslationX; got != 0 {
		t.Fatalf("reverse cycle final = %v, want 0", got)
	}

	none := NewView(ctx)
	none.SetSize(20, 20)
	fillNone := NewObjectAnimator(none, PropertyTranslationX, 25, 75).
		SetDuration(100 * time.Millisecond).
		SetInterpolator(LinearInterpolator).
		SetFillMode(AnimationFillNone)
	fillNone.Start()
	fillNone.state.AdvanceFrame(nil, FrameTime{Elapsed: 100 * time.Millisecond})
	if got := none.Transform().TranslationX; got != 25 {
		t.Fatalf("fill-none final value = %v, want start 25", got)
	}
}

func TestInfiniteRepeatNeverCompletes(t *testing.T) {
	ctx := &testContext{theme: LightTheme()}
	target := NewView(ctx)
	target.SetSize(20, 20)
	ended := false
	animator := NewObjectAnimator(target, PropertyAlpha, 1, 0).
		SetDuration(50 * time.Millisecond).
		SetInterpolator(LinearInterpolator).
		SetRepeatCount(-1).
		SetRepeatMode(AnimationRepeatReverse).
		OnEnd(func() { ended = true })
	animator.Start()
	if !animator.state.AdvanceFrame(nil, FrameTime{Elapsed: time.Hour}) {
		t.Fatal("infinite animator reported completion")
	}
	if ended {
		t.Fatal("infinite animator invoked OnEnd")
	}
}

func TestCubicBezierAndSpringInterpolators(t *testing.T) {
	bezier := CubicBezierInterpolator(0.25, 0.1, 0.25, 1)
	if bezier(0) != 0 || bezier(1) != 1 {
		t.Fatalf("Bezier endpoints = %v,%v", bezier(0), bezier(1))
	}
	mid := bezier(0.5)
	if mid <= 0.5 || mid >= 1 {
		t.Fatalf("Bezier midpoint = %v, want eased value inside (0.5,1)", mid)
	}

	spring := SpringInterpolator(180, 12, 1)
	if spring(0) != 0 || spring(1) != 1 {
		t.Fatalf("spring endpoints = %v,%v", spring(0), spring(1))
	}
	overshot := false
	for step := 1; step < 100; step++ {
		if spring(float32(step)/100) > 1 {
			overshot = true
			break
		}
	}
	if !overshot {
		t.Fatal("under-damped spring did not overshoot")
	}
}

func TestAnimatorResourcesSupportKeyframesRepeatAndSpring(t *testing.T) {
	resources, err := LoadResources(fstest.MapFS{
		"animator/curve.xml": &fstest.MapFile{Data: []byte(`<selector>
			<item>
				<objectAnimator propertyName="translationX" duration="100"
					repeatCount="infinite" repeatMode="reverse" fillMode="both"
					interpolator="cubic(0.25,0.1,0.25,1)">
					<keyframe fraction="25%" value="100" interpolator="linear" />
					<keyframe fraction="75%" value="20" interpolator="spring(180,12,1)" />
				</objectAnimator>
			</item>
		</selector>`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	animator, err := resources.LoadStateListAnimator("curve")
	if err != nil {
		t.Fatal(err)
	}
	spec := animator.items[0].tracks[0]
	if spec.repeatCount != -1 ||
		spec.repeatMode != AnimationRepeatReverse ||
		spec.fillMode != AnimationFillBoth ||
		len(spec.keyframes) != 2 ||
		spec.keyframes[0].Fraction != 0.25 ||
		spec.keyframes[1].Value != 20 ||
		spec.interpolator == nil ||
		spec.keyframes[1].Interpolator == nil {
		t.Fatalf("parsed animator spec = %+v", spec)
	}
	ctx := &testContext{theme: LightTheme()}
	target := NewView(ctx)
	state := animator.AnimatorFor(target).start(target)
	if state == nil {
		t.Fatal("parsed animator did not start")
	}
	state.AdvanceFrame(nil, FrameTime{Elapsed: 25 * time.Millisecond})
	if got := target.Transform().TranslationX; got != 100 {
		t.Fatalf("parsed keyframe at 25%% = %v, want 100", got)
	}
}

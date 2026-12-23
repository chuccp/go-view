package view

import (
	"sync"
	"time"
)

// FrameTime is delivered once per display frame to active FrameAnimators.
type FrameTime struct {
	// Now is monotonic time since the Window's UI clock origin.
	Now time.Duration
	// Delta is the interval since the previous delivered frame.
	Delta time.Duration
	// Elapsed is active animation time, excluding paused periods.
	Elapsed time.Duration
}

// FrameAnimator advances a component's own animation state. Returning false
// completes the animation; returning true requests another display frame.
type FrameAnimator interface {
	AdvanceFrame(v *View, frame FrameTime) bool
}

// AnimationFinishReason explains why an animation was completed without its
// normal frame sequence.
type AnimationFinishReason uint8

const (
	AnimationFinishReducedMotion AnimationFinishReason = iota
	AnimationFinishDisabled
	AnimationFinishUnsupportedFrames
)

// FrameAnimationFinisher optionally commits the final visual state when an
// animation is skipped or forcibly stopped by policy.
type FrameAnimationFinisher interface {
	FinishFrameAnimation(v *View, reason AnimationFinishReason)
}

// AnimationClock supplies the monotonic clock used by one View root.
type AnimationClock interface {
	Now() time.Duration
}

type monotonicAnimationClock struct {
	origin time.Time
}

func newMonotonicAnimationClock() AnimationClock {
	return &monotonicAnimationClock{origin: time.Now()}
}

func (c *monotonicAnimationClock) Now() time.Duration {
	if c == nil {
		return 0
	}
	d := time.Since(c.origin)
	if d < 0 {
		return 0
	}
	return d
}

// ManualAnimationClock makes animation timing deterministic in tests.
type ManualAnimationClock struct {
	mu  sync.RWMutex
	now time.Duration
}

// NewManualAnimationClock returns a clock at time zero.
func NewManualAnimationClock() *ManualAnimationClock { return &ManualAnimationClock{} }

// Now returns the current manual time.
func (c *ManualAnimationClock) Now() time.Duration {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now
}

// Advance moves the manual clock forward.
func (c *ManualAnimationClock) Advance(delta time.Duration) {
	if c == nil || delta <= 0 {
		return
	}
	c.mu.Lock()
	c.now += delta
	c.mu.Unlock()
}

// StartAnimation registers v with its View root. A start before attach is
// retained as pending and begins when the view is attached.
func (v *View) StartAnimation() bool {
	if v == nil {
		return false
	}
	if _, ok := v.frameAnimatorAt(v.content); !ok {
		return false
	}
	if v.isDisabled() || v.Theme().Motion.Reduced {
		v.finishSkippedAnimation(v.Theme().Motion.Reduced)
		return false
	}
	if v.root == nil {
		v.animationPending = true
		return true
	}
	return v.root.startAnimation(v)
}

func (v *View) startFrameSequence(
	handle *AnimationHandle,
	duration time.Duration,
	update func(float32),
	finish func(),
) {
	if v == nil {
		return
	}
	v.frameAnimator = &frameSequence{
		handle:   handle,
		duration: duration,
		update:   update,
		finish:   finish,
	}
	if v.root == nil {
		v.animationPending = true
		return
	}
	v.root.startAnimation(v)
}

func (v *View) frameAnimatorAt(content any) (FrameAnimator, bool) {
	if v != nil && v.frameAnimator != nil {
		return v.frameAnimator, true
	}
	animator, ok := content.(FrameAnimator)
	return animator, ok
}

func (v *View) frameFinisherAt(content any) (FrameAnimationFinisher, bool) {
	if v != nil && v.frameAnimator != nil {
		finisher, ok := v.frameAnimator.(FrameAnimationFinisher)
		return finisher, ok
	}
	finisher, ok := content.(FrameAnimationFinisher)
	return finisher, ok
}

// StopAnimation stops frame-driven and visual animation on this View without
// forcing its component animation state to the final value.
func (v *View) StopAnimation() {
	if v == nil {
		return
	}
	v.animationPending = false
	if v.root != nil {
		v.root.stopAnimation(v, nil)
	}
	if state, ok := v.frameAnimator.(*propertyAnimationState); ok && state != nil {
		state.handle.Stop()
		state.finished = true
		state.clearTargetAnimators()
	}
	v.frameAnimator = nil
	v.stopVisualAnimation()
}

// IsAnimating reports pending, active or paused animation state.
func (v *View) IsAnimating() bool {
	if v == nil {
		return false
	}
	if v.animationPending {
		return true
	}
	if v.visual != nil && (v.visual.animating || v.visual.rippleActive) {
		return true
	}
	return v.root != nil && v.root.hasAnimation(v)
}

func (v *View) finishSkippedAnimation(reduced bool) {
	if v == nil {
		return
	}
	reason := AnimationFinishDisabled
	if reduced {
		reason = AnimationFinishReducedMotion
	}
	if v.root != nil && v.root.hasAnimation(v) {
		v.root.stopAnimation(v, nil)
	}
	if v.visual != nil && (v.visual.animating || v.visual.rippleActive) {
		v.finishVisualAnimation()
	}
	if finisher, ok := v.frameFinisherAt(v.content); ok {
		finisher.FinishFrameAnimation(v, reason)
	}
	v.Invalidate()
}

// SetAnimationClock replaces the root clock. It is intended for tests and
// Headless deterministic frame advancement; callers should stop active
// animations first.
func (h *ViewHost) SetAnimationClock(clock AnimationClock) {
	if h == nil || h.root == nil || clock == nil {
		return
	}
	h.root.animationClock = clock
	for _, state := range h.root.animations {
		state.HasLast = false
	}
}

package view

import "time"

type viewAnimationState struct {
	Token uint64

	ComponentActive bool
	VisualActive    bool
	Paused          bool

	Elapsed time.Duration
	LastNow time.Duration
	HasLast bool
}

func (r *viewRoot) supportsFrameAnimation() bool {
	if r == nil {
		return false
	}
	_, ok := r.ctx.(FrameRequester)
	return ok
}

func (r *viewRoot) hasAnimation(v *View) bool {
	if r == nil || v == nil {
		return false
	}
	_, ok := r.animations[v]
	return ok
}

func (r *viewRoot) animationVisible(v *View) bool {
	return r != nil && r.windowVisible && v != nil && v.IsShown() && v.IsEnabled()
}

func (r *viewRoot) newAnimationState(v *View) *viewAnimationState {
	r.nextAnimationToken++
	return &viewAnimationState{
		Token:  r.nextAnimationToken,
		Paused: !r.animationVisible(v),
	}
}

func (r *viewRoot) startAnimation(v *View) bool {
	if r == nil || v == nil {
		return false
	}
	if _, ok := v.frameAnimatorAt(v.content); !ok {
		return false
	}
	if r.animations == nil {
		r.animations = make(map[*View]*viewAnimationState)
	}
	state := r.animations[v]
	if state == nil {
		state = r.newAnimationState(v)
		r.animations[v] = state
	}
	if !state.ComponentActive {
		state.ComponentActive = true
		state.Elapsed = 0
		state.HasLast = false
	}
	state.VisualActive = v.visual != nil && (v.visual.animating || v.visual.rippleActive)
	state.Paused = !r.animationVisible(v)
	if !state.Paused {
		r.requestNextFrame()
	}
	return true
}

func (r *viewRoot) startVisualAnimation(v *View) {
	if r == nil || v == nil || v.visual == nil {
		return
	}
	if r.animations == nil {
		r.animations = make(map[*View]*viewAnimationState)
	}
	state := r.animations[v]
	if state == nil {
		state = r.newAnimationState(v)
		r.animations[v] = state
	}
	state.VisualActive = true
	state.Paused = !r.animationVisible(v)
	if !state.Paused {
		r.requestNextFrame()
	}
}

func (r *viewRoot) stopVisualAnimation(v *View) {
	if r == nil || v == nil || r.animations == nil {
		return
	}
	state := r.animations[v]
	if state == nil {
		return
	}
	state.VisualActive = false
	if !state.ComponentActive {
		delete(r.animations, v)
	}
}

func (r *viewRoot) stopAnimation(v *View, reason *AnimationFinishReason) {
	if r == nil || v == nil {
		return
	}
	state := r.animations[v]
	if state == nil {
		return
	}
	if reason != nil {
		if state.VisualActive {
			v.finishVisualAnimation()
		}
		if state.ComponentActive {
			if finisher, ok := v.frameFinisherAt(v.content); ok {
				finisher.FinishFrameAnimation(v, *reason)
			}
		}
	}
	delete(r.animations, v)
	v.Invalidate()
}

func (r *viewRoot) stopAnimationsIn(root *View, reason *AnimationFinishReason) {
	if r == nil || root == nil || len(r.animations) == 0 {
		return
	}
	for v := range r.animations {
		if isWithinView(root, v) {
			r.stopAnimation(v, reason)
		}
	}
}

func (r *viewRoot) pauseAnimationsIn(root *View) {
	if r == nil || root == nil {
		return
	}
	for v, state := range r.animations {
		if isWithinView(root, v) {
			state.Paused = true
			state.HasLast = false
		}
	}
}

func (r *viewRoot) resumeAnimationsIn(root *View) {
	if r == nil || root == nil || !r.windowVisible {
		return
	}
	for v, state := range r.animations {
		if !isWithinView(root, v) || !v.IsShown() || !v.IsEnabled() {
			continue
		}
		state.Paused = false
		state.HasLast = false
	}
	r.requestNextFrame()
}

func (r *viewRoot) setAnimationWindowVisible(visible bool) {
	if r == nil || r.windowVisible == visible {
		return
	}
	r.windowVisible = visible
	for v, state := range r.animations {
		state.Paused = !visible || !v.IsShown() || !v.IsEnabled()
		state.HasLast = false
	}
	if visible {
		r.requestNextFrame()
	}
}

func (r *viewRoot) attachPendingAnimation(v *View) {
	if r == nil || v == nil || !v.animationPending {
		return
	}
	v.animationPending = false
	if v.isDisabled() || v.Theme().Motion.Reduced {
		v.finishSkippedAnimation(v.Theme().Motion.Reduced)
		return
	}
	r.startAnimation(v)
}

func (r *viewRoot) hasRunningAnimation() bool {
	if r == nil {
		return false
	}
	for _, state := range r.animations {
		if !state.Paused && (state.ComponentActive || state.VisualActive) {
			return true
		}
	}
	return false
}

func (r *viewRoot) requestNextFrame() {
	if r == nil || r.animationFramePending || !r.hasRunningAnimation() {
		return
	}
	requester, ok := r.ctx.(FrameRequester)
	if !ok {
		r.finishAnimationsWithoutFrames()
		return
	}
	r.animationFramePending = true
	if requester.RequestFrame() {
		return
	}
	r.animationFramePending = false
	r.finishAnimationsWithoutFrames()
}

func (r *viewRoot) invalidateAnimationFrames() {
	if r == nil {
		return
	}
	r.animationFrameGeneration++
	r.animationFramePending = false
	clear(r.animations)
}

func (r *viewRoot) runFrame() bool {
	if r == nil || !r.hasRunningAnimation() {
		r.animationFramePending = false
		return false
	}
	r.animationFramePending = false
	r.advanceAnimations(r.animationClock.Now())
	return true
}

func (r *viewRoot) advanceAnimations(now time.Duration) {
	if r == nil {
		return
	}
	r.layoutAnimationNoted = false
	for v, state := range r.animations {
		if state.Paused {
			continue
		}
		if v.root != r || !v.IsShown() || !v.IsEnabled() {
			state.Paused = true
			state.HasLast = false
			continue
		}

		delta := time.Duration(0)
		if state.HasLast && now >= state.LastNow {
			delta = now - state.LastNow
		}
		state.LastNow = now
		state.HasLast = true
		state.Elapsed += delta
		frame := FrameTime{Now: now, Delta: delta, Elapsed: state.Elapsed}

		componentWasActive := state.ComponentActive
		visualWasActive := state.VisualActive
		token := state.Token

		componentKeep := componentWasActive
		if componentWasActive {
			if animator, ok := v.frameAnimatorAt(v.content); ok {
				componentKeep = animator.AdvanceFrame(v, frame)
			} else {
				componentKeep = false
			}
		}
		visualKeep := false
		if visualWasActive {
			visualKeep = advanceVisualEffects(v, frame)
		}

		current := r.animations[v]
		if current == nil || current.Token != token {
			v.Invalidate()
			continue
		}
		if componentWasActive {
			current.ComponentActive = componentKeep
		}
		if visualWasActive {
			current.VisualActive = visualKeep
		}
		if !current.ComponentActive && !current.VisualActive {
			delete(r.animations, v)
		}
		v.Invalidate()
	}
	if r.hasRunningAnimation() {
		r.requestNextFrame()
	}
}

func (r *viewRoot) finishAnimationsWithoutFrames() {
	if r == nil {
		return
	}
	for v, state := range r.animations {
		if state.VisualActive {
			v.finishVisualAnimation()
		}
		if state.ComponentActive {
			if finisher, ok := v.frameFinisherAt(v.content); ok {
				finisher.FinishFrameAnimation(v, AnimationFinishUnsupportedFrames)
			}
		}
		delete(r.animations, v)
		v.Invalidate()
	}
}

func (r *viewRoot) finishAnimations(reason AnimationFinishReason) {
	if r == nil {
		return
	}
	for v := range r.animations {
		r.stopAnimation(v, &reason)
	}
}

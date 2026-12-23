package view

import (
	"sync/atomic"
	"time"
)

// AnimationHandle controls one frame-driven value sequence.
type AnimationHandle struct {
	stopped atomic.Bool
}

// Stop prevents further updates.
func (a *AnimationHandle) Stop() {
	if a != nil {
		a.stopped.Store(true)
	}
}

// AnimateFrames drives update from 0 to 1 over duration on display frames.
// Backends without native display frames commit the final value immediately.
func AnimateFrames(
	target *View,
	duration time.Duration,
	update func(float32),
	done ...func(),
) *AnimationHandle {
	handle := &AnimationHandle{}
	if target == nil || update == nil {
		handle.Stop()
		return handle
	}
	finish := func() {
		update(1)
		for _, fn := range done {
			if fn != nil {
				fn()
			}
		}
	}
	if duration <= 0 {
		finish()
		handle.Stop()
		return handle
	}
	target.startFrameSequence(handle, duration, update, finish)
	return handle
}

type frameSequence struct {
	handle   *AnimationHandle
	duration time.Duration
	update   func(float32)
	finish   func()
}

func (a *frameSequence) AdvanceFrame(_ *View, frame FrameTime) bool {
	if a == nil {
		return false
	}
	if a.handle != nil && a.handle.stopped.Load() {
		return false
	}
	if frame.Elapsed >= a.duration {
		a.finish()
		return false
	}
	a.update(float32(frame.Elapsed) / float32(a.duration))
	return true
}

func (a *frameSequence) FinishFrameAnimation(_ *View, _ AnimationFinishReason) {
	if a != nil {
		a.finish()
	}
}

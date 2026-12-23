package view

import "time"

// TranslationItemAnimator provides lightweight local item transitions.
type TranslationItemAnimator struct {
	duration time.Duration
	handles  map[*View]*AnimationHandle
}

// NewTranslationItemAnimator creates a default local animator.
func NewTranslationItemAnimator() *TranslationItemAnimator {
	return &TranslationItemAnimator{
		duration: 160 * time.Millisecond,
		handles:  make(map[*View]*AnimationHandle),
	}
}

func (a *TranslationItemAnimator) AnimateAdd(holder *ViewHolder) {
	if holder == nil || holder.View == nil {
		return
	}
	target := holder.View.BaseView()
	target.SetTranslation(0, 12)
	a.animate(target, 0, 0, a.duration, nil)
}

func (a *TranslationItemAnimator) AnimateRemove(holder *ViewHolder, done func()) {
	if holder == nil || holder.View == nil {
		if done != nil {
			done()
		}
		return
	}
	target := holder.View.BaseView()
	a.animate(target, 18, 0, a.duration, func() {
		target.SetTranslation(0, 0)
		if done != nil {
			done()
		}
	})
}

func (a *TranslationItemAnimator) AnimateMove(holder *ViewHolder, from, to Rect) {
	if holder == nil || holder.View == nil {
		return
	}
	target := holder.View.BaseView()
	target.SetTranslation(from.Left-to.Left, from.Top-to.Top)
	a.animate(target, 0, 0, a.duration, nil)
}

func (a *TranslationItemAnimator) AnimateChange(holder *ViewHolder, _, _ Rect) {
	if holder == nil || holder.View == nil {
		return
	}
	target := holder.View.BaseView()
	target.SetTranslation(4, 0)
	a.animate(target, 0, 0, a.duration, nil)
}

func (*TranslationItemAnimator) Advance(FrameTime) bool { return false }

func (a *TranslationItemAnimator) CancelAll() {
	if a == nil {
		return
	}
	for view, handle := range a.handles {
		handle.Stop()
		view.SetTranslation(0, 0)
	}
	clear(a.handles)
}

func (a *TranslationItemAnimator) animate(target *View, x, y float32, duration time.Duration, done func()) {
	if a == nil || target == nil {
		return
	}
	if target.Theme().Motion.Reduced || duration <= 0 {
		target.SetTranslation(x, y)
		if done != nil {
			done()
		}
		return
	}
	if old := a.handles[target]; old != nil {
		old.Stop()
	}
	startX, startY := target.Translation()
	a.handles[target] = AnimateFrames(target, duration, func(progress float32) {
		target.SetTranslation(
			startX+(x-startX)*progress,
			startY+(y-startY)*progress,
		)
	}, func() {
		delete(a.handles, target)
		if done != nil {
			done()
		}
	})
}
